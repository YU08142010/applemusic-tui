package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lastfm"
	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/mpris"
	"github.com/YU08142010/applemusic-tui/sysvolume"
	"github.com/YU08142010/applemusic-tui/visualizer"
)

const (
	audioInitializingText     = "initializing Apple Music audio…"
	audioInitializingWarning  = "Apple Music is still initializing · R reload"
	visualizerUnavailableNote = "visualizer unavailable · simulated"
	visualizerFrameFreshness  = 400 * time.Millisecond
)

// The live palette. Mutable because the auto theme swaps it at runtime; safe because
// Bubble Tea runs Update and View on one goroutine.
var (
	accent    lipgloss.Color
	accentHi  lipgloss.Color
	accentLo  lipgloss.Color
	fgBright  lipgloss.Color
	fgDim     lipgloss.Color
	fgFaint   lipgloss.Color
	borderDim lipgloss.Color
	selBg     lipgloss.Color
)

func init() { applyTheme(themes[0]) }

type phase int

const (
	phaseBoot phase = iota
	phaseReady
	phaseFail
)

type (
	tickMsg   time.Time
	pollMsg   struct{}
	statusMsg string
	noteMsg   string // an action on the player failed
	// scrobbleMsg is a note from Last.fm, which has no say in what is loading.
	scrobbleMsg string
	readyMsg    struct{ eng *engine.Engine }
	failMsg     struct{ err error }
	stateMsg    struct {
		st  engine.State
		err error
	}
	searchMsg struct {
		res       engine.SearchResults
		err       error
		keepInput bool // library load keeps the input focused
		seq       int  // which request this answers
	}
	lyricsMsg struct {
		id string // track the lyrics belong to
		ly lyrics.Lyrics
	}
	artMsg struct {
		id  string // track the artwork belongs to
		img image.Image
	}
	tileArtMsg struct {
		id  string // recently-played entry the cover belongs to
		img image.Image
	}
	accountMsg struct {
		acct engine.Account
		err  error
	}
	signedOutMsg        struct{ err error }
	mprisQuitMsg        struct{}
	visualizerOpenedMsg struct {
		service *visualizer.Service
		err     error
		source  string
	}
)

func tick() tea.Cmd {
	return tea.Tick(time.Second/30, func(t time.Time) tea.Msg { return tickMsg(t) })
}

type model struct {
	w, h   int
	t      float64 // seconds since start, drives animation
	phase  phase
	status string
	note   string
	// what is wrong in config.toml, until the box listing it is closed
	mistakes []configMistake
	noteAt   float64 // m.t when the note was set; expires after 6s
	eng      *engine.Engine
	st       engine.State
	focus    int // 0 queue, 1 recent, 2 player
	selIdx   int

	// recently played, shown as a cover grid under the queue
	recent    []engine.Track
	recentSel int
	tileArt   map[string]image.Image // cover per recent entry, nil once fetched and empty

	themeName string            // active theme, from config.toml
	cfg       map[string]string // parsed config.toml, read once at startup

	statusCh chan string

	badPolls       int  // consecutive failed or signed-out state polls
	mprisListening bool // the quit listener is running; a reconnect must not add a second

	// queue-replacement in flight (slow setQueue on playlists/albums)
	loading         string  // title being loaded, "" = none
	loadSnap        string  // state snapshot at fire time; change = done
	loadStart       float64 // m.t at fire time, for the give-up timeout
	loadHideQueue   bool    // true when the queue itself is being replaced
	initStart       float64 // m.t when the DRM audio initialization began
	initFailed      bool    // a MusicKit error ends this initialization attempt
	initPending     bool    // a local play attempt awaits engine confirmation
	initSeen        bool    // a poll observed Initializing during the pending attempt
	initReadyPolls  int     // consecutive same-snapshot Playing polls while pending
	initTimerActive bool    // initStart is valid and the 30s warning timer is running

	// lyrics for the current track
	ly     lyrics.Lyrics
	lyFor  string // track ID the fetch was fired for
	lyBusy bool

	// album artwork for the current track
	art      image.Image
	artFor   string    // track ID the image belongs to
	artCache *artCache // decoded covers, shared across tracks
	gfx      *graphics // sixel drawing; nil keeps the half-block artwork

	// real spectrum; falls back to fake animation
	vizService  *visualizer.Service
	vizOpening  bool
	vizLive     bool
	vizSource   string
	vizTerminal bool
	vizBands    [32]float64 // smoothed, 0..1
	vizTargets  [32]float64
	vizPeaks    [32]float64 // peak-hold markers, decay slowly
	vizMode     int         // vizBars or vizOrb, persisted across runs
	orbSpin     float64     // torus rotation, accelerated by the beat
	orbWobble   float64     // torus tilt oscillation
	orbKick     float64     // 0..1 beat strength, spikes on a bass hit
	orbKickBase float64     // running average the kick is measured against

	helpOpen bool // the ? overlay; any key dismisses it

	// EQ panel, swapped in for the visualizer by Q; gains persisted to disk
	eqOpen  bool
	eqGains [10]int
	eqSel   int

	// the a overlay: who is signed in, and the way back out
	acctOpen    bool
	acctLoading bool
	acctBusy    bool // a sign-out is in flight
	acct        engine.Account

	// desktop integration; nil without a session bus
	mpris     *mpris.Server
	mprisQuit chan struct{}

	// Last.fm, nil unless configured and authorized
	scrobbler *lastfm.Client
	scrKey    string        // artist+title of the play being timed
	scrStart  time.Time     // wall clock when it started, for the timestamp
	scrPlayed time.Duration // time actually listened, so a seek cannot fake it
	scrDone   bool          // already scrobbled this play
	scrPos    time.Duration // where it was at the last tick

	// a skip shown here that the player has not reported yet
	skipping bool
	skipAt   float64
	// a seek the player has not reported reaching yet
	seeking bool
	seekPos time.Duration
	seekAt  float64

	// the system volume; sys is nil in tests, sysOK false until it has answered
	sys      *systemVolume
	sysOK    bool
	sysLevel int
	sysMuted bool

	quitOpen bool // the "Quit amtui?" dialog
	quitSel  int

	// search overlay
	searchOpen bool
	sInput     bool
	cursor     *cursor // where the terminal's cursor goes, for input methods
	sQuery     string
	sTab, sSel int
	sBusy      bool
	sSeq       int // the newest request for the list
	sRes       engine.SearchResults
}

func (m model) visualizerTitle() string {
	if m.vizLive {
		return "VISUALIZER · LIVE · " + m.vizSource
	}
	if m.vizOpening {
		return "VISUALIZER · STARTING"
	}
	return "VISUALIZER · SIMULATED"
}

func (m *model) failVisualizer() {
	m.vizService = nil
	m.vizOpening = false
	m.vizLive = false
	m.vizSource = ""
	if !m.vizTerminal {
		m.vizTerminal = true
		m.note = visualizerUnavailableNote
		m.noteAt = m.t
	}
}

func (m *model) closeVisualizerAsync() {
	service := m.vizService
	m.vizService = nil
	m.vizOpening = false
	m.vizLive = false
	m.vizSource = ""
	closeServiceAsync(service)
}

func closeServiceAsync(service *visualizer.Service) {
	if service != nil {
		go func() {
			_ = service.Close()
		}()
	}
}

func (m model) audioInitializing() bool {
	return (m.st.Initializing || m.initPending) && !m.initFailed
}

func (m *model) beginAudioInitialization() {
	m.initPending = true
	m.initSeen = false
	m.initReadyPolls = 0
	m.initFailed = false
	m.initStart = m.t
	m.initTimerActive = true
}

func (m *model) resetAudioInitialization() {
	m.initPending = false
	m.initSeen = false
	m.initReadyPolls = 0
	m.initFailed = false
	m.initStart = 0
	m.initTimerActive = false
}

func (m *model) failAudioInitialization() {
	m.resetAudioInitialization()
	m.initFailed = true
}

// spinner is the current frame of the waiting animation.
func (m model) spinner() string {
	sp := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	return string(sp[int(m.t*12)%len(sp)])
}

func (m model) audioInitializingLine() string {
	return lipgloss.NewStyle().Foreground(accentHi).Render(" "+m.spinner()+" ") +
		lipgloss.NewStyle().Foreground(fgDim).Render(audioInitializingText)
}

// badPollsToReconnect is 5 polls ≈ 2.5s — long enough that a busy browser or a
// single 10s eval timeout never costs the user a browser restart.
const badPollsToReconnect = 5

// reconnect drops the dead browser and re-runs startup's Connect, which opens a
// visible login window on its own when the session is really gone.
func (m model) reconnect(status string) (tea.Model, tea.Cmd) {
	eng := m.eng
	m.mpris.Close()
	m.mpris, m.eng = nil, nil
	m.badPolls = 0
	m.st = engine.State{}
	m.phase, m.status = phaseBoot, status
	return m, m.reconnectCmd(eng)
}

// The old browser must be gone before the new one starts: both use the same
// profile directory, and Chrome holds a lock on it.
func (m model) reconnectCmd(eng *engine.Engine) tea.Cmd {
	connect := m.connectCmd()
	return func() tea.Msg {
		if eng != nil {
			eng.Close()
		}
		return connect()
	}
}

// engineConnect is a var so tests can see what a connect is asked for.
var engineConnect = engine.Connect

func (m model) connectCmd() tea.Cmd {
	ch, autoplay := m.statusCh, configBool(m.cfg, "playback.autoplay", false)
	headless := configBool(m.cfg, "browser.headless", true)
	return func() tea.Msg {
		eng, err := engineConnect(autoplay, headless, func(s string) { ch <- s })
		if err != nil {
			return failMsg{err}
		}
		return readyMsg{eng}
	}
}

func listenStatus(ch chan string) tea.Cmd {
	return func() tea.Msg { return statusMsg(<-ch) }
}

func (m model) fetchState() tea.Cmd {
	eng := m.eng
	return func() tea.Msg {
		st, err := eng.State()
		return stateMsg{st, err}
	}
}

func openVisualizerCmd(openSource func() (visualizer.Source, error)) tea.Cmd {
	return func() tea.Msg {
		source, err := openSource()
		if err != nil {
			return visualizerOpenedMsg{err: err}
		}
		sourceName := ""
		if source != nil {
			sourceName = source.Name()
		}
		service, err := visualizer.NewService(source)
		if err != nil {
			if source != nil {
				_ = source.Close()
			}
			return visualizerOpenedMsg{err: err}
		}
		return visualizerOpenedMsg{service: service, source: sourceName}
	}
}

func closeVisualizerCmd(service *visualizer.Service) tea.Cmd {
	return func() tea.Msg {
		_ = service.Close()
		return nil
	}
}

func visualizerFrameStale(now, frameAt time.Time) bool {
	return !now.IsZero() && !frameAt.IsZero() &&
		now.Sub(frameAt) > visualizerFrameFreshness
}

func snap(st engine.State) string {
	return fmt.Sprintf("%s|%d|%d", st.Now.ID, len(st.Queue), st.QueuePos)
}

// seek shows the new position at once and asks the player to go there.
func (m model) seek(pos time.Duration) (model, tea.Cmd) {
	m.st.Pos = pos
	m.seeking, m.seekPos, m.seekAt = true, pos, m.t
	eng := m.eng
	return m, doCmd(func() error { return eng.SeekTo(pos) })
}

// skip asks the player for the next or previous track, and shows it at once
// where the queue says which that is.
func (m model) skip(step int, call func() error) (model, tea.Cmd) {
	q := m.st.Queue
	i := m.st.QueuePos + step
	if m.st.Repeat == 2 && len(q) > 0 {
		i = (i + len(q)) % len(q)
	}
	if m.st.Repeat != 1 && i >= 0 && i < len(q) {
		m.st.QueuePos, m.st.Now = i, q[i]
		m.st.Pos, m.st.Dur = 0, q[i].Duration
		m.seeking = false
		m.skipping, m.skipAt = true, m.t
		m.selIdx = i
	}
	return m, doCmd(call)
}

func doCmd(f func() error) tea.Cmd {
	return func() tea.Msg {
		if err := f(); err != nil {
			return noteMsg(err.Error())
		}
		return nil
	}
}

// lyricsSource is the signed-in player, which can read Apple's own lyrics.
type lyricsSource interface {
	LyricsTTML(id string) (string, error)
}

// appleTTML and lrclibLyrics are vars so tests can see which one is asked.
var (
	appleTTML = func(src lyricsSource, id string) (string, error) {
		if src == nil {
			return "", nil
		}
		return src.LyricsTTML(id)
	}
	lrclibLyrics = lyrics.Fetch
)

// fetchLyricsCmd takes Apple Music's lyrics, and only asks LRCLIB, which learns
// what is being played, when Apple has none.
func fetchLyricsCmd(src lyricsSource, id, artist, title string, dur time.Duration) tea.Cmd {
	return func() tea.Msg {
		if ttml, err := appleTTML(src, id); err == nil {
			if ly := lyrics.ParseTTML(ttml); len(ly.Lines) > 0 {
				return lyricsMsg{id: id, ly: ly}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ly, err := lrclibLyrics(ctx, artist, title, dur)
		if err != nil {
			ly = lyrics.Lyrics{} // network miss = just "no lyrics", not an error banner
		}
		return lyricsMsg{id: id, ly: ly}
	}
}

func fetchArtworkCmd(id, template string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
		defer cancel()
		img, err := fetchArtwork(ctx, artworkURL(template, artworkPx))
		if err != nil {
			return artMsg{id: id} // nil image: the panel just shows lyrics only
		}
		return artMsg{id: id, img: img}
	}
}

// tileArtPx is smaller than the lyrics cover: grid tiles are a dozen cells wide,
// and ten of them download at once.
const tileArtPx = 256

func fetchTileArtCmd(id, template string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
		defer cancel()
		img, err := fetchArtwork(ctx, artworkURL(template, tileArtPx))
		if err != nil {
			return tileArtMsg{id: id} // nil image: the tile falls back to a placeholder
		}
		return tileArtMsg{id: id, img: img}
	}
}

// fetchTileArtCmds fires one fetch per entry that has an artwork template and no
// cover yet. Bubble Tea runs the batch concurrently.
func (m model) fetchTileArtCmds() []tea.Cmd {
	var cmds []tea.Cmd
	for _, tr := range m.recent {
		if _, done := m.tileArt[tr.ID]; done {
			continue
		}
		switch {
		case tr.Art != "":
			cmds = append(cmds, fetchTileArtCmd(tr.ID, tr.Art))
		case tr.Kind == "playlist":
			cmds = append(cmds, func() tea.Msg {
				return tileArtMsg{id: tr.ID, img: letterCover(tr.Title, tileArtPx)}
			})
		}
	}
	return cmds
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(), m.connectCmd(), listenStatus(m.statusCh), m.readVolume())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.gfx != nil {
			m.gfx.cellW, m.gfx.cellH = cellPixels() // a font change resizes too
		}
		if m.focus == focusRecent && !m.recentVisible() {
			m.focus = focusPlayer // the grid just shrank out of the layout
		}
	case tickMsg:
		var visualizerClose tea.Cmd
		now := time.Time(msg)
		m.t += 1.0 / 30
		if m.phase == phaseReady && m.st.Playing && m.st.Pos < m.st.Dur {
			m.st.Pos += time.Second / 30 // optimistic between polls
		}
		if m.loading != "" && m.t-m.loadStart > 12 && !m.audioInitializing() {
			m.loading = "" // give up quietly
		}
		if m.audioInitializing() && m.initTimerActive &&
			m.t-m.initStart > 30 && m.note != audioInitializingWarning {
			m.note, m.noteAt = audioInitializingWarning, m.t
		}
		if m.note != "" && m.t-m.noteAt > 6 &&
			!(m.audioInitializing() && m.note == audioInitializingWarning) {
			m.note = ""
		}
		if m.vizService != nil {
			service := m.vizService
			if service.Err() != nil {
				m.failVisualizer()
				visualizerClose = closeVisualizerCmd(service)
			} else if frame, ok := service.Latest(); ok {
				if visualizerFrameStale(now, frame.At) {
					m.vizTargets = [32]float64{}
				} else {
					m.vizTargets = frame.Bands
					m.vizLive = frame.Live
					m.vizSource = frame.Source
					m.vizOpening = false
				}
			}
		}
		if m.vizLive {
			for i := range m.vizBands {
				m.vizBands[i] += (m.vizTargets[i] - m.vizBands[i]) * 0.45
			}
		} else if !m.vizOpening {
			m.vizBands = simulatedBands(m.t, m.st.Playing)
		} else {
			m.vizBands = [32]float64{}
		}
		decayPeaks(&m.vizPeaks, m.vizBands)
		m.orbKickBase, m.orbKick = bassKick(m.orbKickBase, m.orbKick, bassLevel(m.vizBands))
		m.orbSpin, m.orbWobble = orbAdvance(m.orbSpin, m.orbWobble, m.orbKick)
		scrobble := m.advanceScrobble(time.Second / 30)
		cmds := []tea.Cmd{tick()}
		if visualizerClose != nil {
			cmds = append(cmds, visualizerClose)
		}
		if scrobble != nil {
			cmds = append(cmds, scrobble)
		}
		return m, tea.Batch(cmds...)
	case statusMsg:
		m.status = string(msg)
		return m, listenStatus(m.statusCh)
	case readyMsg:
		m.phase, m.eng = phaseReady, msg.eng
		cmds := []tea.Cmd{
			m.fetchState(),
			m.libraryCmd(), // fills the recently-played grid
		}
		// System audio capture outlives the browser, so a reconnect keeps the
		// visualizer it already has instead of opening a second source.
		if m.vizService == nil {
			m.vizOpening = true
			cmds = append(cmds, openVisualizerCmd(visualizer.OpenSystemSource))
		}
		// A machine with no session bus — a TTY or a container — simply
		// has no MPRIS, which is not an error worth showing. MPRIS is re-published
		// after a reconnect because its controls hold the old engine.
		if srv, err := mpris.Publish(mprisControls{eng: m.eng, volume: m.sys, quit: m.mprisQuit}); err == nil {
			m.mpris = srv
			if !m.mprisListening {
				m.mprisListening = true
				cmds = append(cmds, listenMPRISQuit(m.mprisQuit))
			}
		}
		return m, tea.Batch(cmds...)
	case mprisQuitMsg:
		return m.quit()
	case visualizerOpenedMsg:
		if m.phase != phaseReady || !m.vizOpening {
			if msg.service != nil {
				return m, closeVisualizerCmd(msg.service)
			}
			return m, nil
		}
		if msg.err != nil || msg.service == nil {
			m.failVisualizer()
			return m, nil
		}
		m.vizService = msg.service
		m.vizOpening = false
		m.vizLive = true
		m.vizSource = msg.source
	case failMsg:
		m.phase, m.status = phaseFail, msg.err.Error()
	case pollMsg:
		if m.eng == nil {
			return m, nil // a reconnect is in flight; readyMsg restarts the loop
		}
		return m, tea.Batch(m.fetchState(), m.readVolume())
	case sysVolumeMsg:
		m.sysOK = msg.err == nil
		if m.sysOK {
			m.sysLevel, m.sysMuted = msg.level, msg.muted
			m.applyVolume()
			m.mpris.Update(mprisState(m.st))
		}
	case stateMsg:
		// A dead session shows up two ways: isAuthorized flips false, or — once
		// the page has navigated away from MusicKit — the poll fails outright.
		// Either way it must persist, so a single hiccup cannot restart us.
		if msg.err != nil || !msg.st.Authed {
			m.badPolls++
			if m.badPolls >= badPollsToReconnect {
				return m.reconnect("session lost — signing in to Apple Music again…")
			}
		} else {
			m.badPolls = 0
		}
		var cmd tea.Cmd
		if msg.err == nil {
			wasInitializing := m.st.Initializing
			newSt := msg.st
			if m.skipping {
				// a poll already under way still names the track being left
				if newSt.QueuePos == m.st.QueuePos || len(newSt.Queue) != len(m.st.Queue) || m.t-m.skipAt > 2 {
					m.skipping = false
				} else {
					newSt.QueuePos, newSt.Now = m.st.QueuePos, m.st.Now
					newSt.Pos, newSt.Dur = m.st.Pos, m.st.Dur
				}
			}
			// keep the optimistic clock for small drift: the polled position
			// lags by up to the poll interval and would flick lyrics back
			if m.seeking {
				// until the player gets there, polls still report where it was
				d := newSt.Pos - m.seekPos
				if newSt.Now.ID != m.st.Now.ID || m.t-m.seekAt > 10 || (d > -1500*time.Millisecond && d < 3*time.Second) {
					m.seeking = false
				} else {
					newSt.Pos = m.st.Pos
				}
			}
			if newSt.Now.ID == m.st.Now.ID {
				if d := newSt.Pos - m.st.Pos; d > -1500*time.Millisecond && d < 1500*time.Millisecond {
					newSt.Pos = m.st.Pos
				}
			}
			// The list scrolls with the selection, so it goes along to each new
			// track. Between changes it is the user's to move.
			if newSt.QueuePos != m.st.QueuePos || newSt.Now.ID != m.st.Now.ID {
				m.selIdx = max(0, newSt.QueuePos)
			}
			m.st = newSt
			webVolume := newSt.Volume
			m.applyVolume()
			m.mpris.Update(mprisState(m.st))
			nowInitializing := m.st.Initializing
			if m.initPending && nowInitializing {
				m.initSeen = true
				m.initReadyPolls = 0
			}
			if nowInitializing && !m.initTimerActive {
				m.initStart = m.t
				m.initTimerActive = true
			}
			if m.initPending && !nowInitializing {
				complete := false
				if m.st.Playing {
					complete = m.initSeen || snap(m.st) != m.loadSnap
					if !complete {
						m.initReadyPolls++
						complete = m.initReadyPolls >= 2
					}
				} else {
					m.initReadyPolls = 0
				}
				if complete {
					m.resetAudioInitialization()
					m.loading = ""
				}
			}
			m.selIdx = min(m.selIdx, max(0, len(m.st.Queue)-1))
			if m.st.Err != "" {
				m.note, m.noteAt = m.st.Err, m.t // MusicKit rejection from an action
				m.failAudioInitialization()
				m.loading = ""
			} else if wasInitializing && !nowInitializing {
				m.initFailed = false
				if !m.initPending {
					m.initStart = 0
					m.initTimerActive = false
				}
			}
			if m.loading != "" && snap(m.st) != m.loadSnap && !m.audioInitializing() {
				m.loading = "" // queue switched — loading done
			}
			if id := m.st.Now.ID; id != "" && id != m.lyFor {
				m.lyFor, m.lyBusy, m.ly = id, true, lyrics.Lyrics{}
				var src lyricsSource
				if m.eng != nil { // a nil *Engine must stay a nil interface
					src = m.eng
				}
				cmd = fetchLyricsCmd(src, id, m.st.Now.Artist, m.st.Now.Title, m.st.Now.Duration)
			}
			if id := m.st.Now.ID; id != "" && id != m.artFor {
				m.artFor, m.art = id, nil
				if cached, ok := m.artCache.get(id); ok {
					m.art = cached
					m.applyAutoTheme()
				} else if tmpl := m.st.Now.Art; tmpl != "" {
					cmd = tea.Batch(cmd, fetchArtworkCmd(id, tmpl))
				}
			}
			// A non-flat EQ that is not yet attached to the current <audio>
			// element covers first playback, element swaps and page
			// reloads/reconnects with one mechanism: just keep re-asking.
			if m.st.Now.ID != "" && !m.st.EQ && !eqIsFlat(m.eqGains) {
				eng, gains := m.eng, m.eqGains
				cmd = tea.Batch(cmd, doCmd(func() error { return eng.SetEQ(gains) }))
			}
			if m.sysOK && webVolume != 100 {
				eng := m.eng
				cmd = tea.Batch(cmd, doCmd(func() error { return setWebVolume(eng, 100) }))
			}
		}
		poll := tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return pollMsg{} })
		return m, tea.Batch(poll, cmd)
	case lyricsMsg:
		if msg.id == m.lyFor {
			m.ly, m.lyBusy = msg.ly, false
		}
	case artMsg:
		if msg.id == m.artFor && msg.img != nil {
			m.art = msg.img
			m.artCache.put(msg.id, msg.img)
			m.applyAutoTheme()
		}
	case scrobbleMsg:
		m.note, m.noteAt = string(msg), m.t
	case noteMsg:
		m.note, m.noteAt = string(msg), m.t
		m.loading = "" // action failed — stop the spinner
		if m.st.Initializing || m.initPending {
			m.failAudioInitialization()
		}
	case searchMsg:
		// Recently played only comes with a library load, and is wanted even
		// when a newer request has the list by now.
		var covers tea.Cmd
		if len(msg.res.Recent) > 0 {
			m.recent = msg.res.Recent
			m.recentSel = min(m.recentSel, len(m.recent)-1)
			covers = tea.Batch(m.fetchTileArtCmds()...)
		}
		if msg.seq != m.sSeq {
			return m, covers
		}
		m.sBusy = false
		if msg.err != nil {
			m.note, m.noteAt = msg.err.Error(), m.t
		}
		// Apple grants the library and the listening history as separate
		// privileges, so one can be refused while the other answers — whatever
		// did arrive is shown alongside the reason rather than dropped with it.
		m.sRes, m.sSel, m.sInput = msg.res, 0, msg.keepInput
		if !msg.keepInput && m.sTab == 0 {
			m.sTab = 1 // catalog search has no RECENT — land on SONGS
		}
		return m, covers
	case tileArtMsg:
		if m.tileArt == nil {
			m.tileArt = map[string]image.Image{}
		}
		m.tileArt[msg.id] = msg.img // nil is a valid "tried and failed" marker
	case accountMsg:
		m.acctLoading = false
		if msg.err == nil {
			m.acct = msg.acct
		}
		// A failed lookup is not worth a banner: the overlay still shows
		// "signed in" and the one thing it is there for still works.
	case signedOutMsg:
		m.acctOpen, m.acctBusy, m.acct = false, false, engine.Account{}
		if msg.err != nil {
			m.note, m.noteAt = "sign out failed: "+msg.err.Error(), m.t
			return m, nil
		}
		return m.reconnect("signed out — sign in to Apple Music")
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		if m.configDialogOpen() && msg.String() != "ctrl+c" {
			return m.updateConfigDialog(msg)
		}
		// Any key dismisses help, and that key does nothing else — reading the
		// list should never fire the command you were looking up.
		if m.helpOpen {
			m.helpOpen = false
			return m, nil
		}
		if m.quitOpen {
			return m.updateQuit(msg)
		}
		if m.acctOpen {
			return m.updateAccount(msg)
		}
		if m.searchOpen {
			return m.updateSearch(msg)
		}
		return m.updateKeys(msg)
	}
	return m, nil
}

// Focus zones, cycled by Tab in visual order down the left column and then to
// the transport bar.
const (
	focusQueue = iota
	focusRecent
	focusPlayer
)

// recentCols is how many cover tiles sit in a grid row. Fixed at two: it keeps
// the tiles readable at the width the left column actually gets.
const recentCols = 2

// recentPanelHeight is the on-screen height of the recently-played grid for a
// given top-area height, or 0 when the terminal is too short to fit both the
// grid and a usable queue.
func recentPanelHeight(topH int) int {
	h := topH * 46 / 100
	if h > 16 {
		h = 16 // past this the covers stop growing — width is the binding limit
	}
	if h < 9 {
		return 0 // tiles this short are unreadable — give the queue the space
	}
	return h
}

// recentVisible reports whether the grid is on screen and therefore focusable.
func (m model) recentVisible() bool {
	return m.layout().recH > 0
}

func (m model) updateKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.phase != phaseReady {
		if s := msg.String(); s == "q" || s == "ctrl+c" {
			m.closeVisualizerAsync()
			return m, tea.Quit
		}
		return m, nil
	}
	if m.audioInitializing() {
		key := msg.String()
		// Every new track reports initializing while it loads. Only a new queue
		// still being set up has nothing to skip through yet.
		if (key == "n" || key == "p") && !m.initPending {
			key = ""
		}
		switch key {
		case " ", "n", "p", "enter":
			m.note, m.noteAt = audioInitializingText, m.t
			return m, nil
		}
	}
	eng := m.eng
	if m.eqOpen {
		switch msg.String() {
		case "esc", "Q":
			m.eqOpen = false
			return m, nil
		case "left", "h":
			m.eqSel = (m.eqSel + 9) % 10
			return m, nil
		case "right", "l":
			m.eqSel = (m.eqSel + 1) % 10
			return m, nil
		case "down", "j":
			m.eqGains[m.eqSel] = clampEQGain(m.eqGains[m.eqSel] - 1)
			saveEQGains(m.eqGains)
			gains := m.eqGains
			return m, doCmd(func() error { return eng.SetEQ(gains) })
		case "up", "k":
			m.eqGains[m.eqSel] = clampEQGain(m.eqGains[m.eqSel] + 1)
			saveEQGains(m.eqGains)
			gains := m.eqGains
			return m, doCmd(func() error { return eng.SetEQ(gains) })
		case "P":
			m.eqGains = nextEQPreset(m.eqGains)
			saveEQGains(m.eqGains)
			gains := m.eqGains
			return m, doCmd(func() error { return eng.SetEQ(gains) })
		case "0":
			m.eqGains = [10]int{}
			saveEQGains(m.eqGains)
			gains := m.eqGains
			return m, doCmd(func() error { return eng.SetEQ(gains) })
		}
	}
	switch msg.String() {
	case "q":
		if m.tooSmall() {
			return m.quit() // there is no room to ask
		}
		m.quitOpen, m.quitSel = true, quitYes
	case "ctrl+c":
		return m.quit()
	case "tab":
		m.focus = (m.focus + 1) % 3
		if m.focus == focusRecent && !m.recentVisible() {
			m.focus = focusPlayer
		}
	case " ":
		m.st.Playing = !m.st.Playing
		return m, doCmd(eng.PlayPause)
	case "n":
		return m.skip(1, eng.Next)
	case "p":
		return m.skip(-1, eng.Prev)
	case "s":
		return m, doCmd(eng.ToggleShuffle)
	case "r":
		return m, doCmd(eng.CycleRepeat)
	case "?":
		m.helpOpen = true
	case "a":
		m.acctOpen, m.acctLoading = true, true
		return m, accountCmd(eng)
	case "v":
		m.vizMode = (m.vizMode + 1) % vizModes
		saveVizMode(m.vizMode)
		m.note, m.noteAt = "visualizer · "+vizModeName(m.vizMode), m.t
	case "Q":
		m.eqOpen = true
	case "R": // reload the web player when it wedges
		m.note, m.noteAt = "reloading engine…", m.t
		m.lyFor = ""
		m.resetAudioInitialization()
		return m, doCmd(eng.Reload)
	case "/":
		return m.openSearch()
	case "j", "down":
		switch m.focus {
		case focusQueue:
			m.selIdx = min(m.selIdx+1, max(0, len(m.st.Queue)-1))
		case focusRecent:
			m.recentSel = min(m.recentSel+recentCols, max(0, len(m.recent)-1))
		default:
			return m.changeVolume(-5)
		}
	case "k", "up":
		switch m.focus {
		case focusQueue:
			m.selIdx = max(m.selIdx-1, 0)
		case focusRecent:
			m.recentSel = max(m.recentSel-recentCols, 0)
		default:
			return m.changeVolume(5)
		}
	case "enter":
		if m.focus == focusQueue && len(m.st.Queue) > 0 {
			i := m.selIdx
			m.loading = m.st.Queue[i].Title
			m.loadSnap, m.loadStart, m.loadHideQueue = snap(m.st), m.t, false
			return m, doCmd(func() error { return eng.JumpTo(i) })
		}
		if m.focus == focusRecent && m.recentSel < len(m.recent) {
			tr := m.recent[m.recentSel]
			m.loading, m.loadSnap, m.loadStart = tr.Title, snap(m.st), m.t
			m.loadHideQueue = true // an album or playlist replaces the whole queue
			m.beginAudioInitialization()
			kind, id := tr.Kind, tr.ID
			return m, doCmd(func() error { return eng.Play(kind, id) })
		}
	case "left":
		if m.focus == focusRecent {
			m.recentSel = max(m.recentSel-1, 0)
			return m, nil
		}
		if m.focus == focusPlayer {
			return m.seek(max(m.st.Pos-5*time.Second, 0))
		}
	case "right":
		if m.focus == focusRecent {
			m.recentSel = min(m.recentSel+1, max(0, len(m.recent)-1))
			return m, nil
		}
		if m.focus == focusPlayer {
			return m.seek(min(m.st.Pos+5*time.Second, m.st.Dur))
		}
	}
	return m, nil
}

// pad truncates/pads a styled line to exactly w columns.
func pad(s string, w int) string {
	n := width(s)
	if n > w || strings.ContainsAny(s, "\n\r\t") {
		s = lipgloss.NewStyle().MaxWidth(w).Render(s)
		n = lipgloss.Width(s)
	}
	return s + strings.Repeat(" ", max(0, w-n))
}

// centeredRows puts s in the middle of a w×rows block.
func centeredRows(s string, w, rows int) string {
	return middleRow(strings.Repeat(" ", max(0, (w-lipgloss.Width(s))/2))+s, w, rows)
}

// middleRow is a w×rows block that is blank but for s on its middle row.
func middleRow(s string, w, rows int) string {
	var b strings.Builder
	for r := 0; r < rows; r++ {
		line := ""
		if r == rows/2 {
			line = s
		}
		b.WriteString(pad(line, w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// panel draws a bordered box. accentNow is the (possibly bass-pulsed) accent
// used for the focused border; callers pass m.pulsedAccent().
func panel(title, body string, w, h int, focused bool, accentNow lipgloss.Color) string {
	bc, tc := borderDim, fgFaint
	if focused {
		bc, tc = accentNow, accentHi
	}
	head := lipgloss.NewStyle().Foreground(tc).Bold(true).Render(" " + title)
	return box(pad(head, w)+"\n"+body, w, h, bc)
}

func (m model) queuePanel(w, h int) string {
	var b strings.Builder
	rows := h - 1
	if m.loading != "" && m.loadHideQueue {
		line := lipgloss.NewStyle().Foreground(accentHi).Render(" "+m.spinner()+" ") +
			lipgloss.NewStyle().Foreground(fgDim).Render("loading ") +
			lipgloss.NewStyle().Foreground(fgBright).Bold(true).Render(m.loading) +
			lipgloss.NewStyle().Foreground(fgDim).Render("…")
		return middleRow(line, w, rows)
	}
	q := m.st.Queue
	if len(q) == 0 {
		empty := lipgloss.NewStyle().Foreground(fgFaint).Render(" queue is empty — press / to search")
		return pad(empty, w)
	}
	start := m.queueStart(rows)
	for r := 0; r < rows; r++ {
		i := start + r
		if i >= len(q) {
			b.WriteString(pad("", w) + "\n")
			continue
		}
		tr := q[i]
		prefix, ts, as := "  ", fgDim, fgFaint
		if i == m.st.QueuePos {
			prefix, ts, as = "▶ ", fgBright, fgDim
		}
		left := colored(accentHi, false, prefix) +
			colored(ts, false, tr.Title) +
			colored(as, false, " — "+tr.Artist)
		dur := colored(fgFaint, false, fmtTime(tr.Duration))
		gap := w - width(left) - width(dur) - 1
		line := left + strings.Repeat(" ", max(1, gap)) + dur
		if m.focus == focusQueue && i == m.selIdx {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
		}
		b.WriteString(pad(line, w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// queueStart is the first track on screen: the list scrolls with the selection.
func (m model) queueStart(rows int) int {
	return max(0, min(m.selIdx-rows/2, len(m.st.Queue)-rows))
}

// recentTiles sizes the covers of the grid for a panel w wide with rows for its
// body, and the space between them. ok is false when they would be too small.
func recentTiles(w, rows int) (artCols, artRows, gap int, ok bool) {
	// Covers are square in half-block cells: two columns per row. Start from the
	// height available and shrink if the width is the tighter bound.
	const minGap = 2
	artRows = rows - 2 // two text lines under every cover
	artCols = artRows * 2
	if maxCols := (w - (recentCols+1)*minGap) / recentCols; artCols > maxCols {
		artCols = maxCols - maxCols%2
		artRows = artCols / 2
	}
	// The slack spreads into equal margins at both edges and between the tiles,
	// which centers the row in the panel.
	gap = (w - recentCols*artCols) / (recentCols + 1)
	return artCols, artRows, gap, artCols >= 6 && artRows >= 2
}

// recentTitle counts the grid rows so the scroll position is visible.
func (m model) recentTitle() string {
	if len(m.recent) == 0 {
		return "RECENTLY PLAYED"
	}
	rows := (len(m.recent) + recentCols - 1) / recentCols
	return fmt.Sprintf("RECENTLY PLAYED · %d/%d", m.recentSel/recentCols+1, rows)
}

// placeholderTile stands in until a cover arrives, or forever when the entry has
// no artwork at all.
func placeholderTile(w, h int) []string {
	out := make([]string, h)
	for r := range out {
		out[r] = colored(borderDim, false, strings.Repeat("░", w))
	}
	return out
}

// recentPanel draws one row of cover tiles from the recently-played list.
// Rows scroll with ↑/↓; ←/→ move between the tiles of the current row.
func (m model) recentPanel(w, h int) string {
	faint := lipgloss.NewStyle().Foreground(fgFaint)
	rows := h - 1
	if len(m.recent) == 0 {
		return centeredRows(faint.Render(" nothing played yet"), w, rows)
	}
	artCols, artRows, gap, ok := recentTiles(w, rows)
	if !ok {
		return centeredRows(faint.Render(" pane too narrow for covers"), w, rows)
	}
	// Tiles are exactly as wide as their cover, so a caption never sticks out
	// past the artwork above it.
	tileW := artCols

	start := m.recentSel / recentCols * recentCols
	grid := make([]string, artRows+2)
	for c := 0; c < recentCols; c++ {
		for r := range grid {
			grid[r] += strings.Repeat(" ", gap)
		}
		i := start + c
		if i >= len(m.recent) {
			for r := range grid {
				grid[r] += strings.Repeat(" ", tileW)
			}
			continue
		}
		tr := m.recent[i]
		cover := placeholderTile(artCols, artRows)
		if img := m.tileArt[tr.ID]; img != nil {
			cover = m.cover(img, artCols, artRows)
		}
		for r := 0; r < artRows; r++ {
			line := ""
			if r < len(cover) {
				line = cover[r]
			}
			grid[r] += pad(line, tileW)
		}
		ts, as, mark := lipgloss.NewStyle().Foreground(fgDim), faint, " "
		if m.focus == focusRecent && i == m.recentSel {
			ts = lipgloss.NewStyle().Foreground(accentHi).Bold(true)
			as = lipgloss.NewStyle().Foreground(fgDim)
			mark = "▸"
		}
		title := pad(ts.Render(mark+tr.Title), tileW)
		artist := pad(as.Render(" "+tr.Artist), tileW)
		if m.focus == focusRecent && i == m.recentSel {
			sel := lipgloss.NewStyle().Background(selBg)
			title, artist = sel.Render(title), sel.Render(artist)
		}
		grid[artRows] += title
		grid[artRows+1] += artist
	}
	for r := range grid {
		grid[r] = pad(grid[r], w)
	}
	for len(grid) < rows {
		grid = append(grid, pad("", w))
	}
	return strings.Join(grid[:rows], "\n")
}

func liveBarHeights(bands [32]float64, bars, rows int) []float64 {
	if bars <= 0 {
		return nil
	}
	heights := make([]float64, bars)
	for i := range heights {
		start := i * len(bands) / bars
		end := (i + 1) * len(bands) / bars
		if end <= start {
			end = start + 1
		}
		end = min(end, len(bands))

		var peak float64
		for _, value := range bands[start:end] {
			peak = max(peak, value)
		}
		heights[i] = min(peak*1.15, 1) * float64(max(rows, 0))
	}
	return heights
}

// peakDecay is the fall rate of the hold markers, per 30 fps frame.
const peakDecay = 0.012

// decayPeaks makes each peak follow its band up instantly and fall slowly —
// the Winamp behaviour.
func decayPeaks(peaks *[32]float64, bands [32]float64) {
	for i := range peaks {
		if bands[i] > peaks[i] {
			peaks[i] = bands[i]
			continue
		}
		peaks[i] = max(peaks[i]-peakDecay, 0)
	}
}

// bandsLevel is the overall loudness: the mean of all bands.
func bandsLevel(bands [32]float64) float64 {
	sum := 0.0
	for _, v := range bands {
		sum += v
	}
	return sum / float64(len(bands))
}

// bassLevel is the mean of the four lowest bands — what drives the pulse.
func bassLevel(bands [32]float64) float64 {
	sum := 0.0
	for _, v := range bands[:4] {
		sum += v
	}
	return sum / 4
}

// pulseAmount is the current bass energy, or 0 when the pulse is switched off.
func (m model) pulseAmount() float64 {
	if !configBool(m.cfg, "visualizer.pulse", true) || !m.st.Playing {
		return 0
	}
	return bassLevel(m.vizBands)
}

func (m model) pulsedAccent() lipgloss.Color { return pulse(accent, m.pulseAmount()) }

// simulatedBands is the fallback animation, moved out of vizPanel so the peak
// markers see the same values in live and simulated modes.
func simulatedBands(t float64, playing bool) [32]float64 {
	var bands [32]float64
	for i := range bands {
		x := t*1.35 + float64(i)*0.55
		a := 0.24 + 0.62*math.Abs(math.Sin(x))*(0.5+0.5*math.Sin(t*0.43+float64(i)*1.9))
		if !playing {
			a *= 0.06 // ponytail: bars just collapse on pause, no decay animation
		}
		bands[i] = min(max(a, 0), 1)
	}
	return bands
}

// barZoneColor picks accentLo/accent/accentHi by how high up the bar area a
// row sits. Shared by the visualizer and the EQ panel so the two can't drift
// apart on this.
func barZoneColor(level float64, rows int) lipgloss.Color {
	zone := level / float64(rows)
	switch {
	case zone > 0.66:
		return accentHi
	case zone > 0.33:
		return accent
	default:
		return accentLo
	}
}

type barCellKind int

const (
	barCellEmpty barCellKind = iota
	barCellFull
	barCellPartial
	barCellPeak
)

// barPartialGlyphs is the fractional top-of-bar cell, empty to full.
var barPartialGlyphs = []rune("▁▂▃▄▅▆▇█")

// barCellAt decides what one column draws at one row: full once its bar
// height reaches this row's level (counting rows from the bottom of the bar
// area), a fractional glyph for the row the bar's top lands in, a peak marker
// above that if one is tracked and lands here, otherwise empty. Shared by the
// visualizer and the EQ panel.
func barCellAt(height, level, peak float64, hasPeak bool) (kind barCellKind, glyph rune) {
	switch {
	case height >= level:
		return barCellFull, 0
	case height > level-1:
		return barCellPartial, barPartialGlyphs[min(7, int((height-level+1)*8))]
	case hasPeak && peak > level-1 && peak <= level:
		return barCellPeak, 0
	default:
		return barCellEmpty, 0
	}
}

func (m model) vizPanel(w, h int) string {
	switch m.vizMode {
	case vizTorus:
		return orbPanel(w, h-1, m.orbSpin, m.orbWobble, m.vizBands)
	case vizSphere:
		return spherePanel(w, h-1, m.orbSpin, m.orbWobble, m.orbKick, m.vizBands)
	}
	rows, bars := h-1, max(1, w/3)
	heights := liveBarHeights(m.vizBands, bars, rows)
	var peaks []float64
	if configBool(m.cfg, "visualizer.peaks", true) {
		peaks = liveBarHeights(m.vizPeaks, bars, rows)
	}
	var b strings.Builder
	for r := 0; r < rows; r++ {
		level := float64(rows - r)
		color := barZoneColor(level, rows)
		var row strings.Builder
		for i := 0; i < bars; i++ {
			peak := 0.0
			if peaks != nil {
				peak = peaks[i]
			}
			switch kind, glyph := barCellAt(heights[i], level, peak, peaks != nil); kind {
			case barCellFull:
				row.WriteString(colored(color, false, "██"))
			case barCellPartial:
				row.WriteString(colored(color, false, string(glyph)+string(glyph)))
			case barCellPeak:
				row.WriteString(colored(fgDim, false, "▔▔"))
			default:
				row.WriteString("  ")
			}
			row.WriteString(" ")
		}
		b.WriteString(pad(" "+row.String(), w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) lyricsPanel(w, h int) string {
	rows := h - 1
	artCols, artRows := 0, 0
	if configBool(m.cfg, "artwork.enabled", true) && m.art != nil {
		artCols, artRows = artworkLayout(w, rows, configInt(m.cfg, "artwork.min_lyrics_width", 30), m.lyricsWidth())
	}
	textW := w
	if artCols > 0 {
		textW = w - artCols - artworkGap
	}
	text := m.lyricsText(textW, rows)
	if artCols == 0 {
		return text
	}
	cover := m.cover(m.art, artCols, artRows)
	lines := strings.Split(text, "\n")
	top := (rows - artRows) / 2
	var b strings.Builder
	for r := 0; r < rows; r++ {
		line := ""
		if r < len(lines) {
			line = lines[r]
		}
		// Center the cover vertically against the lyrics block.
		left := strings.Repeat(" ", artCols)
		if r >= top && r-top < len(cover) {
			left = cover[r-top]
		}
		b.WriteString(left + strings.Repeat(" ", artworkGap) + pad(line, textW) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// lyricsWidth is how many columns the lyrics actually use: the widest line plus
// the one-column indent lyricsText draws. Zero when there are no lines, which
// leaves the cover bounded by the configured minimum instead.
func (m model) lyricsWidth() int {
	n := 0
	for _, l := range m.ly.Lines {
		if w := lipgloss.Width(l.Text); w > n {
			n = w
		}
	}
	if n == 0 {
		return 0
	}
	return n + 1
}

// lyricsText is the text column of the lyrics panel, sized independently of the
// cover so the two can sit side by side.
func (m model) lyricsText(w, rows int) string {
	faint := lipgloss.NewStyle().Foreground(fgFaint)
	switch {
	case m.lyBusy:
		return middleRow(faint.Render(" "+m.spinner()+" looking up lyrics…"), w, rows)
	case len(m.ly.Lines) == 0:
		return middleRow(faint.Render(" no lyrics for this track"), w, rows)
	}
	// pick the line to center on: by timestamp when synced, by progress when plain
	cur := -1
	if m.ly.Synced {
		cur = m.ly.Current(m.st.Pos)
	} else if m.st.Dur > 0 {
		cur = int(float64(m.st.Pos) / float64(m.st.Dur) * float64(len(m.ly.Lines)))
	}
	start := max(0, min(cur-rows/2, len(m.ly.Lines)-rows))
	var b strings.Builder
	for r := 0; r < rows; r++ {
		i := start + r
		if i >= len(m.ly.Lines) {
			b.WriteString(pad("", w) + "\n")
			continue
		}
		text := m.ly.Lines[i].Text
		fg, bold := fgFaint, false // past lines
		if i > cur {
			fg = fgDim // upcoming, slightly brighter
		}
		if m.ly.Synced && i == cur {
			fg, bold = accentHi, true
			if text == "" {
				text = "♪"
			}
		}
		b.WriteString(pad(colored(fg, bold, " "+text), w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func fmtTime(d time.Duration) string {
	s := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// fmtLongTime is fmtTime with an hours field for queue totals.
func fmtLongTime(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s%3600)/60, s%60)
	}
	return fmtTime(d)
}

// queueTitle labels the queue panel with the position and the time left,
// counting the unplayed part of the current track plus everything after it.
func (m model) queueTitle() string {
	q := m.st.Queue
	if len(q) == 0 || m.st.QueuePos < 0 || m.st.QueuePos >= len(q) {
		return "QUEUE"
	}
	left := q[m.st.QueuePos].Duration - m.st.Pos
	if left < 0 {
		left = 0
	}
	for _, tr := range q[m.st.QueuePos+1:] {
		left += tr.Duration
	}
	return fmt.Sprintf("QUEUE · %d/%d · %s left",
		m.st.QueuePos+1, len(q), fmtLongTime(left))
}

func (m model) transportPanel(w int) string {
	icon := "⏸"
	if !m.st.Playing {
		icon = "▶"
	}
	dim := func(s string) string { return colored(fgDim, false, s) }
	faint := func(s string) string { return colored(fgFaint, false, s) }
	pink := func(s string) string { return colored(accentHi, false, s) }

	title, artist := m.st.Now.Title, m.st.Now.Artist
	if title == "" {
		title, artist = "nothing playing", "press / to find music"
	}
	hints := transportHints(m.focus)
	if m.eqOpen {
		hints = eqHints
	}
	if m.note != "" {
		hints = m.note + " "
	}
	l1 := pink(" ▀▀ ") + colored(fgBright, true, title) + faint(" — "+artist)
	if album := m.st.Now.Album; album != "" {
		l1 += faint(" · " + album)
	}
	if m.audioInitializing() {
		l1 = m.audioInitializingLine()
	} else if m.loading != "" {
		l1 = pink(" "+m.spinner()+" ") +
			dim("loading ") + colored(fgBright, true, m.loading) + dim("…")
	}
	// The hints share this row with the track title, so on a narrow terminal
	// there may be no room for them. pad() truncates silently, which is how the
	// old line lost its tail without anyone noticing; drop to the short form
	// instead, and then to nothing, so whatever is shown is shown whole.
	hints = fitHints(hints, w-width(l1)-1)
	r1 := faint(hints)
	line1 := l1 + strings.Repeat(" ", max(1, w-width(l1)-width(r1))) + r1

	volSegs := min((m.st.Volume+9)/17, 6) // 0..6 segments
	volSt := faint
	if m.focus == focusPlayer {
		volSt = pink
	}
	shuf, rep := "off", [3]string{"off", "one", "all"}[min(m.st.Repeat, 2)]
	if m.st.Shuffle {
		shuf = "on"
	}
	r2 := faint(fmt.Sprintf("⇄ %s  ↻ %s  vol ", shuf, rep)) +
		volSt(strings.Repeat("▮", volSegs)+strings.Repeat("▯", 6-volSegs)) +
		dim(fmt.Sprintf(" %d%% ", m.st.Volume))
	times := fmtTime(m.st.Pos) + " "
	timee := " " + fmtTime(m.st.Dur)
	_, barW := m.progressGeometry(w)
	frac := 0.0
	if m.st.Dur > 0 {
		frac = min(float64(m.st.Pos)/float64(m.st.Dur), 1)
	}
	filled := int(frac * float64(barW))
	bar := m.progressBar(barW, filled)
	l2 := colored(accent, false, " ▄▄ ") +
		pink(icon+" ") + dim(times) + bar + dim(timee)
	line2 := l2 + strings.Repeat(" ", max(1, w-width(l2)-width(r2))) + r2
	return pad(line1, w) + "\n" + pad(line2, w)
}

// progressBar draws one even bar, the played part of it in the accent color.
func (m model) progressBar(barW, filled int) string {
	const block = "▅"
	return colored(pulse(accentHi, m.pulseAmount()), false, strings.Repeat(block, filled)) +
		colored(borderDim, false, strings.Repeat(block, max(0, barW-filled)))
}

func (m model) bootView() string {
	// The subtitle, the status and the gaps around them need the other rows.
	logo := lipgloss.NewStyle().Foreground(accentHi).Bold(true).Render(strings.Join(banner(m.w-4, m.h-8), "\n"))
	sub := lipgloss.NewStyle().Foreground(fgFaint).Render("apple music in your terminal")
	var line string
	if m.phase == phaseFail {
		full := lipgloss.NewStyle().Foreground(accent).Render("✕ "+m.status) +
			lipgloss.NewStyle().Foreground(fgFaint).Render("  ·  q quit")
		// Wrap instead of letting the fixed-grid renderer clip long errors —
		// open()'s AMTUI_CHROME hint must stay readable on an 80-col terminal.
		line = lipgloss.NewStyle().Width(max(1, min(m.w-4, 76))).Render(full)
	} else {
		line = lipgloss.NewStyle().Foreground(fgDim).Render(m.spinner() + " " + m.status)
	}
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center,
		logo+"\n"+sub+"\n\n"+line)
}

// mosaicCovers is whether covers are wanted as half blocks even where the
// terminal could show the picture itself.
func mosaicCovers(cfg map[string]string) bool { return configBool(cfg, "artwork.mosaic", false) }

// cover draws artwork as real pixels where the terminal can, else half blocks.
func (m model) cover(img image.Image, cols, rows int) []string {
	if m.gfx.ready() {
		return m.gfx.place(img, cols, rows)
	}
	return renderArtwork(img, cols, rows)
}

func (m model) View() string {
	if m.gfx != nil {
		m.gfx.reset()
	}
	m.cursor.set(m.searchCursor())
	v := m.view()
	if m.quitOpen && !m.tooSmall() {
		x, y := m.quitOrigin()
		v = overlayBlock(v, m.quitDialog(), x, y)
	}
	if m.configDialogOpen() {
		x, y := m.configDialogOrigin()
		v = overlayBlock(v, m.configDialog(), x, y)
	}
	if m.gfx != nil {
		v = m.gfx.paint(v)
	}
	return v
}

func (m model) tooSmall() bool { return m.w < 70 || m.h < 22 }

func (m model) view() string {
	if m.tooSmall() {
		return "\n  terminal too small — need at least 70×22\n"
	}
	if m.phase != phaseReady {
		return m.bootView()
	}
	if m.helpOpen {
		return m.helpView()
	}
	if m.acctOpen {
		return m.accountView()
	}
	lay := m.layout()

	left := panel(m.queueTitle(), m.queuePanel(lay.qw, lay.qh), lay.qw, lay.qh,
		m.focus == focusQueue, m.pulsedAccent())
	if lay.recH > 0 {
		left = stack(left,
			panel(m.recentTitle(), m.recentPanel(lay.qw, lay.recH-2), lay.qw, lay.recH-2,
				m.focus == focusRecent, m.pulsedAccent()))
	}
	var vizTitle, vizBody string
	if m.eqOpen {
		vizTitle = eqTitle(m.eqGains, m.eqSel)
		vizBody = eqPanel(lay.vw, lay.vh-2, m.eqGains, m.eqSel)
	} else if m.st.Now.ID == "" {
		// Nothing loaded: the logo stands where the visualizer will be.
		rows := lay.vh - 3
		logo := lipgloss.NewStyle().Foreground(accentHi).Bold(true).Render(strings.Join(banner(lay.vw-2, rows), "\n"))
		vizTitle, vizBody = m.visualizerTitle(), lipgloss.Place(lay.vw, rows, lipgloss.Center, lipgloss.Center, logo)
	} else {
		vizTitle, vizBody = m.visualizerTitle(), m.vizPanel(lay.vw, lay.vh-2)
	}
	viz := panel(vizTitle, vizBody, lay.vw, lay.vh-2, false, m.pulsedAccent())
	lyr := panel("LYRICS", m.lyricsPanel(lay.vw, lay.lh), lay.vw, lay.lh, false, m.pulsedAccent())
	top := beside(left, stack(viz, lyr))

	tw := m.w - 2
	border := borderDim
	if m.focus == focusPlayer {
		border = m.pulsedAccent()
	}
	transport := box(m.transportPanel(tw), tw, 0, border)

	frame := stack(m.tabBar(), top, transport)
	if m.searchOpen {
		frame = overlayBlock(frame, m.searchDropdown(), lipgloss.Width(m.playerTab()), tabBarH)
	}
	return frame
}

// version is stamped at build time with -ldflags "-X main.version=...".
// Release builds carry the tag; a plain `go build` stays "dev".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("amtui %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
			return
		case "lastfm-auth":
			os.Exit(runLastfmAuth())
		}
	}
	m := model{
		statusCh:  make(chan string, 8),
		status:    "starting…",
		mprisQuit: make(chan struct{}, 1),
		cursor:    &cursor{},
	}
	m.sys = newSystemVolume(sysvolume.New())
	writeDefaultConfig()
	m.cfg = loadConfig()
	m.mistakes = loadConfigMistakes()
	m.vizMode = loadVizMode()
	m.eqGains = loadEQGains()
	m.scrobbler = newScrobbler(m.cfg)
	m.artCache = newArtCache(8)
	if !mosaicCovers(m.cfg) && terminalHasSixel() {
		m.gfx = &graphics{}
	}
	t := themeFromConfig(m.cfg)
	m.themeName = t.name
	applyTheme(t)
	// Cell motion rather than all motion: the app only reacts to clicks and the
	// wheel, and all-motion floods the loop with a message per pointer move.
	opts := []tea.ProgramOption{tea.WithAltScreen(), tea.WithMouseCellMotion()}
	opts = append(opts, tea.WithOutput(syncOutput{f: os.Stdout, cursor: m.cursor}))
	p := tea.NewProgram(m, opts...)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
