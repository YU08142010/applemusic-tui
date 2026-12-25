// Package engine drives a browser running music.apple.com via CDP: headless by
// default, else a window kept out of sight. All player operations go through
// window.MusicKit.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	cdpnetwork "github.com/chromedp/cdproto/network"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

type Track struct {
	ID, Title, Artist, Album string
	Kind                     string // song | album | playlist (for playable results)
	Duration                 time.Duration
	Art                      string // artwork URL template with {w}/{h} placeholders
	Next                     bool   // chosen to be played next, in a queue
	Last                     bool   // added to the end of a queue by hand
	Explicit                 bool
	Stands                   string // the song a swap put this queue entry in for
}

type State struct {
	Authed       bool // false once the Apple Music session is gone
	Playing      bool
	Initializing bool
	Pos, Dur     time.Duration
	Volume       int // 0..100
	Shuffle      bool
	Live         bool // a live station: no length, no seeking
	Trailing     bool // the song shown has ended and is still being heard: no seeking
	// Fine is a position to the fraction of a second, not MusicKit's whole
	// seconds; At is when it was read.
	Fine     bool
	At       time.Time
	Repeat   int // 0 off, 1 one, 2 all
	Now      Track
	Queue    []Track
	QueuePos int
	EQ       bool   // the Web Audio EQ graph is attached to the current <audio> element
	Err      string // last swallowed action rejection, read-and-clear
	VocalErr string // the voice cut's model failed or fell behind, "" when fine
	Station  bool   // the queue is a station's, which is Apple's to fill
	Quality  string // of the asset loaded, as "256kbps AAC"; "" when not told
}

type windowController interface {
	parkOffscreen(context.Context) error
	ensurePlayable(context.Context) error
	minimize(context.Context) error
	showVideo(ctx context.Context, large bool, room videoRoom) error
	hideVideo(context.Context) error
}

type cdpWindowController struct{}

type Engine struct {
	mu       sync.Mutex
	ctx      context.Context
	cancels  []context.CancelFunc
	park     bool
	primed   bool
	autoplay bool
	windows  windowController
	fresh    bool // signed in or out this run, not yet safe on disk

	videoShown, videoLarge bool
	videoRoom              videoRoom

	vocal      float64 // SetVocalCut's amount
	vocalFiles vocalFiles
	vocalErr   string     // why the voice cannot be cut
	vocalMu    sync.Mutex // one change of the voice cut at a time; taken before mu
	vocalBusy  atomic.Bool
	heard      State // the last one shown that was not held back; see heard.go
}

// freshSignIn marks the context of a browser that was just signed in.
type freshSignIn struct{}

func profileDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(home, ".config", "amtui", "chrome")
	if err := os.MkdirAll(d, 0o700); err != nil {
		return d, err
	}
	// it holds the sign-in; earlier versions left it open to others to read
	return d, os.Chmod(d, 0o700)
}

// browserFeaturesOff is what amtui's browser does without. Translate: no popup
// over videos. HardwareMediaKeyHandling: amtui is the player that media keys
// and MPRIS see, not the browser beside it.
var browserFeaturesOff = []string{"IntensiveWakeUpThrottling", "Translate", "HardwareMediaKeyHandling"}

// browserMode is how the player's browser is put out of sight.
type browserMode int

const (
	modeParked   browserMode = iota // headed window, moved off the desktop
	modeVisible                     // on screen, to sign in or to debug
	modeHeadless                    // no window at all
)

func launch(dir string, mode browserMode) (context.Context, []context.CancelFunc) {
	browser := browserPath()
	args := []string{
		"--remote-debugging-pipe", // never a port: see pipe.go
		"--no-first-run",
		"--no-default-browser-check",
		"--user-data-dir=" + dir,
		"--autoplay-policy=no-user-gesture-required",
		"--hide-crash-restore-bubble",
		"--disable-session-crashed-bubble",
		// The browser stays headed and normal through initial playback setup,
		// then minimizes. Keep Chrome from throttling its background page.
		"--disable-background-timer-throttling",
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
		"--disable-ipc-flooding-protection",
		// a crash report holds pieces of memory
		"--disable-breakpad",
		"--disable-crash-reporter",
		// one switch only: Chrome heeds the last.
		disableFeatures(browser, browserFeaturesOff...),
	}
	if os.Getenv("AMTUI_DEBUG") != "" {
		args = append(args, "--auto-open-devtools-for-tabs")
	}
	if appWindow(mode) {
		args = append(args, "--app="+appAddress)
	}
	switch mode {
	case modeParked:
		// Headed window moved out of sight, the default. open() reapplies the
		// offscreen bounds via CDP.
		args = append(args, "--window-position=-32000,-32000", "--window-size=1000,700")
	case modeHeadless:
		// "new": the old headless mode has no sound.
		args = append(args, "--headless=new", "--window-size=1000,700")
	}
	// Chrome needs this to run as root, as in a container.
	if os.Getuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	// a blank first page, not the welcome page
	args = append(args, "about:blank")
	// The sound is amtui's in mixers, and the system remembers its output
	// and volume apart from those of the user's own Chrome.
	return newPipeContext(browser, args, []string{"PULSE_PROP_OVERRIDE=application.name=amtui"})
}

func closeAll(cancels []context.CancelFunc) {
	for _, c := range cancels {
		c()
	}
}

// openBrowser and quitBrowser are vars so tests can follow the sign-in flow.
var openBrowser = open

// quitBrowser closes the browser and waits for it to exit, so that the session
// it holds is written to the profile. Killing it would lose a fresh sign-in.
var quitBrowser = func(ctx context.Context, cancels []context.CancelFunc) error {
	defer closeAll(cancels)
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	p := browserOf(ctx)
	if p == nil {
		return chromedp.Cancel(tctx)
	}
	p.quit.Store(true)
	// Cancel ends the context, and tctx with it: the wait has its own.
	wctx, wcancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer wcancel()
	err := chromedp.Cancel(tctx)
	ok, werr := p.closed(wctx)
	switch {
	case werr != nil:
		return werr
	case ok: // whether or not its last answer arrived
		return nil
	}
	return err
}

func open(dir string, mode browserMode) (context.Context, []context.CancelFunc, error) {
	if inUse(dir) {
		return nil, nil, errors.New("amtui is already running")
	}
	if err := keepNothing(dir); err != nil {
		return nil, nil, fmt.Errorf("preparing the browser profile: %w", err)
	}
	if appWindow(mode) && onHyprland() {
		tctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		hideFromTheStart(tctx)
		cancel()
	}
	ctx, cancels := launch(dir, mode)
	if err := chromedp.Run(ctx, installLanguage(language), chromedp.Navigate("https://music.apple.com/")); err != nil {
		closeAll(cancels)
		return nil, nil, fmt.Errorf("launching browser: %w (is Google Chrome installed?)", err)
	}
	if mode == modeParked {
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := newWindowController(browserPID(ctx)).parkOffscreen(tctx)
		cancel()
		if err != nil {
			closeAll(cancels)
			return nil, nil, fmt.Errorf("parking browser window: %w", err)
		}
	}
	return ctx, cancels, nil
}

func parkedWindowBounds() *cdpbrowser.Bounds {
	return &cdpbrowser.Bounds{
		Left:        -32000,
		Top:         -32000,
		Width:       1000,
		Height:      700,
		WindowState: cdpbrowser.WindowStateNormal,
	}
}

func minimizedWindowBounds() *cdpbrowser.Bounds {
	return &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateMinimized}
}

// setWindowBounds is a var so window controller tests can watch what bounds a
// platform asks for without a real browser.
var setWindowBounds = func(ctx context.Context, b *cdpbrowser.Bounds) error {
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, _, err := cdpbrowser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		return cdpbrowser.SetWindowBounds(id, b).Do(ctx)
	}))
}

func playableWindowBounds(current *cdpbrowser.Bounds, park bool) *cdpbrowser.Bounds {
	if current == nil || current.WindowState != cdpbrowser.WindowStateMinimized {
		return nil
	}
	if park {
		return parkedWindowBounds()
	}
	return &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateNormal}
}

// ensurePlayableWindow restores a minimized browser for initial playback or
// emergency recovery. Normal windows are left exactly where they are.
func ensurePlayableWindow(ctx context.Context, park bool) error {
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, current, err := cdpbrowser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		desired := playableWindowBounds(current, park)
		if desired == nil {
			return nil
		}
		return cdpbrowser.SetWindowBounds(id, desired).Do(ctx)
	}))
}

// parkOffscreen keeps the headed browser playable while moving almost all of
// its normal window outside the visible desktop.
func (cdpWindowController) parkOffscreen(ctx context.Context) error {
	return setWindowBounds(ctx, parkedWindowBounds())
}

func (cdpWindowController) ensurePlayable(ctx context.Context) error {
	return ensurePlayableWindow(ctx, true)
}

func (cdpWindowController) minimize(ctx context.Context) error {
	return setWindowBounds(ctx, minimizedWindowBounds())
}

func (e *Engine) windowController() windowController {
	if e.windows != nil {
		return e.windows
	}
	return cdpWindowController{}
}

func (e *Engine) parkOffscreenLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().parkOffscreen(tctx)
}

func (e *Engine) ensurePlayableLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().ensurePlayable(tctx)
}

func (e *Engine) minimizeLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().minimize(tctx)
}

func (e *Engine) prepareReloadLocked() error {
	if !e.park {
		return nil
	}
	// a floating video is pinned, and a pinned window stays where it is
	if e.videoShown {
		tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
		_ = e.windowController().hideVideo(tctx)
		cancel()
	}
	e.primed, e.videoShown = false, false
	if err := e.parkOffscreenLocked(); err != nil {
		return fmt.Errorf("reload: restoring browser window offscreen: %w", err)
	}
	return nil
}

func (e *Engine) updateWindowLifecycleLocked(engineReady, hiddenStall bool) {
	if !e.park || e.videoShown {
		return
	}
	if e.primed && hiddenStall {
		if e.ensurePlayableLocked() == nil {
			e.primed = false
		}
		return
	}
	if !e.primed && engineReady {
		if e.minimizeLocked() == nil {
			e.primed = true
		}
	}
}

func poll(ctx context.Context, expr string, timeout time.Duration, what string) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ok bool
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := chromedp.Run(tctx, chromedp.Evaluate(expr, &ok))
		cancel()
		if err == nil && ok {
			return nil
		}
		time.Sleep(700 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", what)
}

const mkReady = `typeof MusicKit !== 'undefined' && !!MusicKit.getInstance()`
const mkAuthorized = mkReady + ` && MusicKit.getInstance().isAuthorized === true`
const mkSignedOut = mkReady + ` && MusicKit.getInstance().isAuthorized !== true`

// signIn opens the player in the wanted mode and, if the session is missing,
// signs in: with what ask is given, else in a visible login window.
func signIn(dir string, mode browserMode, status func(string), ask Asker) (context.Context, []context.CancelFunc, error) {
	status("launching browser…")
	ctx, cancels, err := openBrowser(dir, mode)
	if err != nil {
		return nil, nil, err
	}
	status("loading music.apple.com…")
	if err := poll(ctx, mkReady, 90*time.Second, "music.apple.com"); err != nil {
		closeAll(cancels)
		return nil, nil, err
	}
	var authed bool
	_ = chromedp.Run(ctx, chromedp.Evaluate(mkAuthorized, &authed))
	if authed {
		return ctx, cancels, nil
	}
	if ask != nil && mode != modeVisible && formSignIn(ctx, ask, status) == nil {
		if mode == modeParked {
			return context.WithValue(ctx, freshSignIn{}, true), cancels, nil
		}
		// Quit cleanly and open again, so the session is on disk even if amtui
		// is closed right away.
		status("login detected — saving the session…")
		return reopen(dir, mode, ctx, cancels)
	}
	closeAll(cancels)
	status("login required — sign in to Apple Music in the browser window")
	vctx, vcancels, err := openBrowser(dir, modeVisible)
	if err != nil {
		return nil, nil, err
	}
	if err := poll(vctx, mkAuthorized, 5*time.Minute, "login"); err != nil {
		closeAll(vcancels)
		return nil, nil, err
	}
	switch mode {
	case modeVisible:
		return context.WithValue(vctx, freshSignIn{}, true), vcancels, nil
	case modeParked:
		if Video {
			break // the sign-in window is no app window: quit and open one
		}
		// Keep the browser that just authenticated. Closing it and reopening
		// the profile races Chromium's on-disk session flush: the process is
		// killed (SIGKILL) before it persists the MusicKit cookies, so the
		// fresh instance loads signed out and the session poll times out.
		// Parking this window keeps the live session and lands in the same
		// hidden state.
		status("login detected — parking browser…")
		pctx, pcancel := context.WithTimeout(vctx, 5*time.Second)
		defer pcancel()
		if err := newWindowController(browserPID(vctx)).parkOffscreen(pctx); err != nil {
			closeAll(vcancels)
			return nil, nil, fmt.Errorf("parking browser window: %w", err)
		}
		return context.WithValue(vctx, freshSignIn{}, true), vcancels, nil
	}
	// Headless and video cannot take over a window, so this one has to quit cleanly.
	status("login detected — restarting without a window…")
	return reopen(dir, mode, vctx, vcancels)
}

// reopen quits a freshly signed-in browser and opens the profile again.
func reopen(dir string, mode browserMode, old context.Context, oldCancels []context.CancelFunc) (context.Context, []context.CancelFunc, error) {
	if err := quitBrowser(old, oldCancels); err != nil {
		return nil, nil, fmt.Errorf("closing the login window: %w", err)
	}
	ctx, cancels, err := openBrowser(dir, mode)
	if err != nil {
		return nil, nil, err
	}
	if err := poll(ctx, mkAuthorized, 90*time.Second, "the saved session (set headless = false under [browser] to sign in without it)"); err != nil {
		closeAll(cancels)
		return nil, nil, err
	}
	return ctx, cancels, nil
}

// Connect launches the browser out of sight and signs in if needed. status
// receives progress messages. autoplay lets Apple append recommendations to the
// queue; headless runs the browser without any window; lang is the language
// names are asked for in; store is the country whose store is used, "" for the
// account's own. ask, if not nil, takes the sign-in from the person.
func Connect(autoplay, headless bool, lang, store string, status func(string), ask Asker) (*Engine, error) {
	language, country = lang, store
	// before the profile is touched
	if err := browserMissing(); err != nil {
		return nil, err
	}
	dir, err := profileDir()
	if err != nil {
		return nil, err
	}
	mode := modeParked
	if headless {
		mode = modeHeadless
	}
	// AMTUI_DEBUG=1 keeps the browser visible with DevTools for live poking
	if os.Getenv("AMTUI_DEBUG") != "" {
		mode = modeVisible
	}
	ctx, cancels, err := signIn(dir, mode, status, ask)
	if err != nil {
		return nil, err
	}
	if err := matchStorefront(ctx); err != nil {
		closeAll(cancels)
		return nil, err
	}
	setupPage(ctx, autoplay)
	status("connected")
	return &Engine{
		ctx:      ctx,
		cancels:  cancels,
		park:     mode == modeParked,
		autoplay: autoplay,
		windows:  newWindowController(browserPID(ctx)),
		fresh:    ctx.Value(freshSignIn{}) != nil,
	}, nil
}

func (e *Engine) Close() {
	// a question the browser is not answering is not waited out
	for until := time.Now().Add(time.Second); ; time.Sleep(10 * time.Millisecond) {
		if e.mu.TryLock() {
			defer e.mu.Unlock()
			break
		}
		if time.Now().After(until) {
			break
		}
	}
	// a fresh sign-in or sign-out is written out before the browser goes
	if e.fresh {
		_ = quitBrowser(e.ctx, e.cancels)
		return
	}
	// ponytail: SIGKILL instead of graceful Browser.close — instant quit,
	// profile survives, crash-restore bubbles are suppressed by flags.
	if p := browserOf(e.ctx); p != nil {
		p.kill()
	}
	closeAll(e.cancels)
}

func awaitPromise(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
	return p.WithAwaitPromise(true)
}

// do runs fire-and-forget JS; the snippet must end with `return true`.
func (e *Engine) do(js string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.park && !e.primed && !e.videoShown {
		_ = e.ensurePlayableLocked()
	}
	tctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	var ok bool
	return chromedp.Run(tctx, chromedp.Evaluate(js, &ok, awaitPromise))
}

// evalJSON runs JS returning a JSON string and unmarshals it into out. It takes
// no lock of its own, so that a slow answer from Apple holds up nothing else.
func (e *Engine) evalJSON(js string, out any) error {
	tctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	var raw string
	if err := chromedp.Run(tctx, chromedp.Evaluate(js, &raw, awaitPromise)); err != nil {
		return err
	}
	return decode([]byte(raw), out)
}

// decode is json.Unmarshal for what Apple Music answers: none of its text may
// drive the terminal it is shown in.
func decode(b []byte, out any) error {
	err := json.Unmarshal(b, out)
	textsafe.All(out)
	return err
}

type jsTrack struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Kind   string `json:"kind"`
	DurMs  int    `json:"durMs"`
	Art    string `json:"art"`
	Next   bool   `json:"next"`
	Last   bool   `json:"last"`
	Stands string `json:"stands"`
	Rating string `json:"rating"` // contentRating: "explicit", "clean" or none
}

func (t jsTrack) track() Track {
	return Track{
		ID: t.ID, Title: textsafe.Line(t.Title), Artist: textsafe.Line(t.Artist), Album: textsafe.Line(t.Album), Kind: t.Kind,
		Duration: time.Duration(t.DurMs) * time.Millisecond,
		Art:      t.Art,
		Next:     t.Next,
		Last:     t.Last,
		Explicit: t.Rating == "explicit",
		Stands:   t.Stands,
	}
}

func tracks(ts []jsTrack) []Track {
	out := make([]Track, len(ts))
	for i, t := range ts {
		out[i] = t.track()
	}
	return out
}

func (e *Engine) State() (State, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var raw struct {
		Err          string    `json:"err"`
		Authed       bool      `json:"authed"`
		Playing      bool      `json:"playing"`
		Initializing bool      `json:"initializing"`
		EngineReady  bool      `json:"engineReady"`
		HiddenStall  bool      `json:"hiddenStall"`
		EQ           bool      `json:"eq"`
		Vocal        *float64  `json:"vocal"`
		VocalErr     string    `json:"vocalErr"`
		Tail         *jsTail   `json:"tail"`
		Flavor       string    `json:"flavor"`
		Pos          float64   `json:"pos"`
		Dur          float64   `json:"dur"`
		Volume       int       `json:"volume"`
		Shuffle      bool      `json:"shuffle"`
		Live         bool      `json:"live"`
		Fine         bool      `json:"fine"`
		Station      bool      `json:"station"`
		Over         bool      `json:"over"` // the queue has played to its end
		Repeat       int       `json:"repeat"`
		Now          *jsTrack  `json:"now"`
		QueuePos     int       `json:"queuePos"`
		Queue        []jsTrack `json:"queue"`
	}
	asked := time.Now()
	if err := e.evalJSON(stateJS, &raw); err != nil {
		return State{}, err
	}
	// read somewhere between the question and the answer
	at := asked.Add(time.Since(asked) / 2)
	e.updateVideoLocked(raw.Now != nil && raw.Now.Kind == "video" && !raw.Over)
	e.updateWindowLifecycleLocked(raw.EngineReady, raw.HiddenStall)
	// a new element or a reloaded page has not heard of the voice cut yet
	if raw.Vocal != nil && *raw.Vocal != e.vocal && e.vocalErr == "" && e.vocalBusy.CompareAndSwap(false, true) {
		go e.restoreVocal()
	}
	if e.vocalErr != "" {
		raw.VocalErr = e.vocalErr
	}
	st := State{
		Authed:       raw.Authed,
		Playing:      raw.Playing,
		Initializing: raw.Initializing,
		Pos:          time.Duration(raw.Pos * float64(time.Second)),
		Dur:          time.Duration(raw.Dur * float64(time.Second)),
		Volume:       raw.Volume, Shuffle: raw.Shuffle, Live: raw.Live, Repeat: raw.Repeat,
		Station: raw.Station,
		Quality: qualityLabel(raw.Flavor),
		Fine:    raw.Fine, At: at,
		QueuePos: raw.QueuePos, Queue: tracks(raw.Queue), EQ: raw.EQ, Err: raw.Err, VocalErr: raw.VocalErr,
	}
	if raw.Now != nil {
		st.Now = raw.Now.track()
	}
	return e.stillHeard(st, raw.Tail), nil
}

// PlayPause pauses via MusicKit's player (PlayActivity must see pause),
// then resumes through the ladder in playPauseJS.
func (e *Engine) PlayPause() error     { return e.do(playPauseJS) }
func (e *Engine) Next() error          { return e.do(fmt.Sprintf(skipJS, 1)) }
func (e *Engine) ToggleShuffle() error { return e.do(shuffleJS) }
func (e *Engine) CycleRepeat() error   { return e.do(repeatJS) }
func (e *Engine) JumpTo(i int) error   { return e.do(fmt.Sprintf(jumpJS, i)) }
func (e *Engine) SeekTo(d time.Duration) error {
	return e.do(fmt.Sprintf(seekJS, d.Seconds()))
}
func (e *Engine) SetVolume(v int) error {
	return e.do(fmt.Sprintf(volumeJS, float64(min(max(v, 0), 100))/100))
}

// RestartAfter is how far into a song Prev starts it again instead of going
// back.
const RestartAfter = 3 * time.Second

// Prev starts the song again, or goes to the one before near its start.
func (e *Engine) Prev() error {
	return e.do(fmt.Sprintf(prevTmpl, int(RestartAfter/time.Second),
		fmt.Sprintf(seekJS, 0.0), fmt.Sprintf(skipJS, -1)))
}

// SetEQ attaches/updates the 10-band Web Audio EQ graph.
func (e *Engine) SetEQ(gains [10]int) error {
	b, err := json.Marshal(gains)
	if err != nil {
		return err
	}
	return e.do(fmt.Sprintf(audioGraphJS, fmt.Sprintf(eqJS, b)))
}

// kinds maps what can be played to what MusicKit calls it.
var kinds = map[string]string{"song": "song", "album": "album", "playlist": "playlist", "station": "station", "video": "musicVideo"}

func (e *Engine) Play(kind, id string) error {
	name := kinds[kind]
	if name == "" {
		return fmt.Errorf("unknown kind %q", kind)
	}
	return e.do(fmt.Sprintf(playItemJS, name, jsStr(id)))
}

// QueueSongsNext puts these songs, in this order, after the current one.
func (e *Engine) QueueSongsNext(ids []string) error {
	return e.queueSongs("playNext", "__amtuiNext", ids)
}

// QueueSongsLast puts these songs at the end of the queue.
func (e *Engine) QueueSongsLast(ids []string) error {
	return e.queueSongs("playLater", "__amtuiLast", ids)
}

// QueueVideo puts a music video after the current song, or at the end.
func (e *Engine) QueueVideo(id string, last bool) error {
	method, mark := "playNext", "__amtuiNext"
	if last {
		method, mark = "playLater", "__amtuiLast"
	}
	return e.do(fmt.Sprintf(queueAddJS, method, jsStr(id), mark, "musicVideo"))
}

func (e *Engine) queueSongs(method, mark string, ids []string) error {
	list, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	return e.do(fmt.Sprintf(queueAddJS, method, list, mark, "songs"))
}

// RemoveFromQueue takes out the song at i, if it is still id and yet to play.
func (e *Engine) RemoveFromQueue(i int, id string) error {
	return e.do(fmt.Sprintf(removeJS, i, jsStr(id)))
}

// SongLinks is where a song comes from.
type SongLinks struct {
	Album    Track // empty ID if none is listed
	ArtistID string
}

// Genres reads the genres of a catalog or library song, in English. Like
// SongLinks it takes no lock.
func (e *Engine) Genres(id string) ([]string, error) {
	tctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	defer cancel()
	var raw string
	if err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(genresJS, jsStr(id)), &raw, awaitPromise)); err != nil {
		return nil, err
	}
	var genres []string
	err := decode([]byte(raw), &genres)
	return genres, err
}

// SongLinks reads the album and artist of a catalog or library song. It takes no
// lock, so playback controls never wait on it.
func (e *Engine) SongLinks(id string) (SongLinks, error) {
	tctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	defer cancel()
	var raw string
	if err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(linksJS, jsStr(id)), &raw, awaitPromise)); err != nil {
		return SongLinks{}, err
	}
	var res struct {
		Artist string   `json:"artist"`
		Album  *jsTrack `json:"album"`
		Err    string   `json:"err"`
	}
	if err := decode([]byte(raw), &res); err != nil {
		return SongLinks{}, err
	}
	if res.Err != "" {
		return SongLinks{}, errors.New(res.Err)
	}
	out := SongLinks{ArtistID: res.Artist}
	if res.Album != nil {
		out.Album = res.Album.track()
	}
	return out, nil
}

// SetShuffle turns shuffle on or off.
func (e *Engine) SetShuffle(on bool) error {
	mode := 0
	if on {
		mode = 1
	}
	return e.do(fmt.Sprintf(setShuffleJS, mode))
}

// Search queries the full Apple Music catalog for songs, albums, playlists and
// artists, best matches first. A line of lyrics finds its song.
func (e *Engine) Search(term string) ([]Track, error) {
	var raw []jsTrack
	if err := e.evalJSON(fmt.Sprintf(searchJS, jsStr(term)), &raw); err != nil {
		return nil, err
	}
	return tracks(raw), nil
}

// Account is who the browser profile is signed in as. Name and Handle are empty
// for a subscriber who never made an Apple Music profile.
type Account struct {
	Name       string `json:"name"`
	Handle     string `json:"handle"`
	Storefront string `json:"storefront"` // "United States"
	Country    string `json:"country"`    // "us"
}

func (e *Engine) Account() (Account, error) {
	var a Account
	err := e.evalJSON(accountJS, &a)
	return a, err
}

// SignOut drops the MusicKit user token, leaving the Apple ID cookies in the
// profile — signing back in does not ask for a password.
func (e *Engine) SignOut() error {
	// unauthorize() only clears MusicKit's own copy of the token. Best effort:
	// the cookies below are what actually carry the session across a restart.
	_ = e.do(signOutJS)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fresh = true
	tctx, cancel := context.WithTimeout(e.ctx, 15*time.Second)
	defer cancel()
	// media-user-token is the session; mut-refresh mints a new one, so leaving
	// either behind means the next launch signs itself straight back in. Only
	// music.apple.com is touched — the Apple ID cookies on apple.com stay, so
	// signing back in does not ask for a password.
	if err := chromedp.Run(tctx, chromedp.ActionFunc(func(c context.Context) error {
		for _, name := range []string{"media-user-token", "mut-refresh"} {
			if err := cdpnetwork.DeleteCookies(name).WithDomain(".music.apple.com").Do(c); err != nil {
				return err
			}
		}
		return nil
	})); err != nil {
		return err
	}
	return poll(e.ctx, mkSignedOut, 10*time.Second, "sign-out")
}

// Reload reloads music.apple.com in place — the un-wedge lever when the web
// player's media pipeline gets stuck. The MusicKit queue does not survive.
func (e *Engine) Reload() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.prepareReloadLocked(); err != nil {
		return err
	}
	tctx, cancel := context.WithTimeout(e.ctx, 20*time.Second)
	defer cancel()
	if err := chromedp.Run(tctx, chromedp.Navigate("https://music.apple.com/")); err != nil {
		return err
	}
	if err := poll(e.ctx, mkReady, 60*time.Second, "reload"); err != nil {
		return err
	}
	if err := matchStorefront(e.ctx); err != nil {
		return err
	}
	setupPage(e.ctx, e.autoplay)
	return nil
}

func jsStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
