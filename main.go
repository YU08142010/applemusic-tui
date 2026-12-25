package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	colorful "github.com/lucasb-eyer/go-colorful"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lastfm"
	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/mpris"
	"github.com/YU08142010/applemusic-tui/sysvolume"
	"github.com/YU08142010/applemusic-tui/visualizer"
)

const (
	audioInitializingText     = "initializing Apple Music audio…"
	audioInitializingWarning  = "Apple Music is still initializing · : reload player"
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
		res []engine.Track
		err error
		seq int // which request this answers
	}
	lyricsMsg struct {
		id string // track the lyrics belong to
		ly lyrics.Lyrics
	}
	artMsg struct {
		id  string // track the artwork belongs to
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
	closing chan struct{} // closed once the browser left behind has gone

	w, h   int
	t      float64 // seconds since start, drives animation
	phase  phase
	status string
	// signing in from the terminal: the engine asks, the form answers
	askCh chan signMsg
	form  *signForm
	note  string
	// what is wrong in config.toml, until the box listing it is closed
	mistakes []configMistake
	noteAt   float64 // m.t when the note was set; expires after 6s
	eng      *engine.Engine
	st       engine.State
	focus    int // focusQueue, focusPlayer or focusLyrics
	// picking up where the last run left off
	resume, restored bool
	saved            resumeState
	// the lyrics' line cursor, while the person is reading around
	lyBrowse bool
	lyCursor int
	lyAt     float64

	// from the config, see uiconfig.go
	noQueue, noLyrics, noViz bool
	tile                     *tileSpec // nil for the standard layout
	largeBar                 bool      // the four-row transport, where it fits
	noHints, noMouse         bool
	shortHints, showQuality  bool          // see playerbar.go
	wholeCells               bool          // ui.smooth_progress is off
	videos                   bool          // [ui] video
	clockAt                  time.Time     // when the position was last moved on
	drift                    time.Duration // how far the player is ahead, still to be made up
	remaining                bool          // the time left, not the length
	queueWidth, volumeBy     int
	scrollStep               float64
	coverGate                chan struct{} // how many chart covers are read at once
	selIdx                   int

	lib libraryView // the Library tab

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
	ly    lyrics.Lyrics
	lyFor string // track ID the fetch was fired for
	// the translation under the lines is put away
	lyTransOff bool
	lyBusy     bool

	// album artwork for the current track
	art      image.Image
	artFor   string    // track ID the image belongs to
	artCache *artCache // decoded covers, shared across tracks
	gfx      *graphics // sixel drawing; nil keeps the half-block artwork
	marq     *marquee  // where long names are in their scrolling

	// real spectrum; falls back to fake animation
	vizService  *visualizer.Service
	vizOpening  bool
	vizLive     bool
	vizSource   string
	vizTerminal bool
	vizFailedAt float64
	vizBands    [32]float64 // smoothed, 0..1
	vizTargets  [32]float64
	vizPeaks    [32]float64 // peak-hold markers, decay slowly
	viz         *vizState   // what the visualizers keep from tick to tick
	pn          *panelStore // what the layout's other panels have read
	src         panelSource // in place of eng, in tests
	panelAt     string      // the panel with the keys, under focusPanel
	layouts     []namedLayout
	layoutAt    string
	themeFor    string  // the name the clock last chose
	idleAt      float64 // m.t of the last key or click
	saver       bool
	vizMode     int     // an index of vizKinds, persisted across runs
	orbSpin     float64 // torus rotation, accelerated by the beat
	orbWobble   float64 // torus tilt oscillation
	orbKick     float64 // 0..1 beat strength, spikes on a bass hit
	orbKickBase float64 // running average the kick is measured against

	helpOpen bool // the ? overlay; any key dismisses it

	// EQ panel, swapped in for the visualizer by Q; gains persisted to disk
	eqOpen    bool
	eqAuto    bool   // the preset follows the genre
	autoFor   string // the song whose genre was last asked for
	bioOpen   bool   // the whole biography, popped up from the artist page
	bioScroll int

	// from the config; see settings.go
	stillTitles bool              // long names are cut, not scrolled
	quitAtOnce  bool              // q does not ask
	seekBy      time.Duration     // how far ← and → go, 0 for the default
	genres      map[string]string // presets chosen for genres

	eqGains    [10]int
	eqCustom   [10]int // the mix last made by hand
	eqOff      bool
	eqPick     *int          // the row chosen in the list P opens, nil while closed
	layoutPick *layoutPicker // the list L opens
	palette    *palette      // the command palette ":" opens, nil while closed
	outputs    *outputPicker // the list of outputs "O" opens, nil while closed
	lyOffset   time.Duration // see offset.go
	kar        karaoke       // see karaoke.go
	eqSel      int

	// the a overlay: who is signed in, and the way back out
	aboutOpen   bool
	restart     bool // main starts amtui again once it has quit
	resumeOnce  bool // bring the queue back though resume is off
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
	seeking  bool
	seekFrom time.Duration
	closed   bool // shut down
	seekPos  time.Duration
	seekAt   float64

	// the system volume; sys is nil in tests, sysOK false until it has answered
	sys      *systemVolume
	sysOK    bool
	sysLevel int
	sysMuted bool

	quitOpen bool // the "Quit amtui?" dialog
	quitSel  int

	confirm *clearQuestion // "Clear Playing Next?", while it is asked
	keys    *keymap        // what the config makes of the keys
	// the queue just cleared, to know an answer from before by
	emptied   []string
	emptiedAt float64
	source    string // what the queue was made from, "" if not known

	// search overlay
	// see songmenu.go, features.go
	menu      *popupMenu
	doomed    *deletion          // asked about before it is deleted
	gone      map[string]float64 // deleted, and when: see gone.go
	favs      map[string]bool    // songs marked as favorites
	favAsked  map[string]bool
	muteFrom  int           // the level M took away
	sleepAt   time.Time     // when the sleep timer pauses
	sleepSong string        // or the song it pauses at the end of
	sleepLeft time.Duration // of it, when last looked
	unheard   bool          // no state has come from the player since a reconnect
	favWait   float64       // m.t before which favorites are not asked about again
	notify    bool
	notified  string // the song the last notification was for

	searchOpen bool
	sInput     bool
	cursor     *cursor // where the terminal's cursor goes, for input methods
	sQuery     string
	sSel       int
	sBusy      bool
	sSeq       int // the newest request for the list
	// what is offered while typing: for which text, and the one chosen, -1 none
	sSent   int  // the number of the last one sent
	sDive   bool // enter was pressed: go to the results when they come
	sRes    []engine.Track
	history []engine.Track // shown while the box is empty

	page     libraryView // an album or playlist chosen from search, on the right
	pageLeft bool        // the panel keys went back to the left of the page

	artist *artistView // the artist page chosen from search; page opens over it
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
	m.vizFailedAt = m.t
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
	if eng != nil {
		m.closing = make(chan struct{})
	}
	m.mpris.Close()
	m.mpris, m.eng = nil, nil
	m.badPolls = 0
	m.st = engine.State{}
	m.confirm, m.source = nil, "" // the queue goes with the browser
	m.menu, m.doomed = nil, nil
	m.kar.forgetPlayer()
	m.bioOpen, m.form = false, nil
	m.forgetAccount()
	m.phase, m.status = phaseBoot, status
	return m, m.reconnectCmd(eng)
}

// The old browser must be gone before the new one starts: both use the same
// profile directory, and Chrome holds a lock on it.
func (m model) reconnectCmd(eng *engine.Engine) tea.Cmd {
	connect, closing := m.connectCmd(), m.closing
	return func() tea.Msg {
		if eng != nil {
			eng.Close()
			close(closing)
		}
		return connect()
	}
}

// engineConnect is a var so tests can see what a connect is asked for.
var engineConnect = engine.Connect

func (m model) connectCmd() tea.Cmd {
	ch, autoplay := m.statusCh, configBool(m.cfg, "playback.autoplay", false)
	// videos need a window, hidden until one plays
	engine.Video = videosWanted(m.cfg)
	headless := configBool(m.cfg, "browser.headless", true) && !engine.Video
	engine.RequireChrome = configBool(m.cfg, "browser.require_chrome", true)
	language, country := configLanguage(m.cfg), configCountry(m.cfg)
	var ask engine.Asker
	if asks := m.askCh; asks != nil && configBool(m.cfg, "browser.terminal_sign_in", true) {
		ask = func(p engine.SignInPrompt) ([]byte, bool) {
			reply := make(chan []byte, 1)
			asks <- signMsg{p, reply}
			v := <-reply
			return v, v != nil
		}
	}
	return func() tea.Msg {
		eng, err := engineConnect(autoplay, headless, language, country, func(s string) { ch <- s }, ask)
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
	videos := m.videos
	width, height := 0.0, 0.0
	if videos {
		width, height = m.videoRoom()
	}
	return func() tea.Msg {
		if videos {
			eng.SetVideoRoom(width, height)
		}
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
	// a song still being heard has been left by the player: a seek would move
	// the one after it
	if m.st.Live || m.st.Trailing {
		return m, nil
	}
	m.seekFrom = m.st.Pos
	m.st.Pos, m.drift = pos, 0
	m.seeking, m.seekPos, m.seekAt = true, pos, m.t
	eng := m.eng
	return m, doCmd(func() error { return eng.SeekTo(pos) })
}

// arrived tells an answer from after a seek from one from before it, which for
// a short seek is just as near to where it went.
func arrived(at, from, to time.Duration) bool {
	return (to-from).Abs() >= 3*time.Second || (at-to).Abs() < (at-from).Abs()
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
		m.st.Pos, m.st.Dur, m.drift = 0, q[i].Duration, 0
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

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(), m.connectCmd(), listenStatus(m.statusCh), listenAsk(m.askCh), m.readVolume())
}

func (m model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case editedMsg:
		return m.edited(msg)
	case shuffleSongsMsg:
		if msg.err != nil {
			return m.say(msg.err.Error()), nil
		}
		return m.shuffleSongs(sortEntries(secSongs, msg.items))
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.gfx != nil {
			m.gfx.cellW, m.gfx.cellH = cellPixels() // a font change resizes too
			m.gfx.rows = nil                        // the screen is cleared: draw again
		}
	case tickMsg:
		var visualizerClose tea.Cmd
		now := time.Time(msg)
		elapsed := clockStep
		if d := now.Sub(m.clockAt); !m.clockAt.IsZero() && d > 0 && d <= time.Second {
			elapsed = d
		}
		m.t += elapsed.Seconds()
		if m.phase == phaseReady && m.st.Playing && (m.st.Pos < m.st.Dur || m.st.Live) {
			m.advancePos(now) // optimistic between polls
		}
		m.clockAt = now
		if m.loading != "" && m.t-m.loadStart > 12 && !m.audioInitializing() {
			m.loading = "" // give up quietly
		}
		if m.audioInitializing() && m.initTimerActive &&
			m.t-m.initStart > 30 && m.note != audioInitializingWarning {
			m.note, m.noteAt = audioInitializingWarning, m.t
		}
		if m.note != "" && m.t-m.noteAt > m.noteLife() &&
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
					m.vizHeard([vizWaveLen]float32{}, [2]float64{})
				} else {
					m.vizTargets = frame.Bands
					m.vizHeard(frame.Wave, frame.Levels)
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
		m.stepViz()
		if m.phase == phaseReady && m.st.Playing {
			m.listen(elapsed)
		}
		m.followClock()
		m.saver = m.saverDue()
		scrobble := m.advanceScrobble(elapsed)
		cmds := []tea.Cmd{tick(), m.checkSleep(now)}
		// a sound server that was restarted can be listened to again
		if m.vizTerminal && m.vizService == nil && !m.vizOpening && !m.noViz &&
			m.phase == phaseReady && m.t-m.vizFailedAt > retryAfter {
			m.vizOpening, m.vizFailedAt = true, m.t
			cmds = append(cmds, openVisualizerCmd(visualizer.OpenSystemSource))
		}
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
	case signMsg:
		// room for all of it at once, so that no copy is left behind
		m.form = &signForm{signMsg: msg, value: make([]rune, 0, signMax)}
		return m, listenAsk(m.askCh)
	case readyMsg:
		m.phase, m.eng, m.form = phaseReady, msg.eng, nil
		if configBool(m.cfg, "ui.video", false) && !haveDisplay() {
			m.note, m.noteAt = "no display: music videos are off", m.t
		}
		cmds := []tea.Cmd{m.fetchState()}
		if restore := m.restoreCmd(); restore != nil {
			cmds = append(cmds, restore)
		}
		m.closeRight()
		if m.lib.open { // a reconnect drops whatever was loading
			m.lib.asked, m.lib.busy = [secCount]bool{}, false
			cmds = append(cmds, m.loadLibrary())
		}
		// System audio capture outlives the browser, so a reconnect keeps the
		// visualizer it already has instead of opening a second source.
		if m.vizService == nil && !m.noViz {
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
	case outputsMsg:
		m.gotOutputs(msg)
		return m, nil
	case mprisQuitMsg, signalMsg:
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
		m.vizService, m.vizTerminal = msg.service, false
		m.vizOpening = false
		m.vizLive = true
		m.vizSource = msg.source
	case failMsg:
		m.phase, m.status, m.form = phaseFail, msg.err.Error(), nil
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
			m.unheard = false
		}
		var cmd tea.Cmd
		if msg.err == nil {
			wasInitializing := m.st.Initializing
			newSt := m.kar.shown(msg.st, m.st)
			if m.emptied != nil {
				if m.t-m.emptiedAt < emptiedFor && slices.Equal(queueIDs(newSt.Queue), m.emptied) {
					newSt = nothingLoaded(newSt)
				} else {
					m.emptied = nil
				}
			}
			if m.skipping {
				// a poll already under way still names the track being left
				if newSt.QueuePos == m.st.QueuePos || len(newSt.Queue) != len(m.st.Queue) || m.t-m.skipAt > 2 {
					m.skipping = false
				} else {
					newSt.QueuePos, newSt.Now = m.st.QueuePos, m.st.Now
					newSt.Pos, newSt.Dur = m.st.Pos, m.st.Dur
				}
			}
			// an answer is as old as the time it took to get here
			if newSt.Playing && newSt.Fine && !newSt.At.IsZero() {
				if age := time.Since(newSt.At); age > 0 && age < 2*time.Second {
					newSt.Pos += age
				}
			}
			if m.seeking {
				// until the player gets there, polls still report where it was
				d := newSt.Pos - m.seekPos
				// both places have moved on since, if the song is playing
				var since time.Duration
				if m.st.Playing {
					since = time.Duration((m.t - m.seekAt) * float64(time.Second))
				}
				if newSt.Now.ID != m.st.Now.ID || m.t-m.seekAt > 10 || (d > -1500*time.Millisecond && d < 3*time.Second && arrived(newSt.Pos, m.seekFrom+since, m.seekPos+since)) {
					m.seeking = false
				} else {
					newSt.Pos = m.st.Pos
				}
			}
			m.drift = 0
			if newSt.Now.ID == m.st.Now.ID {
				newSt.Pos = m.reconcile(newSt)
			}
			// The list scrolls with the selection, so it goes along to each new
			// track. Between changes it is the user's to move.
			if newSt.QueuePos != m.st.QueuePos || newSt.Now.ID != m.st.Now.ID {
				m.selIdx = max(0, newSt.QueuePos)
			}
			m.st = newSt
			m.saveResume()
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
			if m.st.Now.ID == "" && len(m.st.Queue) == 0 {
				m.forgetSong()
			}
			if id := m.st.Now.ID; id != "" && id != m.lyFor {
				m.lyFor, m.lyBusy, m.ly = id, !m.st.Live, lyrics.Lyrics{}
				m.lyBrowse, m.lyCursor = false, 0
				var src lyricsSource
				if m.eng != nil { // a nil *Engine must stay a nil interface
					src = m.eng
				}
				// a stream's name is not a song's: a lookup only finds another's words
				if s := m.kar.standFor(id); s != nil && len(s.ly.Lines) > 0 {
					m.ly, m.lyBusy = s.ly, false
					cmd = m.askTranslation()
				} else if !m.st.Live {
					cmd = fetchLyricsCmd(src, id, m.st.Now.Artist, m.st.Now.Title, m.st.Now.Duration)
				}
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
			var sing tea.Cmd
			m, sing = m.karaokeStep()
			cmd = tea.Batch(cmd, sing)
			if m.st.Now.ID != m.autoFor {
				var ask tea.Cmd
				m, ask = m.askGenre()
				cmd = tea.Batch(cmd, ask)
			}
			// A non-flat EQ that is not yet attached to the current <audio>
			// element covers first playback, element swaps and page
			// reloads/reconnects with one mechanism: just keep re-asking.
			if m.st.Now.ID != "" && m.st.Now.Kind != videoKind && !m.st.EQ && !eqIsFlat(m.eqApplied()) {
				eng, gains := m.eng, m.eqApplied()
				cmd = tea.Batch(cmd, sendEQ(eng.SetEQ, gains))
			}
			if m.sysOK && webVolume != 100 {
				eng := m.eng
				cmd = tea.Batch(cmd, doCmd(func() error { return setWebVolume(eng, 100) }))
			}
		}
		poll := tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return pollMsg{} })
		if msg.err == nil {
			cmd = tea.Batch(cmd, m.notifyCmd(), m.askFavorites())
		}
		return m, tea.Batch(poll, cmd)
	case genreMsg:
		return m.takeGenre(msg)
	case lyricsMsg:
		if msg.id == m.lyFor {
			m.ly, m.lyBusy = msg.ly, false
			if s := m.kar.standFor(msg.id); s != nil {
				s.ly = msg.ly
			}
			return m, m.askTranslation()
		}
	case translationMsg:
		m.gotTranslation(msg)
	case artMsg:
		if msg.id == m.artFor && msg.img != nil {
			m.art = msg.img
			m.artCache.put(msg.id, msg.img)
			m.applyAutoTheme()
		}
	case karFoundMsg:
		return m.karFound(msg)
	case karSwappedMsg:
		return m.karSwapDone(msg)
	case karCutMsg:
		return m.karCutDone(msg)
	case karFilesMsg:
		return m.karFiles(msg)
	case scrobbleMsg:
		m.note, m.noteAt = string(msg), m.t
	case wroteMsg:
		if msg.note != "" {
			m.note, m.noteAt = msg.note, m.t
		}
		m.readLibraryAgain()
		var lib tea.Cmd
		if msg.note != "" { // a favorite mark changes no list
			lib = m.changed()
		}
		cmd := tea.Batch(lib, m.panelFetch())
		return m, cmd
	case panelMsg:
		m.gotPanel(msg)
		return m, m.askFavorites()
	case panelPlayMsg:
		return m.playPanel(msg)
	case noteMsg:
		m.note, m.noteAt = string(msg), m.t
		m.loading = "" // action failed — stop the spinner
		if m.st.Initializing || m.initPending {
			m.failAudioInitialization()
		}
	case searchMsg:
		if msg.seq != m.sSeq {
			return m, nil
		}
		m.sBusy = false
		if msg.err != nil {
			m.note, m.noteAt = msg.err.Error(), m.t
		}
		// the keys stay in the box, unless enter was waiting for these
		m.sRes, m.sSel, m.sInput = msg.res, 0, !(m.sDive && len(msg.res) > 0)
		m.sDive = false
		return m, nil
	case pageMsg:
		m.page.gotTracks(libraryTracksMsg(msg))
		if msg.id == m.page.opened.ID {
			return m, tea.Batch(m.page.coverCmd(), m.askFavorites())
		}
	case artistMsg, artistPhotoMsg, artistCoverMsg, artistAlbumsMsg:
		if m.artist != nil {
			cmd := m.artist.update(msg)
			return m, tea.Batch(cmd, m.askFavorites())
		}
	case libraryListMsg:
		m.libraryList(msg)
		return m, m.askFavorites()
	case libraryTracksMsg:
		msg.items = m.tracksKept(msg)
		m.lib.gotTracks(msg)
		if msg.id == m.lib.opened.ID {
			return m, tea.Batch(m.lib.coverCmd(), m.askFavorites())
		}
	case favoritesMsg:
		m.gotFavorites(msg)
	case favoritesFailedMsg:
		m.favoritesFailed(msg)
	case searchTickMsg:
		if msg.seq != m.sSeq || m.sSent == m.sSeq || !m.sBusy {
			return m, nil
		}
		cmd := m.searchCmd()
		return m, cmd
	case songInfoMsg:
		m.gotSongInfo(msg)
	case songStatusMsg:
		m.gotSongStatus(msg)
		return m.wantedRow()
	case listStatusMsg:
		m.gotListStatus(msg)
		return m.wantedRow()
	case deletedMsg:
		return m.gotDeleted(msg)
	case playlistsMsg:
		m.gotPlaylists(msg)
	case stationMsg:
		return m.gotStation(msg)
	case favoriteFailedMsg:
		m.setStar(msg.id, !msg.on)
		m.note, m.noteAt = msg.err.Error(), m.t
	case songLinksMsg:
		return m.gotSongLinks(msg)
	case chartCoverMsg:
		switch {
		case m.lib.covers == nil:
		case msg.img != nil:
			m.lib.covers[msg.id] = msg.img
		default:
			if m.lib.coverRetry == nil {
				m.lib.coverRetry = map[string]float64{}
			}
			m.lib.coverRetry[msg.id] = m.t + retryAfter
		}
	case listArtMsg:
		m.lib.gotCover(msg)
		m.page.gotCover(msg)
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
		m.dropResume()
		m.dropStats()
		return m.reconnect("signed out — sign in to Apple Music")
	case tea.MouseMsg:
		if m.saver {
			if msg.Action == tea.MouseActionPress {
				m.saver, m.idleAt = false, m.t
			}
			return m, nil
		}
		// the button let go after a click that started the screensaver is not use
		if msg.Action != tea.MouseActionRelease {
			m.idleAt = m.t
		}
		return m.updateMouse(msg)
	case tea.KeyMsg:
		m.idleAt = m.t
		if m.saver {
			m.saver = false
			return m, nil
		}
		if m.configDialogOpen() && msg.String() != "ctrl+c" {
			return m.updateConfigDialog(msg)
		}
		// Until the player is ready no overlay gets a key: what is typed here
		// may be a password.
		if m.phase != phaseReady {
			return m.updateKeys(msg)
		}
		// Playback and quitting work over the popup lists too.
		if m.popupList() {
			switch key := m.keys.pressed(msg.String()); key {
			case " ", "n", "p":
				return m.playback(key)
			case "q":
				m.menu, m.eqPick, m.outputs, m.helpOpen, m.acctOpen = nil, nil, nil, false, false
				if m.layoutPick != nil {
					m, _ = m.cancelLayouts()
				}
				return m.updateKeys(msg)
			}
		}
		// Any key dismisses help, and that key does nothing else — reading the
		// list should never fire the command you were looking up.
		if m.helpOpen {
			m.helpOpen = false
			return m, nil
		}
		if m.confirm != nil {
			return m.updateConfirm(msg)
		}
		if m.doomed != nil {
			return m.updateDoomed(msg)
		}
		if m.menu != nil {
			return m.updateMenu(msg)
		}
		if m.eqPick != nil {
			return m.updateEQList(msg)
		}
		if m.layoutPick != nil {
			return m.updateLayouts(msg)
		}
		if m.quitOpen {
			return m.updateQuit(msg)
		}
		if m.acctOpen {
			return m.updateAccount(msg)
		}
		if m.searchOpen {
			next, cmd := m.updateSearch(msg)
			if n, ok := next.(model); ok && n.searchOpen && n.sQuery != m.sQuery {
				n, wait := n.typed()
				return n, tea.Batch(cmd, wait)
			}
			return next, cmd
		}
		return m.updateKeys(msg)
	}
	return m, nil
}

// Focus zones, toggled by Tab: the panels of the tab shown, and the transport.
const (
	focusQueue = iota // the queue, or the library's panels
	focusPlayer
	focusLyrics
	focusPanel // one of the layout's list panels, m.panelAt
)

// popupList is whether a popup that takes no typing is up.
func (m model) popupList() bool {
	if m.confirm != nil || m.doomed != nil || m.quitOpen {
		return false // a question keeps its own keys, n for no among them
	}
	return m.helpOpen || m.acctOpen || m.eqPick != nil || m.outputs != nil || m.layoutPick != nil ||
		(m.menu != nil && m.menu.kind != menuName)
}

// playback is space, n and p.
func (m model) playback(key string) (tea.Model, tea.Cmd) {
	// Every new track reports initializing while it loads. Only a new queue
	// still being set up has nothing to skip through yet.
	if m.audioInitializing() && (key == " " || m.initPending) {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	eng := m.eng
	switch key {
	case " ":
		m.st.Playing = !m.st.Playing
		return m, doCmd(eng.PlayPause)
	case "n":
		return m.skip(1, eng.Next)
	}
	if m.st.Pos > engine.RestartAfter {
		return m.seek(0)
	}
	return m.skip(-1, eng.Prev)
}

// nextFocus is where Tab goes: the queue or the library's panels, the lyrics,
// the transport, leaving out what is not on the screen.
func (m model) nextFocus() int {
	switch m.focus {
	case focusQueue:
		if m.lyricsShown() {
			return focusLyrics
		}
		return focusPlayer
	case focusLyrics:
		return focusPlayer
	}
	if !m.lib.open && !m.rightOpen() && m.w > 0 && !m.layout().hasQueue() {
		if m.lyricsShown() {
			return focusLyrics
		}
		return focusPlayer
	}
	return focusQueue
}

func (m model) updateKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.phase != phaseReady {
		if m.form != nil {
			return m.updateSignIn(msg)
		}
		if s := m.keys.pressed(msg.String()); s == "q" || s == "ctrl+c" {
			m.closeVisualizerAsync()
			return m, tea.Quit
		}
		return m, nil
	}
	if m.aboutOpen {
		if msg.String() == "ctrl+c" {
			return m.quit()
		}
		m.aboutOpen = false
		return m, nil
	}
	if m.confirm != nil {
		return m.updateConfirm(msg)
	}
	if m.bioOpen && m.artist != nil {
		switch m.keys.pressed(msg.String()) {
		case "esc", "enter":
			m.bioOpen = false
			return m, nil
		case "up", "k":
			return m.scrollBio(-1), nil
		case "down", "j":
			return m.scrollBio(1), nil
		case " ", "n", "p", "s", "q", "ctrl+c": // playback and quitting go on
		default:
			return m, nil
		}
	}
	if m.doomed != nil {
		return m.updateDoomed(msg)
	}
	if m.menu != nil {
		return m.updateMenu(msg)
	}
	if m.eqPick != nil {
		return m.updateEQList(msg)
	}
	if m.layoutPick != nil {
		return m.updateLayouts(msg)
	}
	if m.palette != nil {
		return m.updatePalette(msg)
	}
	if m.outputs != nil {
		return m.updateOutputs(msg)
	}
	if m.filterKeys() {
		if next, taken := m.updateFilter(msg); taken {
			return next, nil
		}
	}
	// from here on a key is the one its action has by default
	pressed := m.keys.pressed(msg.String())
	if m.eqOpen || (m.focus == focusPanel && m.panelAt == "equalizer") {
		pressed = m.keys.inEQ(msg.String())
	}
	if m.audioInitializing() {
		key := pressed
		// Every new track reports initializing while it loads. Only a new queue
		// still being set up has nothing to skip through yet.
		if (key == "n" || key == "p") && !m.initPending {
			key = ""
		}
		// Browsing lists needs no audio.
		if key == "enter" && m.focus == focusQueue && !m.playsOnEnter() {
			key = ""
		}
		switch key {
		case " ", "n", "p", "enter":
			m.note, m.noteAt = audioInitializingText, m.t
			return m, nil
		}
	}
	if m.focus == focusPanel && !m.eqOpen {
		if next, cmd, taken := m.panelKey(pressed); taken {
			return next, cmd
		}
	}
	eng := m.eng
	if m.eqOpen {
		switch pressed {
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
			return m.setBand(m.eqSel, m.eqGains[m.eqSel]-1)
		case "up", "k":
			return m.setBand(m.eqSel, m.eqGains[m.eqSel]+1)
		case "P":
			return m.openEQList(), nil
		case "b":
			m.eqOff = !m.eqOff
			return m.commitEQ()
		case "0":
			return m.useEQ([10]int{})
		}
		switch pressed {
		case " ", "n", "p", "s", "q", "ctrl+c", "?": // playback, help and quitting
		default:
			return m, nil
		}
	}
	switch pressed {
	case "q":
		if m.tooSmall() || m.quitAtOnce {
			return m.quit() // unwanted, or there is no room to ask
		}
		m.quitOpen, m.quitSel = true, quitYes
	case "ctrl+c":
		return m.quit()
	case "tab":
		return m.tab(), nil
	case "V":
		if m.videos && m.eng != nil {
			eng := m.eng
			return m, doCmd(eng.ToggleVideoSize)
		}
	case "L":
		if !m.lib.open {
			return m.openLayouts(), nil
		}
	case " ", "n", "p":
		return m.playback(pressed)
	case "s":
		m.st.Shuffle = !m.st.Shuffle
		return m, doCmd(eng.ToggleShuffle)
	case "r":
		return m, doCmd(eng.CycleRepeat)
	case "?":
		m.helpOpen = true
	case "u":
		m.acctOpen, m.acctLoading = true, true
		return m, accountCmd(eng)
	case "v":
		if m.noViz {
			m.note, m.noteAt = "visualizer off", m.t
			return m, nil
		}
		m.vizMode = m.nextVizMode()
		saveVizMode(m.vizMode)
		m.note, m.noteAt = "visualizer · "+vizModeName(m.vizMode), m.t
	case "Q":
		m.eqOpen = true
	case "A", "a":
		if m.focus == focusQueue {
			return m.addChosen(pressed == "a")
		}
	case "x":
		return m.removeChosen()
	case "m":
		return m.openSongMenu()
	case "M":
		return m.toggleMute()
	case "t":
		m.openSleepMenu()
	case "shift+up":
		return m.moveQueued(-1)
	case "shift+down":
		return m.moveQueued(1)
	case "T":
		m.lyTransOff = !m.lyTransOff
	case "K":
		return m.toggleKaraoke()
	case ":":
		if !m.tooSmall() {
			m.palette = &palette{}
		}
	case "O":
		if !m.tooSmall() {
			return m.askOutputs()
		}
	case "[":
		m = m.setOffset(m.lyOffset - offsetStep)
	case "]":
		m = m.setOffset(m.lyOffset + offsetStep)
	case "R": // reload the web player when it wedges
		m.note, m.noteAt = "reloading engine…", m.t
		m.lyFor = ""
		m.resetAudioInitialization()
		return m, doCmd(eng.Reload)
	case "/":
		return m.openSearch()
	case "f":
		switch {
		case m.pageHasKeys() && m.page.open:
			m.page.openFind()
		case m.lib.open && m.focus == focusQueue && !m.rightOpen():
			m.lib.openFind()
		}
	case "g":
		m.closeRight()
		if m.lib.open {
			m.lib.open = false
			return m, nil
		}
		return m.showLibrary()
	case "esc":
		if m.rightOpen() {
			m.closeTop()
		} else if m.lib.open {
			m.lib.back()
		}
	case "j", "down":
		switch {
		case m.focus == focusLyrics:
			return m.browseLyrics(1), nil
		case m.focus == focusPlayer:
			return m.changeVolume(-m.volumeStep())
		case m.pageHasKeys():
			m.moveRight(1)
		case m.lib.open:
			m.lib.move(1)
		default:
			m.selIdx = min(m.selIdx+1, max(0, len(m.st.Queue)-1))
		}
	case "k", "up":
		switch {
		case m.focus == focusLyrics:
			return m.browseLyrics(-1), nil
		case m.focus == focusPlayer:
			return m.changeVolume(m.volumeStep())
		case m.pageHasKeys():
			m.moveRight(-1)
		case m.lib.open:
			m.lib.move(-1)
		default:
			m.selIdx = max(m.selIdx-1, 0)
		}
	case "enter":
		if m.focus == focusLyrics {
			return m.seekLyric(m.lyLine())
		}
		if m.focus == focusQueue && m.pageHasKeys() {
			return m.rightEnter()
		}
		if m.focus == focusQueue && m.lib.open {
			return m.libraryEnter()
		}
		if m.focus == focusQueue && len(m.st.Queue) > 0 && !m.queueHidden() {
			i := m.selIdx
			m.loading = m.st.Queue[i].Title
			m.loadSnap, m.loadStart, m.loadHideQueue = snap(m.st), m.t, false
			return m, doCmd(func() error { return eng.JumpTo(i) })
		}
	case "left", "h":
		if m.focus == focusPlayer {
			return m.seek(max(m.st.Pos-m.seekStep(), 0))
		}
		m.sideways(false)
	case "right", "l":
		if m.focus == focusPlayer {
			return m.seek(min(m.st.Pos+m.seekStep(), m.st.Dur))
		}
		m.sideways(true)
	}
	return m, nil
}

// sideways is ← or → on the panels: between Play and Shuffle where the cursor is
// on them, else between the Library's menu and the list beside it.
func (m *model) sideways(right bool) {
	l := &m.lib
	switch {
	case m.pageHasKeys():
		l = &m.page
	case !m.lib.open:
		return
	}
	if l.level == levelMenu {
		if right {
			l.level = levelList
		}
		return
	}
	if l.hasButtons() && l.cursorAt() < 0 && len(l.entries()) > 0 && (right || l.shuf) {
		l.shuf = right
		return
	}
	for !right && l == &m.lib && l.level > levelMenu && !m.rightOpen() {
		l.back()
	}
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

// queueHidden is whether the spinner stands where the queue's rows were.
func (m model) queueHidden() bool { return m.loading != "" && m.loadHideQueue }

func (m model) queuePanel(w, h int) string {
	var b strings.Builder
	rows := h - 1
	if m.queueHidden() {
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
	lines := m.queueWindow(rows)
	for r := 0; r < rows; r++ {
		if r >= len(lines) {
			b.WriteString(pad("", w) + "\n")
			continue
		}
		i := lines[r].i
		if i < 0 {
			rule := " " + lines[r].head + " "
			rule = ansi.Truncate(rule, w, "…")
			b.WriteString(pad(colored(accentHi, false, rule)+
				colored(borderDim, false, strings.Repeat("─", max(0, w-width(rule)-1))), w) + "\n")
			continue
		}
		tr := q[i]
		prefix, ts, as := "  ", fgDim, fgFaint
		if i == m.st.QueuePos {
			prefix, ts, as = "▶ ", fgBright, fgDim
		}
		dur := colored(fgFaint, false, fmtTime(tr.Duration))
		selected := m.focus == focusQueue && !m.pageHasKeys() && i == m.selIdx
		slot := "playing"
		if selected {
			slot = "queue"
		}
		title, mark, artist, end := m.rowName(slot, fmt.Sprint(i, tr.ID), selected || i == m.st.QueuePos,
			tr.Title, " — "+tr.Artist, m.marks(tr.ID, tr.Explicit), w-width(prefix)-width(dur)-2)
		left := colored(accentHi, false, prefix) +
			colored(ts, false, title) + mark + colored(as, false, artist) + end
		gap := w - width(left) - width(dur) - 1
		line := left + strings.Repeat(" ", max(1, gap)) + dur
		if selected {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
		}
		b.WriteString(pad(line, w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// queueLine is one row of the queue panel: a track, or a rule.
type queueLine struct {
	i    int // index in the queue, -1 for a rule
	head string
}

// queueLines is the queue with a rule over the playing track, over what was
// chosen to play next, and over the rest.
func (m model) queueLines() []queueLine {
	q, pos := m.st.Queue, m.st.QueuePos
	rest := "UP NEXT"
	if m.source != "" {
		rest = "FROM " + m.source
	}
	var out []queueLine
	for i, t := range q {
		switch {
		case i == pos:
			out = append(out, queueLine{-1, "NOW PLAYING"})
		case i > pos && (i == pos+1 || t.Next != q[i-1].Next || t.Last != q[i-1].Last):
			head := rest
			switch {
			case t.Next:
				head = "PLAYING NEXT"
			case t.Last:
				head = "ADDED LAST"
			}
			out = append(out, queueLine{-1, head})
		}
		out = append(out, queueLine{i: i})
	}
	return out
}

// queueWindow is the rows on screen: the list scrolls with the selection.
func (m model) queueWindow(rows int) []queueLine {
	lines := m.queueLines()
	at := max(0, slices.IndexFunc(lines, func(l queueLine) bool { return l.i == m.selIdx }))
	start := max(0, min(at-rows/2, len(lines)-rows))
	return lines[start:min(len(lines), start+rows)]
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
	if !configBool(m.cfg, "visualizer.pulse", true) || m.noViz || !m.st.Playing {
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
	mode := m.vizMode
	if mode < 0 || mode >= len(vizKinds) {
		mode = vizBars
	}
	return vizKinds[mode].draw(m, w, h)
}

func (m model) torusPanel(w, h int) string {
	return orbPanel(w, h-1, m.orbSpin, m.orbWobble, m.vizBands)
}

func (m model) globePanel(w, h int) string {
	return spherePanel(w, h-1, m.orbSpin, m.orbWobble, m.orbKick, m.vizBands)
}

func (m model) barsPanel(w, h int) string {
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
	return m.lyricsText(w, h-1)
}

func (m model) lyricsTitle() string {
	if label := m.offsetLabel(); label != "" {
		return "LYRICS · " + label
	}
	return "LYRICS"
}

// sungLine is one row, text[from:to], of the line being sung, coloured as far
// as the words begun.
func (m model) sungLine(i, from, to int) string {
	text := m.ly.Lines[i].Text
	till := max(from, min(m.ly.Sung(i, m.lyPos()), to))
	switch till {
	case from:
		return colored(fgBright, true, " "+text[from:to])
	case to:
		return colored(accentHi, true, " "+text[from:to])
	}
	return colored(accentHi, true, " "+text[from:till]) + colored(fgBright, true, text[till:to])
}

// lyricsText is the lines of the lyrics panel.
func (m model) lyricsText(w, rows int) string {
	faint := lipgloss.NewStyle().Foreground(fgFaint)
	switch {
	case m.lyBusy:
		return middleRow(faint.Render(" "+m.spinner()+" looking up lyrics…"), w, rows)
	case len(m.ly.Lines) == 0 && m.st.Now.ID == "":
		return middleRow("", w, rows)
	case len(m.ly.Lines) == 0:
		return middleRow(faint.Render(" no lyrics for this track"), w, rows)
	}
	cur, browsing := m.lyCurrent(), m.lyBrowsing()
	flat := m.lyRows(w)
	start := m.lyStart(flat, m.lyShownAt(), rows)
	var b strings.Builder
	for r := 0; r < rows; r++ {
		n := start + r
		if n >= len(flat) {
			b.WriteString(pad("", w) + "\n")
			continue
		}
		i := flat[n]
		first, _ := slices.BinarySearch(flat, i)
		full := m.ly.Lines[i].Text
		parts := lyWrap(full, w)
		if k := n - first - len(parts); k >= 0 { // the translation follows the line
			fg := fgFaint
			if i == cur {
				fg = fgBright
			}
			t := m.translationOf(i)
			part := lyWrap(t, w-1)[k]
			b.WriteString(pad(colored(fg, false, "  "+t[part[0]:part[1]]), w) + "\n")
			continue
		}
		from, to := parts[n-first][0], parts[n-first][1]
		text := full[from:to]
		fg, bold := fgFaint, false // past lines
		if i > cur {
			fg = fgDim // upcoming, slightly brighter
		}
		if m.lyTimed() && i == cur {
			fg, bold = accentHi, true
			if text == "" {
				text = "♪"
			}
		}
		line := pad(colored(fg, bold, " "+text), w)
		if i == cur && m.lyTimed() && m.ly.HasWords(i) {
			line = pad(m.sungLine(i, from, to), w)
		}
		if browsing && i == m.lyCursor {
			mark := " "
			if n == first {
				mark = "▸"
			}
			line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, true, mark)+colored(fgBright, bold, text), w))
		}
		b.WriteString(line + "\n")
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
	name := "QUEUE"
	if m.st.Live {
		if m.source != "" {
			name += " · " + m.source
		}
		return name
	}
	tail := fmt.Sprintf(" · %d/%d · %s left", m.st.QueuePos+1, len(q), fmtLongTime(left))
	if m.source != "" {
		// A long name gives way so the figures stay.
		if room := m.layout().qw - width(" QUEUE · "+tail); room > 1 {
			name += " · " + ansi.Truncate(m.source, room, "…")
		}
	}
	return name + tail
}

// barHints are the key hints for whatever has the keys.
func (m model) barHints() string {
	hints := m.hints()
	if m.lib.open && m.focus == focusQueue {
		hints = libraryHints
	}
	if m.pageHasKeys() && m.focus == focusQueue {
		hints = m.rightHints()
	}
	if m.shortHints {
		hints = shortHints
	}
	if m.eqOpen { // the popup's own keys
		hints = eqHints
	}
	if m.noHints {
		hints = ""
	}
	return hints
}

func (m model) transportPanel(w int) string {
	if m.barRows() > 2 {
		return m.largeTransport(w)
	}
	dim := func(s string) string { return colored(fgDim, false, s) }
	faint := func(s string) string { return colored(fgFaint, false, s) }
	pink := func(s string) string { return colored(accentHi, false, s) }

	title, artist := m.st.Now.Title, m.st.Now.Artist
	if title == "" {
		title, artist = "nothing playing", "press "+m.keys.show("/")+" to find music"
	}
	hints := m.barHints()
	// a note takes its room from the title, up to half the line
	noted := 0
	if m.note != "" {
		noted = min(width(m.note)+1, w/2)
	}
	tail := " — " + artist
	if album := m.st.Now.Album; album != "" {
		tail += " · " + album
	}
	name, mark, by, end := m.rowName("transport", m.st.Now.ID, true,
		title, tail, m.marks(m.st.Now.ID, m.st.Now.Explicit), w-width(" ▀▀ ")-1-noted)
	l1 := pink(" ▀▀ ") + colored(fgBright, true, name) + mark + faint(by) + end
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
	hints = fitHints(m.keys.hint(hints), w-width(l1)-1)
	if m.note != "" {
		room := max(0, w-width(l1)-2)
		hints = m.scrolled("note", "", m.note, room) + " "
	}
	r1 := faint(hints)
	line1 := l1 + strings.Repeat(" ", max(1, w-width(l1)-width(r1))) + r1

	volSt := faint
	if m.focus == focusPlayer {
		volSt = pink
	}
	before, bars, after := m.volumeStatus()
	r2 := faint(before) + volSt(bars) + dim(after)
	times := fmtTime(m.st.Pos) + " "
	timee := " " + m.endTime()
	_, barW := m.progressGeometry(w)
	frac := 0.0
	if m.st.Dur > 0 {
		frac = min(float64(m.st.Pos)/float64(m.st.Dur), 1)
	}
	bar := m.progressBar(barW, frac*float64(barW))
	l2 := colored(accent, false, " ▄▄ ") +
		pink(m.barControls()) + dim(times) + bar + dim(timee)
	line2 := l2 + strings.Repeat(" ", max(1, w-width(l2)-width(r2))) + r2
	return pad(line1, w) + "\n" + pad(line2, w)
}

// progressBar draws one even bar, the played part of it in the accent color.
// played is in cells; the cell it ends in takes on the color by eighths.
func (m model) progressBar(barW int, played float64) string {
	const block = "▅"
	done := pulse(accentHi, m.pulseAmount())
	filled := min(max(int(played), 0), barW)
	bar := colored(done, false, strings.Repeat(block, filled))
	rest := barW - filled
	if eighths := int((played - float64(filled)) * 8); eighths > 0 && rest > 0 && !m.wholeCells {
		bar += colored(blend(borderDim, done, float64(eighths)/8), false, block)
		rest--
	}
	return bar + colored(borderDim, false, strings.Repeat(block, max(0, rest)))
}

// blend is the color t of the way from a to b; colors that are not hex turn
// halfway.
func blend(a, b lipgloss.Color, t float64) lipgloss.Color {
	from, err1 := colorful.Hex(string(a))
	to, err2 := colorful.Hex(string(b))
	if err1 != nil || err2 != nil {
		if t < 0.5 {
			return a
		}
		return b
	}
	return lipgloss.Color(from.BlendRgb(to, t).Hex())
}

func (m model) bootView() string {
	// The subtitle, the status and the gaps around them need the other rows.
	logo := lipgloss.NewStyle().Foreground(accentHi).Bold(true).Render(strings.Join(banner(m.w-4, m.h-8), "\n"))
	sub := lipgloss.NewStyle().Foreground(fgFaint).Render("apple music in your terminal")
	var line string
	if m.phase == phaseFail {
		full := lipgloss.NewStyle().Foreground(accent).Render("✕ "+m.status) +
			lipgloss.NewStyle().Foreground(fgFaint).Render("  ·  "+m.keys.show("q")+" quit")
		// Wrap instead of letting the fixed-grid renderer clip long errors —
		// open()'s hint must stay readable on an 80-col terminal.
		line = lipgloss.NewStyle().Width(max(1, min(m.w-4, 76))).Render(full)
	} else if m.form != nil {
		line = m.signInLines()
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
	if on, x, y := m.filterCursor(); on {
		m.cursor.set(on, x, y)
	} else {
		m.cursor.set(m.searchCursor())
	}
	if on, x, y := m.menuCursor(); on {
		m.cursor.set(on, x, y)
	}
	if on, x, y := m.signCursor(); on {
		m.cursor.set(on, x, y)
	}
	m.marq.next()
	if m.saver {
		m.cursor.set(false, 0, 0)
		v := m.saverView()
		if m.gfx != nil {
			v = m.gfx.paint(v)
		}
		return v
	}
	v := m.view()
	if m.phase != phaseReady { // no overlay covers the boot screen
		if m.configDialogOpen() {
			x, y := m.configDialogOrigin()
			v = overlayBlock(v, m.configDialog(), x, y)
		}
		return v
	}
	if m.bioOpen && m.artist != nil && !m.tooSmall() {
		box := m.bioBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.eqOpen && !m.helpOpen && !m.tooSmall() {
		box := m.eqBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.eqPick != nil && !m.tooSmall() {
		x, y := m.eqListOrigin()
		v = overlayBlock(v, m.eqList(), x, y)
	}
	if m.layoutPick != nil && !m.tooSmall() {
		box := m.layoutList()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.palette != nil && !m.tooSmall() {
		box := m.paletteBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.outputs != nil && !m.tooSmall() {
		box := m.outputsBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.doomed != nil && !m.tooSmall() {
		box := m.doomedDialog()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.menu != nil && !m.tooSmall() {
		box := m.menuBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.confirm != nil && !m.tooSmall() {
		box := m.confirmDialog()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
	if m.aboutOpen && !m.tooSmall() {
		box := m.aboutBox()
		x, y := dialogOrigin(m.w, m.h, box)
		v = overlayBlock(v, box, x, y)
	}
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

	var top string
	if m.lib.open {
		top = beside(panel("LIBRARY", m.menuPanel(lay.qw, lay.qh), lay.qw, lay.qh,
			m.focus == focusQueue && m.lib.level == levelMenu && !m.pageHasKeys(), m.pulsedAccent()), m.listSide(lay))
	} else if lay.tiled {
		top = m.tiledTop(lay)
	} else {
		var queue string
		if lay.leftW > 0 {
			queue = panel(m.queueTitle(), m.queuePanel(lay.qw, lay.qh), lay.qw, lay.qh,
				m.focus == focusQueue && !m.pageHasKeys(), m.pulsedAccent())
		}
		switch {
		case lay.leftW == 0:
			top = m.playerSide(lay)
		case lay.rightW == 0:
			top = queue
		default:
			top = beside(queue, m.playerSide(lay))
		}
	}

	tw := m.w - 2
	border := borderDim
	if m.focus == focusPlayer {
		border = m.pulsedAccent()
	}
	transport := stampVersion(box(m.transportPanel(tw), tw, 0, border), tw, border)

	frame := stack(m.tabBar(), top, transport)
	if m.searchOpen {
		if drop := m.searchDropdown(); drop != "" {
			frame = overlayBlock(frame, drop, m.tabsWidth(), tabBarH)
		}
	}
	return frame
}

// playerSide is the right of the Player tab: the visualizer over the lyrics.
func (m model) playerSide(lay layout) string {
	if m.rightOpen() {
		return m.pageSide(lay)
	}
	var viz, lyr string
	if lay.vh > 0 {
		viz = m.vizBox(lay.vw, lay.vh-2)
	}
	if lay.lh > 0 {
		lyr = m.lyrBox(lay.vw, lay.lh)
	}
	switch {
	case viz == "":
		return lyr
	case lyr == "":
		return viz
	}
	return stack(viz, lyr)
}

// vizBox is the visualizer's panel, w by h inside its border.
func (m model) vizBox(w, h int) string {
	body := ""
	if m.st.Now.ID == "" {
		// Nothing loaded: the logo stands where the visualizer will be.
		rows := h - 1
		logo := lipgloss.NewStyle().Foreground(accentHi).Bold(true).Render(strings.Join(banner(w-2, rows), "\n"))
		body = lipgloss.Place(w, rows, lipgloss.Center, lipgloss.Center, logo)
	} else {
		body = m.vizPanel(w, h)
	}
	return panel(m.visualizerTitle(), body, w, h, false, m.pulsedAccent())
}

// lyrBox is the lyrics' panel, or the station's while the radio plays.
func (m model) lyrBox(w, h int) string {
	if m.st.Live {
		return panel("RADIO", m.livePanel(w, h), w, h, false, m.pulsedAccent())
	}
	return panel(m.lyricsTitle(), m.lyricsPanel(w, h), w, h, m.focus == focusLyrics, m.pulsedAccent())
}

// listSide is the right of the Library tab.
func (m model) listSide(lay layout) string {
	if m.rightOpen() {
		return m.playerSide(lay)
	}
	return panel(m.listTitle(m.lib), m.listPanel(m.lib, m.focus == focusQueue && m.lib.level != levelMenu, lay.vw, lay.qh), lay.vw, lay.qh,
		m.focus == focusQueue && m.lib.level != levelMenu, m.pulsedAccent())
}

// version is stamped at build time with -ldflags "-X main.version=...".
// Release builds carry the tag; a plain `go build` stays "dev".
var version = "dev"

const usage = `usage: amtui                  start the player
       amtui version          show the version
       amtui lastfm-auth      connect Last.fm
`

// argument is what a command line argument says instead of starting the player,
// and the status to leave with.
func argument(arg string) (text string, code int, done bool) {
	switch arg {
	case "--version", "-v", "version":
		return fmt.Sprintf("amtui %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH), 0, true
	case "--help", "-h", "help":
		return usage, 0, true
	}
	return fmt.Sprintf("amtui: unknown argument %q\n", arg) + usage, 2, true
}

func main() {
	noCoreDumps()
	if len(os.Args) > 1 {
		if os.Args[1] == "lastfm-auth" {
			os.Exit(runLastfmAuth())
		}
		if text, code, done := argument(os.Args[1]); done {
			if code == 0 {
				fmt.Print(text)
			} else {
				fmt.Fprint(os.Stderr, text)
			}
			os.Exit(code)
		}
	}
	m := model{
		statusCh:  make(chan string, 8),
		askCh:     make(chan signMsg),
		status:    "starting…",
		mprisQuit: make(chan struct{}, 1),
		cursor:    &cursor{},
		marq:      &marquee{},
		viz:       &vizState{},
	}
	sys := sysvolume.New()
	sys.Mine = visualizer.Own
	m.sys = newSystemVolume(sys)
	writeDefaultConfig()
	m.cfg = loadConfig()
	m.mistakes = loadConfigMistakes()
	m = m.applySettings()
	if os.Getenv(restartEnv) != "" {
		_ = os.Unsetenv(restartEnv)
		m.resumeOnce = true
	}
	m.lyOffset = loadOffset()
	m.vizMode = startVizMode(m.cfg)
	m = m.startLayout()
	m.panelData()
	eq := loadEQ()
	m.eqGains, m.eqCustom, m.eqOff, m.eqAuto = eq.gains, eq.custom, eq.off, eq.auto
	m.scrobbler = newScrobbler(m.cfg)
	m.artCache = newArtCache(8)
	if !mosaicCovers(m.cfg) && terminalHasSixel() {
		m.gfx = &graphics{}
	}
	t := themeAt(m.cfg, timeNow())
	m.themeFor = themeNameAt(m.cfg, timeNow())
	m.themeName = t.name
	applyTheme(t)
	opts := m.programOptions()
	opts = append(opts, tea.WithOutput(syncOutput{f: os.Stdout, cursor: m.cursor}))
	opts = append(opts, tea.WithoutSignalHandler())
	p := tea.NewProgram(m, opts...)
	// a closed terminal or a kill ends amtui as q does
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go endOnSignal(signals, func() { signal.Stop(signals) }, func() { p.Send(signalMsg{}) })
	final, err := p.Run()
	if last, ok := final.(model); ok {
		last.shutdown() // also when the program failed with its terminal gone
	}
	if err != nil {
		log.Fatal(err)
	}
	if last, ok := final.(model); ok && last.restart {
		// the binary there now, which may be a newer one
		self, err := os.Executable()
		if err == nil {
			err = syscall.Exec(self, os.Args, append(os.Environ(), restartEnv+"=1"))
		}
		log.Fatal("restart: ", err)
	}
}

// forgetAccount drops what was open and what was read from the account: whoever
// signs in next may be someone else.
func (m *model) forgetAccount() {
	m.restored = false // the new player gets the queue back
	m.helpOpen, m.quitOpen, m.eqOpen, m.eqPick = false, false, false, nil
	m.palette, m.outputs, m.layoutPick = nil, nil, nil
	m.acctOpen, m.acctLoading, m.acctBusy, m.acct = false, false, false, engine.Account{}
	m.searchOpen, m.sInput, m.sQuery, m.sRes, m.sSel, m.sBusy = false, false, "", nil, 0, false
	m.sSeq++ // a reply still on the way is for the search that was
	m.favs, m.favAsked, m.favWait = nil, nil, 0
	m.lib = libraryView{open: m.lib.open, order: m.lib.order, sec: m.lib.sec, videos: m.lib.videos}
	m.closeRight()
	// what the panels read is the account's
	m.saveStats()
	m.pn = nil
	m.panelData()
	if m.focus == focusPanel {
		m.focus = focusQueue
	}
	// the song the sleep timer waited for went with the player
	if m.sleepSong != "" {
		m.sleepSong = nextSong
	}
	m.unheard = true
}
