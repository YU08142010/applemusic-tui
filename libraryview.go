package main

// The Library tab: a menu of Playlists, Artists, Albums and Songs on the left,
// and the chosen list, or what was opened from it, on the right.

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"

	"github.com/YU08142010/applemusic-tui/engine"
)

// The sections, in menu order.
const (
	secPlaylists = iota
	secArtists
	secAlbums
	secSongs
	secMade
	secRecent
	secCharts
	secRadio
	secVideos // shown after Songs, when videos are on
	secCount
)

var (
	sectionNames  = [secCount]string{"Playlists", "Artists", "Albums", "Songs", "Made for You", "Recently Played", "Charts", "Radio", "Music Videos"}
	sectionSource = [secCount]string{"playlists", "artists", "albums", "songs", "made", "recent", "charts", "radio", "videos"}
)

// How deep into the library the cursor is.
const (
	levelMenu = iota // on the menu
	levelList        // in the section's list
	levelOpen        // in the songs of one playlist, artist or album
)

// libEntry is a library item with where it sorts.
type libEntry struct {
	engine.LibraryItem
	head string // header it stands under, "" in lists without headers
	at   int    // place in the whole list, set while it is filtered
}

type libraryView struct {
	open  bool  // the Library tab is the one shown
	order []int // the menu's sections, nil for all of them
	sec   int
	level int
	sel   int // cursor in the section's list
	inSel int // cursor in the opened songs

	videos bool // [ui] video
	lists  [secCount][]libEntry
	loaded [secCount]bool
	errs   [secCount]string
	asked  [secCount]bool // a load is on its way
	turn   int            // goes up when what is being read has become out of date

	opened libEntry   // the playlist, artist or album
	tracks []libEntry // of an opened playlist or album
	busy   bool       // those are still loading
	err    string
	cover  image.Image // of the open album or playlist
	shuf   bool        // the Shuffle button is the chosen one

	covers     map[string]image.Image // of the charts, nil while on the way
	coverRetry map[string]float64     // m.t when a cover that failed is asked for again

	finds  [2]finder // the filter of the section's list, and of what is open
	typing bool      // keys go into the filter's text
}

type (
	libraryListMsg struct {
		sec   int
		items []engine.LibraryItem
		err   error
		turn  int // the reading it answers
	}
	libraryTracksMsg struct {
		id    string
		items []engine.LibraryItem
		err   error
		again bool // read over what is shown, after a change
	}
)

// sectionOf is the header a name belongs under.
func sectionOf(name string) string {
	for _, r := range norm.NFKD.String(name) {
		if p, ok := plainLatin[unicode.ToLower(r)]; ok {
			r = p
		}
		if r < unicode.MaxASCII && r|0x20 >= 'a' && r|0x20 <= 'z' {
			return string(unicode.ToUpper(r))
		}
		for _, s := range scripts {
			if unicode.In(r, s.tables...) {
				return s.head
			}
		}
		break
	}
	return headOther
}

// sortKey compares names without case, without the marks that leave a letter
// the same one, and katakana together with hiragana.
func sortKey(name string) string {
	var base rune
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			if optionalMark(base, r) {
				return -1
			}
			return r
		case r >= 'ァ' && r <= 'ヶ':
			r -= 'ァ' - 'ぁ'
		}
		base = unicode.ToLower(r)
		return base
	}, norm.NFKD.String(name))
}

// optionalMark is whether a mark is left out when names are typed: the accents
// of Latin and Greek, the two dots of ё, and the vowel points and hamza of
// Arabic and Hebrew. In other writing the marks are part of the spelling.
func optionalMark(base, mark rune) bool {
	switch {
	case unicode.In(base, unicode.Latin, unicode.Greek):
		return true
	case unicode.Is(unicode.Cyrillic, base):
		return base == 'е' && mark == 0x0308
	}
	return unicode.In(base, unicode.Arabic, unicode.Hebrew)
}

// sortEntries orders items the way section shows them: playlists as the library
// has them, what Apple sends as it came, the rest by name under A to Z, then
// each writing system, then "#".
func sortEntries(sec int, items []engine.LibraryItem) []libEntry {
	out := make([]libEntry, len(items))
	for i, it := range items {
		out[i] = libEntry{LibraryItem: it, head: it.Group}
		if sec == secArtists || sec == secAlbums || sec == secSongs {
			out[i].head = sectionOf(it.Title)
		}
	}
	if sec != secArtists && sec != secAlbums && sec != secSongs {
		return out
	}
	// the order each language expects of its own letters
	order := collate.New(language.Und, collate.IgnoreCase)
	slices.SortStableFunc(out, func(a, b libEntry) int {
		return cmp.Or(cmp.Compare(headRank(a.head), headRank(b.head)), cmp.Compare(a.head, b.head),
			order.CompareString(a.Title, b.Title))
	})
	return out
}

// openTracks are the songs of what is open. An artist's are picked from the
// library's songs, which are already in title order.
func (l libraryView) openTracks() []libEntry {
	if l.opened.Kind != "artist" {
		return l.tracks
	}
	var out []libEntry
	for _, s := range l.lists[secSongs] {
		if slices.Contains(s.Artists, l.opened.ID) {
			s.head = ""
			out = append(out, s)
		}
	}
	return out
}

// openStatus is the loading state of what is open.
func (l libraryView) openStatus() (busy bool, err string) {
	if l.opened.Kind == "artist" {
		return !l.loaded[secSongs] && l.errs[secSongs] == "", l.errs[secSongs]
	}
	return l.busy, l.err
}

// all is the list on the right before any filter.
func (l libraryView) all() []libEntry {
	if l.level == levelOpen {
		return l.openTracks()
	}
	return l.lists[l.sec]
}

// playList is what playing from here queues, the whole list even when it is
// filtered, and where the cursor is in it: -1 on the buttons.
func (l libraryView) playList() ([]libEntry, int) {
	all, i := l.all(), l.cursorAt()
	if i >= 0 && l.query() != "" {
		if list := l.entries(); i < len(list) {
			i = list[i].at
		}
	}
	return all, i
}

// cursorAt is the selected entry of that list, kept inside it.
func (l libraryView) cursorAt() int {
	sel := l.sel
	if l.level == levelOpen {
		sel = l.inSel
	}
	return max(l.top(), min(sel, len(l.entries())-1))
}

// move steps the cursor of whichever level has it.
func (l *libraryView) move(step int) {
	switch l.level {
	case levelMenu:
		shown := l.sections()
		at := max(0, min(slices.Index(shown, l.sec)+step, len(shown)-1))
		if sec := shown[at]; sec != l.sec {
			l.showSection(sec)
		}
	case levelList:
		l.sel = max(l.top(), min(l.cursorAt()+step, len(l.entries())-1))
	default:
		l.inSel = max(l.top(), min(l.cursorAt()+step, len(l.entries())-1))
	}
}

// showSection puts a section on the right, its cursor at the top.
func (l *libraryView) showSection(sec int) {
	l.sec, l.sel = sec, 0
	l.finds[0], l.typing = finder{}, false
	if sec == secSongs {
		l.sel = -1
	}
}

func (l *libraryView) back() {
	if l.level == levelList {
		l.finds[0] = finder{}
	}
	l.typing = false
	l.level = max(levelMenu, l.level-1)
}

// showLibrary switches to the Library tab and reads the library again, keeping
// what is already on screen until the answers arrive.
func (m model) showLibrary() (model, tea.Cmd) {
	m.lib.open, m.searchOpen, m.focus = true, false, focusQueue
	m.lib.typing = false
	cmd := m.loadLibrary()
	return m, cmd
}

func (m *model) loadLibrary() tea.Cmd {
	eng := m.eng
	var cmds []tea.Cmd
	turn := m.lib.turn
	for sec := range secCount {
		if m.lib.asked[sec] || (sec == secVideos && !m.videos) {
			continue
		}
		m.lib.asked[sec] = true
		cmds = append(cmds, func() tea.Msg {
			items, err := eng.LibrarySection(sectionSource[sec])
			return libraryListMsg{sec, items, err, turn}
		})
	}
	return tea.Batch(cmds...)
}

func (m *model) libraryList(msg libraryListMsg) {
	l := &m.lib
	if msg.turn != l.turn {
		return // asked before something was removed
	}
	l.asked[msg.sec] = false
	if msg.err != nil {
		l.errs[msg.sec] = msg.err.Error()
		m.note, m.noteAt = msg.err.Error(), m.t
		return
	}
	// the chosen entry stays chosen; a recommendation can be under two groups
	var id, head string
	shown := *l
	shown.level = levelList
	if list := shown.entries(); msg.sec == l.sec && l.sel >= 0 && l.sel < len(list) {
		id, head = list[l.sel].ID, list[l.sel].head
	}
	items := msg.items
	switch msg.sec {
	case secPlaylists, secAlbums, secSongs, secRecent: // the store's lists keep theirs
		items = m.withoutGone(items)
	}
	l.lists[msg.sec] = sortEntries(msg.sec, items)
	l.loaded[msg.sec], l.errs[msg.sec] = true, ""
	shown = *l
	shown.level = levelList
	if i := slices.IndexFunc(shown.entries(), func(e libEntry) bool { return e.ID == id && e.head == head }); id != "" && i >= 0 {
		l.sel = i
	}
}

func (l *libraryView) gotTracks(msg libraryTracksMsg) {
	if (!l.busy && !msg.again) || msg.id != l.opened.ID {
		return
	}
	if msg.again && msg.err != nil {
		return // the list that is there stays
	}
	l.busy = false
	if msg.err != nil {
		l.err = msg.err.Error()
		return
	}
	l.tracks = make([]libEntry, len(msg.items))
	discs := false
	for i, it := range msg.items {
		l.tracks[i] = libEntry{LibraryItem: it}
		discs = discs || it.Disc > 1
	}
	if l.opened.Kind != "album" {
		return
	}
	slices.SortStableFunc(l.tracks, func(a, b libEntry) int {
		return cmp.Or(cmp.Compare(a.Disc, b.Disc), cmp.Compare(a.Number, b.Number))
	})
	if discs {
		for i := range l.tracks {
			l.tracks[i].head = fmt.Sprintf("Disc %d", max(1, l.tracks[i].Disc))
		}
	}
}

// libraryEnter goes one level in, or plays from the chosen song.
func (m model) libraryEnter() (tea.Model, tea.Cmd) {
	l := &m.lib
	if l.level == levelMenu {
		l.level = levelList
		return m, nil
	}
	list := l.entries()
	if len(list) == 0 {
		return m, nil
	}
	i := l.cursorAt()
	if l.level == levelOpen || i < 0 {
		return m.playOpen(*l)
	}
	switch e := list[i]; e.Kind {
	default:
		return m.openEntry(e)
	case "station":
		return m.playStation(e.Track)
	case videoKind:
		return m.playVideo(e.Track)
	case "song":
		all, at := l.playList()
		if songs := songsOnly(all, at); len(songs) < len(all) { // recently played lists albums too
			return m.playLibrary(songs, slices.IndexFunc(songs, func(s libEntry) bool { return s.ID == e.ID }), sectionNames[l.sec])
		}
		return m.playLibrary(all, at, "Songs")
	}
}

// openEntry opens a list, an album or an artist of the library.
func (m model) openEntry(e libEntry) (tea.Model, tea.Cmd) {
	l := &m.lib
	l.level, l.opened, l.inSel = levelOpen, e, 0
	l.finds[1], l.typing = finder{}, false
	l.tracks, l.err, l.busy = nil, "", e.Kind != "artist"
	l.cover, l.shuf, l.inSel = nil, false, -1
	if e.Kind == "artist" {
		return m, nil
	}
	return m, m.readTracks(e, false)
}

func (m model) readTracks(e libEntry, again bool) tea.Cmd {
	eng := m.eng
	return func() tea.Msg {
		items, err := eng.LibraryTracks(e.Kind, e.ID)
		return libraryTracksMsg{e.ID, items, err, again}
	}
}

// changed reads again what is on screen after something was written to the
// library, so that it shows at once.
func (m *model) changed() tea.Cmd {
	m.added()
	m.lib.turn++
	m.lib.asked = [secCount]bool{}
	if !m.lib.open {
		return nil // the tab reads again when it is shown
	}
	cmds := []tea.Cmd{m.loadLibrary()}
	if o := m.lib.opened; m.lib.level == levelOpen && strings.HasPrefix(o.ID, "p.") && !m.lib.busy {
		cmds = append(cmds, m.readTracks(o, true))
	}
	return tea.Batch(cmds...)
}

// playsOnEnter is whether ↵ would start audio rather than open a list.
func (m model) playsOnEnter() bool {
	if m.pageHasKeys() {
		return m.page.open || m.artist.song() >= 0
	}
	if !m.lib.open {
		return true
	}
	list := m.lib.entries()
	if m.lib.level == levelMenu || len(list) == 0 {
		return false
	}
	i := m.lib.cursorAt()
	return i < 0 || list[i].Kind == "song" || list[i].Kind == "station" || list[i].Kind == videoKind
}

// songsOnly is the songs of a list; at is the one that has to be among them.
func songsOnly(list []libEntry, at int) []libEntry {
	out := make([]libEntry, 0, len(list))
	for _, e := range list {
		if e.Kind == "song" || e.Kind == "" {
			out = append(out, e)
		}
	}
	return out
}

func songIDs(list []libEntry) []string {
	ids := make([]string, 0, len(list))
	for _, e := range list {
		if e.Kind != videoKind {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// playLibrary queues the list on screen and starts at entry i. source is what
// the queue is then said to be.
func (m model) playLibrary(list []libEntry, i int, source string) (tea.Model, tea.Cmd) {
	return m.playSongs(list, i, list[i].Title, source, nil)
}

// playSongs is playLibrary with the name shown while it loads, and shuffle set
// first if it is not nil.
func (m model) playSongs(list []libEntry, i int, loading, source string, shuffle *bool) (tea.Model, tea.Cmd) {
	if m.audioInitializing() {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	if i >= 0 && i < len(list) && list[i].Kind == videoKind {
		if shuffle == nil {
			return m.playVideo(list[i].Track)
		}
	}
	list, i = withoutVideos(list, i)
	if len(list) == 0 {
		m.note, m.noteAt = "only videos here: choose one to play it", m.t
		return m, nil
	}
	ids := songIDs(list)
	return m.replaceQueue(func(m model) (tea.Model, tea.Cmd) {
		eng := m.eng
		m.loading, m.loadSnap, m.loadStart = loading, snap(m.st), m.t
		m.loadHideQueue = true // the whole queue is being replaced
		m.source = source
		if shuffle != nil {
			m.st.Shuffle = *shuffle
		}
		m.beginAudioInitialization()
		return m, doCmd(func() error {
			if shuffle != nil {
				if err := eng.SetShuffle(*shuffle); err != nil {
					return err
				}
			}
			return eng.PlaySongs(ids, i)
		})
	})
}

// menuPanel is the LIBRARY box's body.
func (m model) menuPanel(w, h int) string {
	var b strings.Builder
	shown := m.lib.sections()
	for _, i := range shown {
		name := sectionNames[i]
		line := colored(fgDim, false, "  "+name)
		if i == m.lib.sec {
			line = colored(accentHi, false, "▸ ") + colored(fgBright, false, name)
			if m.focus == focusQueue && m.lib.level == levelMenu && !m.pageHasKeys() {
				line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
			}
		}
		b.WriteString(pad(line, w) + "\n")
	}
	for range h - 1 - len(shown) {
		b.WriteString(pad("", w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) listTitle(l libraryView) string {
	if l.level != levelOpen {
		name := strings.ToUpper(sectionNames[l.sec])
		if !l.loaded[l.sec] {
			return name
		}
		return name + " · " + l.counted(len(l.lists[l.sec]))
	}
	count := ""
	if busy, err := l.openStatus(); !busy && err == "" {
		if n := len(l.openTracks()); l.query() != "" {
			count = " · " + l.counted(n)
		} else if n == 1 {
			count = " · 1 song"
		} else {
			count = fmt.Sprintf(" · %d songs", n)
		}
	}
	// A long name gives way so the count stays.
	mark := explicit(l.opened.Explicit)
	room := max(1, m.layout().forPage().vw-lipgloss.Width(" ‹ "+mark+count))
	return "‹ " + lipgloss.NewStyle().MaxWidth(room).Render(l.opened.Title) + mark + count
}

// listRow is one screen row of the list: an entry, a header rule or a gap.
type listRow struct {
	entry int // -1 for a header or a gap, or buttonsRow
	head  string
	text  string // a line drawn as it is
	part  int    // of an entry drawn over a cover, from 1
}

// listRows lays the list out and finds the row the cursor is on.
func (l libraryView) listRows() (rows []listRow, cursor int) {
	head, sel := "", l.cursorAt()
	for i, e := range l.entries() {
		if e.head != head {
			head = e.head
			if len(rows) > 0 {
				rows = append(rows, listRow{entry: -1})
			}
			rows = append(rows, listRow{entry: -1, head: head})
		}
		if i == sel {
			cursor = len(rows)
		}
		rows = append(rows, listRow{entry: i})
	}
	return rows, cursor
}

// listWindow is the rows on screen: the list scrolls with the cursor.
func (l libraryView) listWindow(height int) []listRow {
	rows, cursor := l.listRows()
	if l.tiled() {
		rows, cursor = tile(rows, cursor, albumArtRows(height))
	}
	start := max(0, min(cursor-height/2, len(rows)-height))
	return rows[start:min(len(rows), start+height)]
}

// listPanel is the body of the box on the right.
func (m model) listPanel(l libraryView, focused bool, w, h int) string {
	height := h - 1
	busy, err := !l.loaded[l.sec] && l.errs[l.sec] == "", l.errs[l.sec]
	if l.level == levelOpen {
		busy, err = l.openStatus()
	} else if l.loaded[l.sec] {
		err = "" // a failed refresh leaves the list that is there
	}
	if f := l.find(); f.on && !busy && err == "" {
		// the text being typed stands over the matches
		line := " " + colored(fgFaint, false, filterPrompt) + colored(fgBright, false, typedFilter(f.q, w))
		return pad(line, w) + "\n" + m.listBody(l, focused, w, height-1)
	}
	switch {
	case busy:
		return centeredRows(colored(fgFaint, false, m.spinner()+" loading…"), w, height)
	case err != "":
		return centeredRows(pad(colored(fgDim, false, err), min(lipgloss.Width(err), w)), w, height)
	}
	return m.listBody(l, focused, w, height)
}

// listBody is the rows of the list in a w×height block.
func (m model) listBody(l libraryView, focused bool, w, height int) string {
	list := l.entries()
	if len(list) == 0 {
		return centeredRows(colored(fgFaint, false, "nothing here"), w, height)
	}
	var b strings.Builder
	window := m.visibleRows(l, focused, w, height)
	art := map[int][]string{}
	for r := range height {
		line := ""
		if r < len(window) {
			switch row := window[r]; {
			case row.part > 0:
				if art[row.entry] == nil {
					art[row.entry] = m.chartArt(l, list[row.entry], albumArtRows(height))
				}
				line = m.chartRow(l, list[row.entry], row.part-1, albumArtRows(height), w,
					focused && row.entry == l.cursorAt(), art[row.entry])
			case row.entry >= 0:
				line = m.libraryRow(l, list[row.entry], w, focused && row.entry == l.cursorAt())
			case row.text != "":
				line = row.text
			case row.head != "":
				rule := " " + row.head + " "
				line = colored(accentHi, false, rule) +
					colored(borderDim, false, strings.Repeat("─", max(0, w-lipgloss.Width(rule)-1)))
			}
		}
		b.WriteString(pad(line, w) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) libraryRow(l libraryView, e libEntry, w int, selected bool) string {
	album := l.level == levelOpen && l.opened.Kind == "album" // numbered
	lead, by, dur := "  ", "", ""
	if album {
		number := "   "
		if e.Number > 0 {
			number = fmt.Sprintf("%3d", e.Number)
		}
		lead = number + "  "
	}
	if e.Artist != "" && !(album && e.Artist == l.artist()) && (e.Kind == "song" || e.Kind == "album") {
		by = " — " + e.Artist
	}
	if e.Kind == "song" && e.Duration > 0 {
		dur = colored(fgFaint, false, fmtTime(e.Duration)) + " "
	}
	title, mark, by, end := m.rowName("list", e.ID, selected,
		e.Title, by, m.marks(e.ID, e.Explicit), w-width(lead)-lipgloss.Width(dur)-1)
	left := colored(fgFaint, false, lead) + colored(fgDim, false, title) + mark +
		colored(fgFaint, false, by) + end
	line := pad(left, w-lipgloss.Width(dur)-1) + " " + dur
	if selected {
		line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
	}
	return line
}

// libraryMouse handles the pointer over the two panels of the Library tab.
func (m model) libraryMouse(msg tea.MouseMsg, lay layout) (tea.Model, tea.Cmd) {
	l := &m.lib
	onMenu := msg.X < lay.leftW
	row := msg.Y - lay.queueTop() // below the border and the title
	if onMenu && msg.Button != tea.MouseButtonRight {
		m.closeRight() // the menu's own list goes where the page was
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		step := 1
		if msg.Button == tea.MouseButtonWheelUp {
			step = -1
		}
		switch {
		case onMenu:
			l.level = levelMenu
		case l.level == levelMenu:
			l.level = levelList
		}
		m.focus = focusQueue
		l.move(step)
	case tea.MouseButtonLeft, tea.MouseButtonRight:
		menu := msg.Button == tea.MouseButtonRight // open the menu, not the row
		if menu && (onMenu || row < 0) {
			return m, nil
		}
		switch {
		case onMenu && row >= 0 && row < len(l.sections()):
			l.typing = false
			if sec := l.sections()[row]; l.sec != sec {
				l.showSection(sec)
			}
			l.level, m.focus = levelMenu, focusQueue
		case !onMenu && row == -1 && l.level == levelOpen: // the title
			l.back()
		case !onMenu && row >= 0 && row < lay.queueRows():
			height := lay.queueRows()
			if l.level != levelMenu {
				var onList bool
				if row, height, onList = l.filterClick(row, height); !onList {
					m.focus = focusQueue
					return m, nil
				}
			}
			window := m.visibleRows(*l, false, lay.vw, height)
			if row >= len(window) || !l.clickList(window[row], msg.X-lay.leftW-1, lay.vw, m.st.Shuffle) {
				return m, nil
			}
			if l.level == levelMenu {
				l.level = levelList
			}
			m.focus = focusQueue
			if menu {
				return m.openRowMenu(l)
			}
			return m.libraryEnter()
		}
	}
	return m, nil
}
