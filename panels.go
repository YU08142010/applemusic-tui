package main

// The panels a [ui.layout] can name beside the queue, the lyrics and the
// visualizer. What a panel shows is read only while it is on the screen.

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"

	"slices"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

type panelKind struct {
	title string
	w, h  int  // the smallest it can be, borders included
	keys  bool // Tab reaches it
}

var panelKinds = map[string]panelKind{
	"cover":     {"COVER", 12, 6, false},
	"info":      {"INFO", 22, 7, false},
	"artist":    {"ARTIST", 22, 7, true},
	"album":     {"ALBUM", 22, 6, true},
	"equalizer": {"EQUALIZER", 33, 8, true},
	"clock":     {"CLOCK", 14, 5, false},
	"stats":     {"STATS", 22, 6, false},
	"big_title": {"TITLE", 24, 8, false},
	"big_lyric": {"LYRIC", 24, 8, false},
	"favorites": {"FAVORITES", 22, 6, true},
}

func init() {
	for name, k := range panelKinds {
		minPanel[name] = struct{ w, h int }{k.w, k.h}
	}
}

// panelSource is what the panels read from Apple Music; *engine.Engine.
type panelSource interface {
	LibrarySection(section string) ([]engine.LibraryItem, error)
	LibraryTracks(kind, id string) ([]engine.LibraryItem, error)
	SongLinks(id string) (engine.SongLinks, error)
	SongInfo(id string) (engine.SongInfo, error)
	Artist(id string) (engine.ArtistPage, error)
	Favorites(ids []string) ([]string, error)
	Credits(id string) ([]engine.CreditGroup, error)
	AudioAnalysis(id string) (engine.Analysis, error)
	Editorial(id string) (engine.Note, error)
}

// panelSlot is what one panel has been told.
type panelSlot struct {
	key          string // what was asked about
	busy, loaded bool
	err          string
	items        []libEntry
	sel          int
	moved        bool // the cursor was moved by hand
	failedAt     float64
	wheeled      string // the song playing when the wheel last moved it
	stale        bool   // to be read again
	readAt       float64

	info    engine.SongInfo
	artist  engine.ArtistPage
	album   string
	credits []engine.CreditGroup
	note    engine.Note

	analysis engine.Analysis
}

// panelStore is everything read for the panels, dropped whole on sign-out.
type panelStore struct {
	slots map[string]*panelSlot
	big   map[string]bigText
	stats dayStats
}

func (s *panelStore) slot(name string) *panelSlot {
	if s.slots == nil {
		s.slots = map[string]*panelSlot{}
	}
	if s.slots[name] == nil {
		s.slots[name] = &panelSlot{}
	}
	return s.slots[name]
}

func (m *model) panelData() *panelStore {
	if m.pn == nil {
		m.pn = &panelStore{stats: loadStats()}
	}
	return m.pn
}

type (
	panelMsg struct {
		name, key string
		slot      *panelSlot
		items     []engine.LibraryItem
		info      engine.SongInfo
		artist    engine.ArtistPage
		album     string
		credits   []engine.CreditGroup
		note      engine.Note
		analysis  engine.Analysis
		err       error
	}
	panelPlayMsg struct {
		store *panelStore
		title string
		items []engine.LibraryItem
		err   error
	}
)

func (m model) source_() panelSource {
	if m.src != nil {
		return m.src
	}
	if m.eng != nil {
		return m.eng
	}
	return nil
}

// shownPanels are the extra panels on the screen.
func (m model) shownPanels() map[string]rect {
	if m.tile == nil || m.phase != phaseReady || m.lib.open || m.w == 0 || m.tooSmall() {
		return nil
	}
	return m.layout().extra
}

// panelWants is what a panel would ask about now, "" for nothing.
func (m model) panelWants(name string) string {
	switch name {
	case "info", "artist", "album", "credits", "editorial", "discography", "key_tempo":
		if m.st.Live || m.st.Now.Kind == videoKind {
			return ""
		}
		return m.st.Now.ID
	case "favorites", "recently_added", "shuffle_pick":
		return "once"
	case "most_played", "rediscover":
		return "the record"
	}
	return ""
}

// readLibraryAgain forgets what the panels read of the library, after a change
// to it or on coming back to them.
func (m *model) readLibraryAgain() {
	if m.pn == nil {
		return
	}
	for _, name := range []string{"favorites", "recently_added", "shuffle_pick"} {
		if s := m.pn.slots[name]; s != nil {
			s.stale = true
		}
	}
}

// libraryOld is how long what the panels read of the library is good for when
// they come back on screen: reading a large one takes long.
const libraryOld = 5 * 60 // seconds

// readOldLibraryAgain reads again what was read long ago.
func (m *model) readOldLibraryAgain() {
	if m.pn == nil {
		return
	}
	for _, s := range m.pn.slots {
		if s.key == "once" && m.t-s.readAt > libraryOld {
			s.stale = true
		}
	}
}

// panelFetch asks for what the panels on the screen do not have yet.
func (m *model) panelFetch() tea.Cmd {
	shown := m.shownPanels()
	if len(shown) == 0 {
		return nil
	}
	store := m.panelData()
	var cmds []tea.Cmd
	for _, name := range []string{"most_played", "rediscover"} {
		if _, ok := shown[name]; ok {
			m.fillRecord(name, store.slot(name))
		}
	}
	src := m.source_()
	if src == nil {
		return tea.Batch(cmds...)
	}
	for _, name := range slices.Sorted(maps.Keys(shown)) {
		key := m.panelWants(name)
		if key == "" || ofRecord(name) {
			continue
		}
		slot := store.slot(name)
		switch {
		case slot.key != key:
			*slot = panelSlot{}
		case slot.busy:
			continue
		case slot.stale: // what it has stays up until the answer
		case slot.err == "" || m.t-slot.failedAt < retryAfter:
			continue
		}
		slot.key, slot.busy, slot.stale = key, true, false
		cmds = append(cmds, fetchPanel(src, name, key, slot, m.st.Now.ID))
	}
	return tea.Batch(cmds...)
}

func ofKind(items []engine.LibraryItem, kind string) []engine.LibraryItem {
	return slices.DeleteFunc(items, func(it engine.LibraryItem) bool { return it.Kind != kind })
}

func fetchPanel(src panelSource, name, key string, slot *panelSlot, song string) tea.Cmd {
	return func() tea.Msg {
		msg := panelMsg{name: name, key: key, slot: slot}
		switch name {
		case "info":
			msg.info, msg.err = src.SongInfo(song)
		case "artist", "album":
			var links engine.SongLinks
			if links, msg.err = src.SongLinks(song); msg.err != nil {
				break
			}
			switch {
			case name == "artist" && links.ArtistID != "":
				msg.artist, msg.err = src.Artist(links.ArtistID)
			case name == "album" && links.Album.ID != "":
				msg.album = links.Album.Title
				msg.items, msg.err = src.LibraryTracks("album", links.Album.ID)
			default:
				msg.err = errors.New("no " + name + " listed for this song")
			}
		case "credits":
			msg.credits, msg.err = src.Credits(song)
		case "editorial":
			msg.note, msg.err = src.Editorial(song)
		case "key_tempo":
			msg.analysis, msg.err = src.AudioAnalysis(song)
		case "discography":
			var links engine.SongLinks
			if links, msg.err = src.SongLinks(song); msg.err != nil {
				break
			}
			if links.ArtistID == "" {
				msg.err = errors.New("no artist listed for this song")
				break
			}
			var page engine.ArtistPage
			page, msg.err = src.Artist(links.ArtistID)
			msg.items = discography(page)
		case "recently_added":
			msg.items, msg.err = src.LibrarySection("added")
		case "shuffle_pick":
			msg.items, msg.err = src.LibrarySection("songs")
			msg.items = ofKind(msg.items, "song")
		case "favorites":
			msg.items, msg.err = favoriteSongs(src)
		default:
			msg.items, msg.err = src.LibrarySection(name)
		}
		return msg
	}
}

// favoriteSongs is the library's songs marked as favorites.
func favoriteSongs(src panelSource) ([]engine.LibraryItem, error) {
	songs, err := src.LibrarySection("songs")
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(songs))
	for i, s := range songs {
		ids[i] = s.ID
	}
	favs, err := src.Favorites(ids)
	if err != nil {
		return nil, err
	}
	is := make(map[string]bool, len(favs))
	for _, id := range favs {
		is[id] = true
	}
	return slices.DeleteFunc(songs, func(s engine.LibraryItem) bool { return !is[s.ID] }), nil
}

func (m *model) gotPanel(msg panelMsg) {
	// an answer for another song, or for another account, is dropped
	if m.pn == nil || m.pn.slots[msg.name] != msg.slot || msg.slot.key != msg.key {
		return
	}
	s := msg.slot
	s.busy, s.loaded, s.err = false, true, ""
	if msg.err != nil {
		s.err, s.failedAt = msg.err.Error(), m.t
		return
	}
	s.info, s.artist, s.album = msg.info, msg.artist, msg.album
	s.credits, s.note, s.analysis = msg.credits, msg.note, msg.analysis
	s.readAt = m.t
	held := ""
	if s.sel >= 0 && s.sel < len(s.items) {
		held = s.items[s.sel].ID
	}
	switch msg.name { // read from the library
	case "favorites", "recently_added", "shuffle_pick":
		msg.items = m.withoutGone(msg.items)
	}
	s.items = make([]libEntry, len(msg.items))
	for i, it := range msg.items {
		s.items[i] = libEntry{LibraryItem: it}
	}
	s.sel = max(0, min(s.sel, len(s.items)-1))
	if i := slices.IndexFunc(s.items, func(e libEntry) bool { return e.ID == held }); held != "" && i >= 0 {
		s.sel = i
	} else if msg.name == "shuffle_pick" && len(s.items) > 0 {
		s.sel = rand.IntN(len(s.items))
	}
}

// playPanel plays what was fetched for a playlist or an album chosen in a panel.
func (m model) playPanel(msg panelPlayMsg) (tea.Model, tea.Cmd) {
	if msg.store != m.pn {
		return m, nil
	}
	var list []libEntry
	for _, it := range msg.items {
		list = append(list, libEntry{LibraryItem: it})
	}
	if msg.err != nil || len(list) == 0 {
		m.note, m.noteAt = "nothing to play in "+msg.title, m.t
		if msg.err != nil {
			m.note = msg.err.Error()
		}
		return m, nil
	}
	return m.playSongs(list, 0, msg.title, msg.title, nil)
}

// panelRow is the row the cursor of a list panel is on: where it was put, else
// for an album the song playing.
func (m model) panelRow(name string, s *panelSlot) int {
	held := s.moved && m.focus == focusPanel && m.panelAt == name
	// scrolled without the keys, it stays until the song changes
	held = held || (s.wheeled != "" && s.wheeled == m.st.Now.ID)
	if name == "album" && !held {
		if i := slices.IndexFunc(s.items, func(e libEntry) bool { return e.ID == m.st.Now.ID }); i >= 0 {
			return i
		}
	}
	return max(0, min(s.sel, len(s.items)-1))
}

// hidden is a panel about the song that is showing nothing of one, whatever
// rows it last had.
func (m model) hidden(name string) bool { return ofSong(name) && m.panelWants(name) == "" }

// panelTrack is what the cursor of the panel with the keys is on.
func (m model) panelTrack() (engine.Track, bool) {
	if m.pn == nil {
		return engine.Track{}, false
	}
	s := m.pn.slot(m.panelAt)
	if len(s.items) == 0 || m.hidden(m.panelAt) {
		return engine.Track{}, false
	}
	t := s.items[m.panelRow(m.panelAt, s)].Track
	switch t.Kind {
	case "song", "album", "playlist", videoKind:
		return t, true
	}
	return engine.Track{}, false
}

// activate is Enter or a click on row i of a list panel.
func (m model) activate(name string, i int) (tea.Model, tea.Cmd) {
	s := m.panelData().slot(name)
	if m.hidden(name) {
		return m, nil
	}
	if i < 0 || i >= len(s.items) {
		if s.err != "" {
			s.key, s.err = "", "" // ask again
		}
		return m, nil
	}
	e := s.items[i]
	switch e.Kind {
	case videoKind:
		return m.playVideo(e.Track)
	case "album", "playlist":
		src, store := m.source_(), m.pn
		if src == nil {
			return m, nil
		}
		m.note, m.noteAt = "opening…", m.t
		return m, func() tea.Msg {
			items, err := src.LibraryTracks(e.Kind, e.ID)
			return panelPlayMsg{store, e.Title, items, err}
		}
	}
	songs := songsOnly(s.items, 0)
	source := panelKinds[name].title
	if name == "album" {
		source = s.album
	}
	at := slices.IndexFunc(songs, func(o libEntry) bool { return o.ID == e.ID })
	return m.playSongs(songs, max(0, at), e.Title, source, nil)
}

// movePanel is ↑ and ↓ in the panel with the keys, or the wheel over it.
func (m model) movePanel(name string, step int) (tea.Model, tea.Cmd) {
	switch name {
	case "equalizer":
		return m.setBand(m.eqSel, m.eqGains[m.eqSel]-step)
	case "artist", "credits", "editorial":
		return m.scrollText(name, step), nil
	case "shuffle_pick":
		another(m.panelData().slot(name))
		return m, nil
	}
	s := m.panelData().slot(name)
	s.sel = max(0, min(m.panelRow(name, s)+step, len(s.items)-1))
	s.moved = true
	if m.focus != focusPanel || m.panelAt != name {
		s.wheeled = m.st.Now.ID
	}
	return m, nil
}

// panelKey is a key for the panel that has them.
func (m model) panelKey(key string) (tea.Model, tea.Cmd, bool) {
	name := m.panelAt
	done := func(next tea.Model, cmd tea.Cmd) (tea.Model, tea.Cmd, bool) { return next, cmd, true }
	switch key {
	case "up", "k":
		return done(m.movePanel(name, -1))
	case "down", "j":
		return done(m.movePanel(name, 1))
	case "left", "right", "h", "l":
		if name == "equalizer" {
			step := 1
			if key == "left" || key == "h" {
				step = 9
			}
			m.eqSel = (m.eqSel + step) % 10
		}
		return done(m, nil)
	case "enter":
		if name == "equalizer" {
			return done(m, nil)
		}
		s := m.panelData().slot(name)
		return done(m.activate(name, m.panelRow(name, s)))
	case "P", "b", "0":
		if name != "equalizer" {
			return m, nil, false
		}
		switch key {
		case "P":
			return done(m.openEQList(), nil)
		case "b":
			m.eqOff = !m.eqOff
			return done(m.commitEQ())
		}
		return done(m.useEQ([10]int{}))
	case "esc":
		m.focus = focusQueue
		return done(m, nil)
	}
	return m, nil, false
}

// focusPanels are the panels Tab reaches, as they read on the screen.
func (m model) focusPanels() []string {
	shown := m.shownPanels()
	var out []string
	for name := range shown {
		if panelKinds[name].keys {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(shown[a].y, shown[b].y), cmp.Compare(shown[a].x, shown[b].x))
	})
	return out
}

// tab moves the focus on: the queue, the lyrics, the list panels, the
// transport.
func (m model) tab() model {
	panels := m.focusPanels()
	if m.focus == focusPanel {
		if i := slices.Index(panels, m.panelAt); i >= 0 && i+1 < len(panels) {
			m.panelAt = panels[i+1]
		} else {
			m.focus = focusPlayer
		}
		return m
	}
	next := m.nextFocus()
	if next == focusPlayer && m.focus != focusPlayer && len(panels) > 0 {
		m.focus, m.panelAt = focusPanel, panels[0]
		return m
	}
	m.focus = next
	return m
}

// panelMouse is the pointer over one of these panels.
func (m model) panelMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd, bool) {
	for name, r := range m.shownPanels() {
		if !r.has(msg.X, msg.Y) {
			continue
		}
		if msg.Action != tea.MouseActionPress {
			return m, nil, true
		}
		keys := panelKinds[name].keys
		done := func(next tea.Model, cmd tea.Cmd) (tea.Model, tea.Cmd, bool) { return next, cmd, true }
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if keys {
				return done(m.movePanel(name, -1))
			}
		case tea.MouseButtonWheelDown:
			if keys {
				return done(m.movePanel(name, 1))
			}
		case tea.MouseButtonLeft, tea.MouseButtonRight:
			if !keys {
				return m, nil, true
			}
			var at int // the cursor of the list as it is drawn now
			if name != "equalizer" {
				at = m.panelRow(name, m.panelData().slot(name))
			}
			m.focus, m.panelAt = focusPanel, name
			if name == "equalizer" {
				colW, _, _ := eqShape(r.w-2, r.h-2)
				if band := (msg.X - r.x - 2) / (colW + 1); band >= 0 && band < 10 {
					m.eqSel = band
				}
				return m, nil, true
			}
			s := m.panelData().slot(name)
			if name == "shuffle_pick" { // one song, wherever it is clicked
				if msg.Button == tea.MouseButtonRight {
					return done(m.openSongMenu())
				}
				return done(m.activate(name, m.panelRow(name, s)))
			}
			rows := m.listRows(name, r.h-3)
			i := listStart(at, len(s.items), rows) + msg.Y - r.y - 2
			if msg.Y < r.y+2 || msg.Y >= r.y+2+rows || i >= len(s.items) {
				return m, nil, true
			}
			s.sel, s.moved, s.wheeled = i, true, ""
			if msg.Button == tea.MouseButtonRight {
				return done(m.openSongMenu())
			}
			return done(m.activate(name, i))
		}
		return m, nil, true
	}
	return m, nil, false
}

// listStart is the first row on screen of a list with the cursor at sel.
func listStart(sel, n, rows int) int { return max(0, min(sel-rows/2, n-rows)) }

// fitLines is exactly rows lines, none wider than w.
func fitLines(lines []string, w, rows int) string {
	out := make([]string, max(0, rows))
	for i := range out {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out[i] = pad(line, w)
	}
	return strings.Join(out, "\n")
}

// middle is lines in the middle of the panel, each in the middle of its row.
func middle(lines []string, w, rows int) string {
	out := make([]string, max(0, (rows-len(lines))/2), max(1, rows))
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", max(0, (w-width(l))/2))+l)
	}
	return fitLines(out, w, rows)
}

func says(w, rows int, text string) string {
	return middle([]string{colored(fgFaint, false, ansi.Truncate(text, max(0, w), "…"))}, w, rows)
}

// wrapped is text in lines no wider than w, at most rows of them.
func wrapped(text string, w, rows int) []string {
	w = max(1, w)
	var lines []string
	for _, para := range strings.Split(strings.TrimSpace(text), "\n") {
		if strings.TrimSpace(para) == "" {
			lines = append(lines, "")
			continue
		}
		// Wrap leaves a word wider than the room whole, with empty lines
		// before it: such a word is cut where the room ends.
		for _, l := range strings.Split(ansi.Hardwrap(ansi.Wrap(para, w, ""), w, false), "\n") {
			if strings.TrimSpace(l) != "" {
				lines = append(lines, l)
			}
		}
	}
	if len(lines) > rows && rows > 0 {
		lines = lines[:rows]
		lines[rows-1] = ansi.Truncate(lines[rows-1]+"…", w, "…")
	}
	return lines[:min(len(lines), max(0, rows))]
}

// waiting is what a panel that has nothing yet says, "" once it has.
func (m model) waiting(s *panelSlot, name string) string {
	switch {
	case m.panelWants(name) == "" && m.st.Live:
		return liveMark + " radio"
	case m.panelWants(name) == "" && m.st.Now.Kind == videoKind:
		return "music video"
	case m.panelWants(name) == "":
		return "nothing playing"
	case s.busy && !s.loaded, !s.loaded && s.err == "":
		return m.spinner() + " loading…"
	}
	return s.err
}

// panelTitle names a panel w cells wide, and what it holds where that says
// something.
func (m model) panelTitle(name string, w int) string {
	title := panelKinds[name].title
	if name == "equalizer" {
		mode := eqMode(m.eqGains, m.eqAuto)
		if m.eqOff { // first, so that it is never cut off
			mode = "OFF · " + mode
		}
		// a narrow panel gives up the long name for the mode
		if width(" "+title+" · "+mode) > w {
			title = "EQ"
		}
		return title + " · " + mode
	}
	if name == "album" && m.pn != nil && !m.st.Live {
		if album := m.pn.slot(name).album; album != "" {
			title += " · " + album
		}
	}
	return title
}

// panelBody is a panel's body: h-1 rows of w cells.
func (m model) panelBody(name string, w, h int) string {
	rows := max(0, h-1)
	store := m.panelData()
	switch name {
	case "cover":
		return m.coverBody(w, rows)
	case "info":
		return m.infoBody(store.slot(name), w, rows)
	case "most_played":
		return m.mostPlayedBody(store.slot(name), w, rows)
	case "album", "favorites", "discography", "recently_added", "rediscover":
		return m.listPanelBody(name, store.slot(name), w, rows)
	case "artist", "credits", "editorial":
		return m.textBody(name, store.slot(name), w, rows)
	case "shuffle_pick":
		return m.pickBody(store.slot(name), w, rows)
	case "key_tempo":
		return m.tuneBody(store.slot(name), w, rows)
	case "heatmap":
		return m.heatmapBody(w, rows)
	case "logo":
		return m.logoBody(w, rows)
	case "equalizer":
		return fitLines(strings.Split(eqPanel(w, h, m.eqGains, m.eqSel), "\n"), w, rows)
	case "clock":
		return m.clockBody(w, rows)
	case "stats":
		return m.statsBody(w, rows)
	case "big_title":
		if m.st.Now.Title == "" {
			return says(w, rows, "nothing playing")
		}
		return m.bigBody(name, m.st.Now.Title, m.st.Now.Artist, w, rows)
	case "big_lyric":
		return m.bigLyricBody(w, rows)
	}
	return fitLines(nil, w, rows)
}

func (m model) listPanelBody(name string, s *panelSlot, w, rows int) string {
	if len(s.items) == 0 || (m.panelWants(name) == "" && ofSong(name)) {
		if text := m.waiting(s, name); text != "" {
			return says(w, rows, text)
		}
		return says(w, rows, "nothing here")
	}
	focused := m.focus == focusPanel && m.panelAt == name
	at := m.panelRow(name, s)
	var lines []string
	for i := listStart(at, len(s.items), rows); i < len(s.items) && len(lines) < rows; i++ {
		e := s.items[i]
		lead, ink := "  ", fgDim
		switch name {
		case "album":
			lead = fmt.Sprintf("%2d ", cmp.Or(e.Number, i+1))
		case "most_played":
			lead = fmt.Sprintf("%2d× ", e.Number)
		}
		if e.ID == m.st.Now.ID && m.st.Now.ID != "" {
			lead, ink = "▶ ", fgBright
		}
		dur := ""
		if e.Duration > 0 && e.Kind == "song" && w >= 30 {
			dur = fmtTime(e.Duration) + " "
		}
		if name == "discography" && e.Year > 0 {
			dur = fmt.Sprintf("%d ", e.Year)
		}
		by := ""
		if e.Artist != "" && name != "album" {
			by = " — " + e.Artist
		}
		selected := focused && i == at
		title, mark, by, end := m.rowName("panel:"+name, fmt.Sprint(i, e.ID), selected, e.Title, by,
			m.marks(e.ID, e.Explicit), w-width(lead)-width(dur)-1)
		left := colored(fgFaint, false, lead) + colored(ink, false, title) + mark + colored(fgFaint, false, by) + end
		line := pad(left, w-width(dur)) + colored(fgFaint, false, dur)
		if selected {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
		}
		lines = append(lines, line)
	}
	return fitLines(lines, w, rows)
}

func (m model) coverBody(w, rows int) string {
	n := min(rows, w/2)
	if n < 1 {
		return fitLines(nil, w, rows)
	}
	var art []string
	if m.art != nil && m.st.Now.ID != "" && configBool(m.cfg, "artwork.enabled", true) {
		art = m.cover(m.art, n*2, n)
	}
	if art == nil {
		art = placeholderTile(n*2, n)
	}
	return middle(art, w, rows)
}

func (m model) infoBody(s *panelSlot, w, rows int) string {
	now := m.st.Now
	if now.ID == "" {
		return says(w, rows, "nothing playing")
	}
	mark := explicit(now.Explicit)
	title := m.scrolled("info.title", now.ID, now.Title, max(1, w-1-width(mark)))
	lines := []string{colored(fgBright, true, " "+title) + mark}
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, " "+colored(fgFaint, false, pad(label, 9))+
				colored(fgDim, false, m.scrolled("info."+label, now.ID, value, max(1, w-10))))
		}
	}
	add("artist", now.Artist)
	if m.st.Live {
		lines = append(lines, " "+colored(accentHi, false, liveMark))
		return fitLines(lines, w, rows)
	}
	add("album", now.Album)
	add("length", fmtTime(now.Duration))
	if s.loaded && s.err == "" {
		add("released", s.info.Released)
		add("genre", s.info.Genre)
		add("composer", s.info.Composer)
	} else {
		lines = append(lines, " "+colored(fgFaint, false, m.waiting(s, "info")))
	}
	return fitLines(lines, w, rows)
}

// digits are the clock's figures, three cells by five.
var digits = map[rune][5]string{
	'0': {"███", "█ █", "█ █", "█ █", "███"},
	'1': {" █ ", "██ ", " █ ", " █ ", "███"},
	'2': {"███", "  █", "███", "█  ", "███"},
	'3': {"███", "  █", "███", "  █", "███"},
	'4': {"█ █", "█ █", "███", "  █", "  █"},
	'5': {"███", "█  ", "███", "  █", "███"},
	'6': {"███", "█  ", "███", "█ █", "███"},
	'7': {"███", "  █", "  █", "  █", "  █"},
	'8': {"███", "█ █", "███", "█ █", "███"},
	'9': {"███", "█ █", "███", "  █", "███"},
	':': {" ", "█", " ", "█", " "},
}

func (m model) clockBody(w, rows int) string {
	now := timeNow()
	at := now.Format("15:04")
	sleep := ""
	switch {
	case !m.sleepAt.IsZero():
		left := max(0, m.sleepAt.Sub(now))
		sleep = "sleep in " + fmtTime(left)
	case m.sleepSong != "":
		sleep = "sleep after this song"
	}
	var lines []string
	const plain = 17 // cells the figures take
	if figures := m.clockFigures(at, w, rows); figures != nil {
		for _, l := range figures {
			lines = append(lines, colored(accentHi, false, l))
		}
	} else if w >= plain && rows >= 5 {
		scale := 1
		if w >= 2*plain && rows >= 10 {
			scale = 2
		}
		for row := range 5 * scale {
			var b strings.Builder
			for i, r := range at {
				if i > 0 {
					b.WriteString(strings.Repeat(" ", scale))
				}
				for _, c := range digits[r][row/scale] {
					b.WriteString(strings.Repeat(string(c), scale))
				}
			}
			lines = append(lines, colored(accentHi, false, b.String()))
		}
	} else {
		lines = append(lines, colored(accentHi, true, at))
	}
	if rows >= len(lines)+2 {
		lines = append(lines, "", colored(fgFaint, false, now.Format("Mon 2 Jan")))
	}
	if sleep != "" {
		if len(lines) >= rows { // the timer matters more than the big figures
			lines = []string{colored(accentHi, true, at)}
		}
		lines = append(lines, colored(fgDim, false, sleep))
	}
	return middle(lines, w, rows)
}

// bigText is letters drawn large, kept so that they are drawn once.
type bigText struct {
	text  string
	w, h  int
	lines []string
}

// shaped is whether a script has to be left to the terminal to draw: its
// letters join or run right to left, which drawing one by one would break.
func shaped(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Arabic, unicode.Hebrew, unicode.Devanagari, unicode.Bengali,
			unicode.Tamil, unicode.Thai, unicode.Myanmar, unicode.Khmer)
	})
}

// bigWrap draws text in large letters over as many big lines as rows hold,
// breaking between words where it can; nil if it cannot all be drawn.
func bigWrap(text string, w, rows int) []string {
	if shaped(text) {
		return nil
	}
	var out []string
	rest := []rune(strings.TrimSpace(text))
	for len(rest) > 0 {
		// the most that fits, ending at a space if there is one
		lo, hi := 0, min(len(rest), w)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if bigName(string(rest[:mid]), w) != nil || strings.TrimSpace(string(rest[:mid])) == "" {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		if lo == 0 {
			return nil
		}
		if lo < len(rest) && rest[lo] != ' ' {
			if i := strings.LastIndex(string(rest[:lo]), " "); i > 0 {
				lo = len([]rune(string(rest[:lo])[:i]))
			}
		}
		lines := bigName(strings.TrimSpace(string(rest[:lo])), w)
		if lines == nil || len(out)+len(lines) > rows {
			return nil
		}
		out = append(out, lines...)
		rest = []rune(strings.TrimSpace(string(rest[lo:])))
	}
	return out
}

func (m model) large(name, text string, w, rows int) []string {
	store := m.panelData()
	if c, ok := store.big[name]; ok && c.text == text && c.w == w && c.h == rows {
		return c.lines
	}
	if store.big == nil {
		store.big = map[string]bigText{}
	}
	c := bigText{text, w, rows, bigWrap(text, w, rows)}
	store.big[name] = c
	return c.lines
}

// bigBody is text in large letters, or as it is where they do not fit, with a
// smaller line under it.
func (m model) bigBody(name, text, under string, w, rows int) string {
	room := rows
	if under != "" {
		room--
	}
	var lines []string
	for _, l := range m.large(name, text, w-2, room) {
		lines = append(lines, colored(accentHi, false, l))
	}
	if lines == nil {
		for _, l := range wrapped(text, w-2, room) {
			lines = append(lines, colored(accentHi, true, l))
		}
	}
	if under != "" {
		lines = append(lines, colored(fgDim, false, ansi.Truncate(under, w, "…")))
	}
	return middle(lines, w, rows)
}

func (m model) bigLyricBody(w, rows int) string {
	switch {
	case m.st.Live:
		return says(w, rows, liveMark+" radio")
	case m.st.Now.ID == "" && len(m.ly.Lines) == 0:
		return says(w, rows, "nothing playing")
	case m.lyBusy:
		return says(w, rows, m.spinner()+" looking up lyrics…")
	case len(m.ly.Lines) == 0:
		return says(w, rows, "no lyrics for this track")
	case !m.lyTimed():
		return says(w, rows, "these lyrics have no timing")
	}
	text := "♪"
	if i := m.lyCurrent(); i >= 0 && i < len(m.ly.Lines) && m.ly.Lines[i].Text != "" {
		text = m.ly.Lines[i].Text
	}
	return m.bigBody("big_lyric", text, "", w, rows)
}
