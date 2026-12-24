package main

// The command palette ":" opens: every action by name, filtered by typing.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

type palette struct {
	query string
	sel   int
}

type paletteAction struct {
	name, key string // key does the same, "" for none
	act       int    // the song menu's row it stands for
	state     string // how what it changes stands now
	alias     bool   // one of the config's [commands]
	run       func(model) (tea.Model, tea.Cmd)
}

// keyRun does what a key does.
func keyRun(key string) func(model) (tea.Model, tea.Cmd) {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	if key == " " {
		msg.Type = tea.KeySpace
	}
	return func(m model) (tea.Model, tea.Cmd) {
		// the action's own key, whatever the config has made of the keys
		keys := m.keys
		m.keys = nil
		if l := m.filtered(); l != nil {
			l.typing = false // not a letter for the filter
		}
		next, cmd := m.updateKeys(msg)
		if n, ok := next.(model); ok {
			n.keys = keys
			return n, cmd
		}
		return next, cmd
	}
}

// keyed is an action a key also does.
func keyed(name, key string) paletteAction {
	return paletteAction{name: name, key: key, run: keyRun(key)}
}

// actionOf is the action whose own key this is.
func actionOf(key string) string {
	for _, a := range keyActions {
		if a.key == key {
			return a.name
		}
	}
	return ""
}

// menuRows are the song menu's rows for a song, album or playlist by name.
// Those that depend on what it is in the library wait for that to be read.
func (m model) menuRows(prefix string, song engine.Track, playlist string) []paletteAction {
	if song.ID == "" || song.Kind == "station" || song.Kind == videoKind || (m.st.Live && song.ID == m.st.Now.ID) {
		return nil
	}
	rows := []entry{{"remove from library…", actRemove}, {"delete playlist…", actDeletePlaylist}}
	if song.Kind != "album" && song.Kind != "playlist" {
		favorite := "favorite"
		if m.favs[song.ID] {
			favorite = "unfavorite"
		}
		rows = []entry{
			{"go to album", actGoAlbum}, {"go to artist", actGoArtist}, {favorite, actFavorite},
			{"add to library", actAdd}, {"add to playlist…", actPlaylist}, {"start station", actStation}, {"info", actInfo},
			{"remove from library…", actRemove},
		}
		if strings.HasPrefix(playlist, "p.") {
			rows = append(rows, entry{"remove from playlist…", actRemoveFromPlaylist})
		}
	}
	var out []paletteAction
	for _, e := range rows {
		act := e.act
		out = append(out, paletteAction{name: prefix + e.label, act: act, run: func(m model) (tea.Model, tea.Cmd) {
			return m.chooseByName(song, playlist, act)
		}})
	}
	return out
}

// chooseByName does a row of the song menu without the menu being opened first.
func (m model) chooseByName(song engine.Track, playlist string, act int) (tea.Model, tea.Cmd) {
	menu := &popupMenu{kind: menuSong, song: song, playlist: playlist}
	i := slices.IndexFunc(menu.entries(m), func(e entry) bool { return e.act == act })
	switch act {
	case actRemove, actDeletePlaylist, actRemoveFromPlaylist:
		// the menu is opened to read what there is, and takes it from there
		next, cmd := m.openSongMenuFor(song, playlist)
		if next.menu != nil {
			next.menu.want = act
		}
		return next, cmd
	}
	if i < 0 {
		return m, nil
	}
	menu.sel = i
	m.menu = menu
	return m.chooseRow()
}

// wantedRow chooses the row that was asked for by name, once it can be told
// whether it is there.
func (m model) wantedRow() (tea.Model, tea.Cmd) {
	if m.menu == nil || m.menu.want == actNone || (m.menu.status == nil && m.menu.list == nil) {
		return m, nil
	}
	menu := *m.menu
	i := slices.IndexFunc(menu.entries(m), func(e entry) bool { return e.act == menu.want })
	menu.want = actNone
	m.menu = &menu
	if i < 0 {
		m.menu = nil
		m.note, m.noteAt = "nothing to remove", m.t
		return m, nil
	}
	menu.sel = i
	return m.chooseRow()
}

// playShown plays all of the list shown, in order or shuffled.
func playShown(shuffle bool) func(model) (tea.Model, tea.Cmd) {
	return func(m model) (tea.Model, tea.Cmd) {
		l := m.shownList()
		if l == nil {
			return m, nil
		}
		l.shuf = shuffle
		return m.playOpen(*l)
	}
}

// shownList is the list on screen that has Play and Shuffle over it.
func (m *model) shownList() *libraryView {
	var l *libraryView
	switch {
	case m.rightOpen():
		if m.page.open {
			l = &m.page
		}
	case m.lib.open && m.lib.level != levelMenu:
		l = &m.lib
	}
	if l == nil || !l.hasButtons() || len(l.entries()) == 0 {
		return nil
	}
	return l
}

// openSection shows a part of the library.
func (m model) openSection(sec int) (tea.Model, tea.Cmd) {
	m.closeRight()
	m.lib.showSection(sec)
	m.lib.level = levelList
	return m.showLibrary()
}

// wearTheme puts a theme on for this run; the config file is left alone.
func (m model) wearTheme(name string) model {
	with := maps.Clone(m.cfg)
	if with == nil {
		with = map[string]string{}
	}
	with["theme.name"] = name
	if name == randomTheme {
		drawTheme(m.themeName) // another than the one worn
	}
	t := themeFromConfig(with)
	m.themeName = t.name
	applyTheme(t)
	m.applyAutoTheme()
	if name == randomTheme {
		name = t.name // say which
	}
	m.note, m.noteAt = "theme: "+name, m.t
	return m
}

// hasClock is whether any layout shows the clock.
func (m model) hasClock() bool {
	return (m.tile != nil && m.tile.has("clock")) ||
		slices.ContainsFunc(m.layouts, func(l namedLayout) bool { return l.spec != nil && l.spec.has("clock") })
}

// paletteActions are what can be done as things stand, the everyday ones first.
func (m model) paletteActions() []paletteAction {
	var out []paletteAction
	add := func(name string, run func(model) (tea.Model, tea.Cmd)) {
		out = append(out, paletteAction{name: name, run: run})
	}
	key := func(name, k string) { out = append(out, keyed(name, k)) }

	key("Play / pause", " ")
	key("Next song", "n")
	key("Previous song", "p")
	if m.st.Now.ID != "" && !m.st.Live {
		add("Restart song", func(m model) (tea.Model, tea.Cmd) { return m.seek(0) })
		add("Seek forward", func(m model) (tea.Model, tea.Cmd) { return m.seek(min(m.st.Pos+m.seekStep(), m.st.Dur)) })
		add("Seek back", func(m model) (tea.Model, tea.Cmd) { return m.seek(max(m.st.Pos-m.seekStep(), 0)) })
	}
	key("Shuffle", "s")
	key("Repeat", "r")
	add("Volume up", func(m model) (tea.Model, tea.Cmd) { return m.changeVolume(m.volumeStep()) })
	add("Volume down", func(m model) (tea.Model, tea.Cmd) { return m.changeVolume(-m.volumeStep()) })
	key("Mute / unmute", "M")

	out = append(out, m.menuRows("Playing song: ", m.st.Now, "")...)
	chosen, playlist := m.selected()
	if chosen.ID != m.st.Now.ID {
		out = append(out, m.menuRows("Selected: ", chosen, playlist)...)
	}
	links := func(prefix string, t engine.Track) {
		if t.ID == "" {
			return
		}
		add(prefix+"copy link", func(m model) (tea.Model, tea.Cmd) {
			return m.linkOf(t, "link copied: ", copyText)
		})
		add(prefix+"open in browser", func(m model) (tea.Model, tea.Cmd) {
			return m.linkOf(t, "opened ", openURL)
		})
	}
	links("Playing song: ", m.st.Now)
	if chosen.ID != m.st.Now.ID {
		links("Selected: ", chosen)
	}
	key("Song menu", "m")
	if chosen.ID != "" && m.focus == focusQueue {
		key("Selected: play next", "A")
		key("Selected: play last", "a")
	}
	if m.focus == focusQueue && !m.lib.open && !m.pageHasKeys() && m.selIdx > m.st.QueuePos && m.selIdx < len(m.st.Queue) {
		key("Queue: remove selected song", "x")
		key("Queue: move selected song up", "shift+up")
		key("Queue: move selected song down", "shift+down")
	}
	key("Open / play selected", "enter")
	key("Selection: up", "k")
	key("Selection: down", "j")
	key("Focus: next panel", "tab")
	if m.rightOpen() || m.lib.open {
		key("Back / close", "esc")
	}
	if m.shownList() != nil {
		add("Play this list", playShown(false))
		add("Shuffle this list", playShown(true))
	}
	if (m.pageHasKeys() && m.page.open) || (m.lib.open && m.focus == focusQueue && !m.rightOpen()) {
		key("Filter this list", "f")
	}
	if m.lyTimed() && len(m.ly.Lines) > 0 {
		add("Lyrics: line up", func(m model) (tea.Model, tea.Cmd) { return m.browseLyrics(-1), nil })
		add("Lyrics: line down", func(m model) (tea.Model, tea.Cmd) { return m.browseLyrics(1), nil })
		add("Lyrics: jump to line", func(m model) (tea.Model, tea.Cmd) { return m.seekLyric(m.lyLine()) })
	}

	key("Search", "/")
	other := "Library tab"
	if m.lib.open {
		other = "Player tab"
	}
	key(other, "g")
	for _, sec := range m.lib.sections() {
		add("Library: "+sectionNames[sec], func(m model) (tea.Model, tea.Cmd) { return m.openSection(sec) })
	}
	if m.toCome() {
		add("Clear up next", func(m model) (tea.Model, tea.Cmd) {
			return m.askToClear("Clear up next?", model.clearUpNext)
		})
	}
	if len(m.st.Queue) > 0 {
		add("Clear queue", func(m model) (tea.Model, tea.Cmd) {
			return m.askToClear("Clear the queue?", model.clearQueue)
		})
	}

	if len(m.queueSongs()) > 0 {
		add("Save queue as playlist", model.askPlaylistName)
	}
	add("Shuffle library", model.shuffleLibrary)

	key("Sleep timer…", "t")
	for _, c := range sleepChoices {
		minutes := c.minutes
		add("Sleep timer: "+strings.ToLower(c.label), func(m model) (tea.Model, tea.Cmd) {
			m.setSleep(minutes)
			return m, nil
		})
	}
	if len(m.layouts) > 1 {
		out = append(out, paletteAction{name: "Layouts…", key: "L", run: func(m model) (tea.Model, tea.Cmd) {
			return m.openLayouts(), nil
		}})
		out = append(out, paletteAction{name: "Next layout", run: func(m model) (tea.Model, tea.Cmd) {
			return m.showLayout((m.layoutIndex() + 1) % len(m.layouts))
		}})
		for i, l := range m.layouts {
			add("Layout: "+l.name, func(m model) (tea.Model, tea.Cmd) { return m.showLayout(i) })
		}
	}
	if !m.noViz {
		key("Next visualizer", "v")
		for _, mode := range vizRotation(m.cfg) {
			add("Visualizer: "+vizModeName(mode), func(m model) (tea.Model, tea.Cmd) {
				m.vizMode = mode
				saveVizMode(mode)
				return m, nil
			})
		}
	}
	key("Equalizer", "Q")
	out = append(out,
		paletteAction{name: "Equalizer: presets…", key: "P", run: func(m model) (tea.Model, tea.Cmd) { return m.openEQList(), nil }},
		paletteAction{name: "Equalizer: on / off", key: "b", run: func(m model) (tea.Model, tea.Cmd) {
			m.eqOff = !m.eqOff
			return m.commitEQ()
		}},
		paletteAction{name: "Equalizer: flat", key: "0", run: func(m model) (tea.Model, tea.Cmd) { return m.useEQ([10]int{}) }})
	for i := range eqFreqs {
		band := "Equalizer: " + eqBandName(i)
		add(band+" up", func(m model) (tea.Model, tea.Cmd) { return m.setBand(i, m.eqGains[i]+1) })
		add(band+" down", func(m model) (tea.Model, tea.Cmd) { return m.setBand(i, m.eqGains[i]-1) })
	}
	for i, p := range m.eqChoices() {
		add("Equalizer: "+p.name, func(m model) (tea.Model, tea.Cmd) { return m.choose(i) })
	}
	key("Output device", "O")
	key("Lyrics timing: earlier", "]")
	key("Lyrics timing: later", "[")
	add("Lyrics timing: reset", func(m model) (tea.Model, tea.Cmd) { return m.setOffset(0), nil })
	if m.translationLanguage() != "" {
		key("Translation on / off", "T")
	}
	key("Karaoke", "K")
	if m.videos {
		key("Video size", "V")
	}
	if m.hasClock() {
		for _, style := range []string{clockDots, clockASCII, clockText} {
			add("Clock: "+style, func(m model) (tea.Model, tea.Cmd) {
				m.cfg = maps.Clone(m.cfg)
				if m.cfg == nil {
					m.cfg = map[string]string{}
				}
				m.cfg[keyClockStyle] = style
				return m, nil
			})
		}
	}
	for _, name := range themeNames() {
		add("Theme: "+name, func(m model) (tea.Model, tea.Cmd) { return m.wearTheme(name), nil })
	}
	if configBool(m.cfg, "ui.screensaver", false) {
		add("Screensaver: start now", func(m model) (tea.Model, tea.Cmd) {
			m.idleAt = m.t - (240 * time.Minute).Seconds()
			m.saver = m.saverDue()
			return m, nil
		})
	}
	key("Account", "u")
	add("Sign out…", keyRun("u")) // the account box asks before it does
	key("Reload player", "R")
	add("Settings", model.editSettings)
	add("Reload settings", func(m model) (tea.Model, tea.Cmd) { return m.reloadSettings() })
	add("Check settings", model.checkSettings)
	add("Clear search history", model.askClearHistory)
	add("Restart amtui", model.restartApp)
	add("About amtui", func(m model) (tea.Model, tea.Cmd) {
		m.aboutOpen = true
		return m, nil
	})
	key("Help", "?")
	key("Quit", "q")
	for i := range out {
		out[i].state = m.stateOf(out[i].name)
	}
	return append(m.aliases(), out...)
}

// stateOf is how what an entry changes stands now, "" for nothing to say.
func (m model) stateOf(name string) string {
	onOff := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	mark := func(current bool) string {
		if current {
			return "✓"
		}
		return ""
	}
	switch name {
	case "Play / pause":
		if m.st.Playing {
			return "playing"
		}
		return "paused"
	case "Shuffle":
		return onOff(m.st.Shuffle)
	case "Repeat":
		return []string{"off", "one", "all"}[max(0, min(m.st.Repeat, 2))]
	case "Volume up", "Volume down", "Mute / unmute":
		switch {
		case m.sysOK && m.sysMuted:
			return "muted"
		case m.sysOK:
			return fmt.Sprintf("%d%%", m.sysLevel)
		}
		return fmt.Sprintf("%d%%", m.st.Volume)
	case "Sleep timer…":
		switch {
		case m.sleepSong != "":
			return "end of song"
		case !m.sleepAt.IsZero():
			return fmtTime(max(0, m.sleepAt.Sub(timeNow())))
		}
		return "off"
	case "Translation on / off":
		return onOff(!m.lyTransOff)
	case "Equalizer: on / off":
		return onOff(!m.eqOff)
	case "Karaoke":
		return onOff(m.kar.on)
	}
	head, rest, _ := strings.Cut(name, ": ")
	switch head {
	case "Theme":
		return mark(rest == m.themeName)
	case "Visualizer":
		return mark(rest == vizModeName(m.vizMode))
	case "Layout":
		return mark(rest == m.layoutName())
	case "Library":
		return mark(m.lib.open && rest == sectionNames[m.lib.sec])
	case "Clock":
		style := lowerSetting(m.cfg, keyClockStyle)
		return mark(rest == style || (style == "" && rest == clockDots))
	case "Equalizer":
		for i := range eqFreqs {
			if rest == eqBandName(i)+" up" || rest == eqBandName(i)+" down" {
				return fmt.Sprintf("%+d dB", m.eqGains[i])
			}
		}
		for _, p := range m.eqChoices() {
			if p.name == rest {
				return mark(!m.eqAuto && p.gains == m.eqGains)
			}
		}
	}
	return ""
}

// relevant is whether an entry is about what is going on right now.
func (m model) relevant(a paletteAction) bool {
	switch {
	case a.name == "Video size":
		return m.st.Now.Kind == videoKind
	case strings.HasPrefix(a.name, "Selected: "), strings.HasPrefix(a.name, "Queue: "):
		chosen, _ := m.selected()
		return chosen.ID != m.st.Now.ID
	case strings.HasSuffix(a.name, " this list"):
		return true
	}
	return false
}

// inOrder is whether the letters typed come in that order in the name.
func inOrder(name, letters string) bool {
	for _, r := range letters {
		i := strings.IndexRune(name, r)
		if i < 0 {
			return false
		}
		name = name[i+utf8.RuneLen(r):]
	}
	return true
}

// paletteMatches are the actions holding every word typed, in the name or as
// another word for it; then those that only hold them inside another word; and
// if there are none, those whose name has the letters in order.
func (m model) paletteMatches() []paletteAction {
	if a, _, ok := valueCommand(m.palette.query); ok {
		return []paletteAction{a}
	}
	words := strings.Fields(strings.ToLower(m.palette.query))
	all := m.paletteActions()
	if len(words) == 0 { // what fits the moment first
		slices.SortStableFunc(all, func(a, b paletteAction) int {
			first, second := m.relevant(a), m.relevant(b)
			switch {
			case first == second:
				return 0
			case first:
				return -1
			}
			return 1
		})
		return all
	}
	var named, inside, loose []paletteAction
	for _, a := range all {
		name := strings.ToLower(a.name)
		others := synonymsOf(name)
		text := strings.Join(others, " ")
		full, part, near := true, true, true
		for _, w := range words {
			sure := strings.Contains(name, w) || slices.Contains(others, w)
			full = full && sure
			part = part && (sure || strings.Contains(text, w))
			near = near && (sure || resembles(name, w))
		}
		switch {
		case full:
			named = append(named, a)
		case part:
			inside = append(inside, a)
		case near:
			loose = append(loose, a)
		}
	}
	if out := append(named, inside...); len(out) > 0 {
		return out
	}
	return loose
}

// resembles is whether a word typed is a short or misspelt form of a word of the
// name: its letters in order from the first one, or a slip or two from it.
func resembles(name, typed string) bool {
	w := []rune(typed)
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		n := []rune(word)
		if n[0] == w[0] && len(w) > 1 && inOrder(word, typed) {
			return true
		}
		if len(w) >= 4 && slips(w, n) <= 1+len(w)/8 {
			return true
		}
	}
	return false
}

// slips counts the letters to add, drop, change or swap to get from a to b.
func slips(a, b []rune) int {
	var two, one []int
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		two, one, row = one, row, make([]int, len(b)+1)
		row[0] = i
		for j := 1; j <= len(b); j++ {
			change := 1
			if a[i-1] == b[j-1] {
				change = 0
			}
			row[j] = min(one[j]+1, row[j-1]+1, one[j-1]+change)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				row[j] = min(row[j], two[j-2]+1)
			}
		}
	}
	return row[len(b)]
}

func (m model) runPalette(i int) (tea.Model, tea.Cmd) {
	found := m.paletteMatches()
	m.palette = nil
	if i < 0 || i >= len(found) {
		return m, nil
	}
	return found[i].run(m)
}

func (m model) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := *m.palette
	switch msg.Type {
	case tea.KeyCtrlC:
		return m.quit()
	case tea.KeyEsc:
		m.palette = nil
		return m, nil
	case tea.KeyEnter:
		return m.runPalette(p.sel)
	case tea.KeyUp:
		p.sel = max(0, p.sel-1)
	case tea.KeyDown:
		p.sel = max(0, min(p.sel+1, len(m.paletteMatches())-1))
	case tea.KeyCtrlU:
		p.query, p.sel = "", 0
	case tea.KeyBackspace:
		if r := []rune(p.query); len(r) > 0 {
			p.query, p.sel = string(r[:len(r)-1]), 0
		}
	case tea.KeyRunes, tea.KeySpace:
		p.query, p.sel = p.query+string(msg.Runes), 0
	}
	m.palette = &p
	return m, nil
}

const (
	paletteWidth = 44
	paletteRows  = 10
)

// paletteTyped is the end of the query, as much as the box has room for.
func (m model) paletteTyped() string {
	q := []rune(m.palette.query)
	for len(q) > 0 && lipgloss.Width(string(q)) > paletteWidth-4 {
		q = q[1:]
	}
	return string(q)
}

// paletteWindow is the first action shown: the selection stays on screen.
func (m model) paletteWindow() int { return max(0, m.palette.sel-paletteRows+1) }

func (m model) paletteBox() string {
	found := m.paletteMatches()
	lines := []string{colored(fgFaint, true, " COMMAND"), colored(accentHi, false, " : ") + colored(fgBright, false, m.paletteTyped())}
	for row := range paletteRows {
		i := m.paletteWindow() + row
		line := ""
		if i < len(found) {
			key := m.keys.show(found[i].key)
			state := ansi.Truncate(found[i].state, paletteWidth/2, "…")
			side := strings.TrimSpace(state + "  " + key)
			room := paletteWidth - 4
			if side != "" {
				room -= lipgloss.Width(side) + 1
			}
			name := ansi.Truncate(found[i].name, room, "…")
			gap := strings.Repeat(" ", max(0, paletteWidth-4-lipgloss.Width(name)-lipgloss.Width(side)))
			line = colored(fgDim, false, "   "+name) + gap + colored(fgFaint, false, side)
			if i == m.palette.sel {
				line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, name)+gap+colored(fgDim, false, side), paletteWidth))
			}
		}
		lines = append(lines, line)
	}
	for i := range lines {
		lines[i] = pad(lines[i], paletteWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// paletteMouse runs the action clicked; a click elsewhere closes the palette.
func (m model) paletteMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	p, n := *m.palette, len(m.paletteMatches())
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		p.sel = max(0, p.sel-1)
		m.palette = &p
	case tea.MouseButtonWheelDown:
		p.sel = max(0, min(p.sel+1, n-1))
		m.palette = &p
	case tea.MouseButtonLeft:
		x, y := dialogOrigin(m.w, m.h, m.paletteBox())
		// below the border, the heading and the typing
		row := msg.Y - y - 3
		if i := m.paletteWindow() + row; msg.X > x && msg.X <= x+paletteWidth && row >= 0 && row < paletteRows && i < n {
			return m.runPalette(i)
		}
		if msg.Y < y || msg.Y > y+paletteRows+3 || msg.X < x || msg.X > x+paletteWidth+1 {
			m.palette = nil
		}
	}
	return m, nil
}
