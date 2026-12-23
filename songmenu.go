package main

// The popup lists: m on a song, album or playlist, the playlists it can go to and the name of a
// new one, and t for the sleep timer.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

const (
	menuSong = iota
	menuPlaylists
	menuName // typing the name of a new playlist
	menuSleep
)

// What a row of the song menu does.
const (
	actNone = iota
	actAdd
	actFavorite
	actPlaylist
	actStation
	actRemoveFromPlaylist
	actRemove
	actDeletePlaylist
)

const (
	menuWidth = 36
	menuTop   = 4 // the first row, counted from the border
)

type popupMenu struct {
	kind     int
	song     engine.Track // or the album or playlist
	playlist string       // the open playlist the song was chosen in
	sel      int
	status   *engine.SongStatus // nil until it has been read
	own      bool               // the open playlist is the user's own
	list     *engine.ListStatus // of an album or playlist
	lists    []engine.Track     // the playlists, nil until read
	name     string
}

type (
	songStatusMsg struct {
		id     string
		status engine.SongStatus
		own    bool // of the playlist it was chosen in
		err    error
	}
	listStatusMsg struct {
		id     string
		status engine.ListStatus
		err    error
	}
	playlistsMsg struct {
		items []engine.Track
		err   error
	}
)

// selected is what the menu is about: the song, album or playlist under the
// cursor, else the playing song. playlist is the open one the song is in.
func (m model) selected() (t engine.Track, playlist string) {
	var l *libraryView
	switch {
	case m.focus != focusQueue:
	case m.pageHasKeys() && m.page.open:
		l = &m.page
	case m.pageHasKeys():
		if t, ok := m.artist.chosen(); ok {
			return t, ""
		}
	case m.lib.open:
		if m.lib.level != levelMenu {
			l = &m.lib
		}
	case m.selIdx < len(m.st.Queue):
		return m.st.Queue[m.selIdx], ""
	}
	if l == nil {
		return m.st.Now, ""
	}
	list, i := l.entries(), l.cursorAt()
	switch {
	case i >= 0 && i < len(list):
		t = list[i].Track
		if t.Kind == "song" && l.level == levelOpen && l.opened.Kind == "playlist" {
			playlist = l.opened.ID
		}
	case l.level == levelOpen:
		t = l.opened.Track // on Play and Shuffle
	}
	switch t.Kind {
	case "song", "album", "playlist":
		return t, playlist
	}
	return m.st.Now, ""
}

func (m model) openSongMenu() (model, tea.Cmd) {
	song, playlist := m.selected()
	if song.ID == "" {
		return m, nil
	}
	m.menu = &popupMenu{kind: menuSong, song: song, playlist: playlist}
	eng := m.eng
	if song.Kind == "album" || song.Kind == "playlist" {
		return m, func() tea.Msg {
			s, err := eng.ListStatus(song.Kind, song.ID)
			return listStatusMsg{song.ID, s, err}
		}
	}
	return m, func() tea.Msg {
		s, err := eng.SongStatus(song.ID)
		own := false
		if err == nil && strings.HasPrefix(playlist, "p.") {
			var p engine.ListStatus
			p, err = eng.ListStatus("playlist", playlist)
			own = p.Own
		}
		return songStatusMsg{id: song.ID, status: s, own: own, err: err}
	}
}

// entry is a row of the song menu.
type entry struct {
	label string
	act   int
}

// entries are the rows that apply to what the menu is about.
func (p popupMenu) entries(m model) []entry {
	if p.song.Kind == "album" || p.song.Kind == "playlist" {
		switch {
		case p.list == nil:
			return []entry{{m.spinner() + " loading…", actNone}}
		case p.list.Deletable && p.list.Own && p.song.Kind == "playlist":
			return []entry{{"Delete Playlist", actDeletePlaylist}}
		case p.list.Deletable:
			return []entry{{"Remove from Library", actRemove}}
		case p.list.LibraryID != "":
			return []entry{{"✓ In Library", actNone}}
		}
		return []entry{{"Not in Library", actNone}}
	}
	add, fav := "Add to Library", "★ Favorite"
	if p.status != nil && p.status.InLibrary {
		add = "✓ In Library"
	}
	if m.favs[p.song.ID] {
		fav = "Unfavorite"
	}
	out := []entry{{add, actAdd}, {fav, actFavorite}, {"Add to Playlist…", actPlaylist}, {"Start Station", actStation}}
	if p.status != nil && p.own && strings.HasPrefix(p.song.ID, "i.") {
		out = append(out, entry{"Remove from Playlist", actRemoveFromPlaylist})
	}
	if p.status != nil && p.status.LibraryID != "" {
		out = append(out, entry{"Remove from Library", actRemove})
	}
	return out
}

func (m *model) openSleepMenu() { m.menu = &popupMenu{kind: menuSleep} }

func (m *model) gotSongStatus(msg songStatusMsg) {
	// after a choice has been made, what was true before it is of no use
	if m.menu == nil || m.menu.song.ID != msg.id {
		return
	}
	if msg.err != nil {
		m.note, m.noteAt = msg.err.Error(), m.t
		return
	}
	m.setStar(msg.id, msg.status.Favorite)
	menu := *m.menu
	menu.status, menu.own = &msg.status, msg.own
	m.menu = &menu
}

func (m *model) gotListStatus(msg listStatusMsg) {
	if m.menu == nil || m.menu.song.ID != msg.id {
		return
	}
	if msg.err != nil {
		m.note, m.noteAt = msg.err.Error(), m.t
		m.menu = nil
		return
	}
	menu := *m.menu
	menu.list = &msg.status
	m.menu = &menu
}

func (m *model) gotPlaylists(msg playlistsMsg) {
	if msg.err != nil {
		m.note, m.noteAt = msg.err.Error(), m.t
	}
	if m.menu != nil && m.menu.kind == menuPlaylists {
		menu := *m.menu
		menu.lists = append([]engine.Track{}, msg.items...)
		m.menu = &menu
	}
}

func (p popupMenu) rows(m model) []string {
	switch p.kind {
	case menuSong:
		var out []string
		for _, e := range p.entries(m) {
			out = append(out, e.label)
		}
		return out
	case menuPlaylists:
		out := []string{"+ New Playlist"}
		if p.lists == nil {
			return append(out, m.spinner()+" loading…")
		}
		for _, t := range p.lists {
			out = append(out, t.Title)
		}
		return out
	case menuSleep:
		var out []string
		for _, c := range sleepChoices {
			out = append(out, c.label)
		}
		return out
	}
	return nil
}

// menuWindow is the rows on screen: a long list scrolls with the selection.
func (m model) menuWindow() (rows []string, start int) {
	rows = m.menu.rows(m)
	n := max(1, min(len(rows), m.h-8))
	start = max(0, min(m.menu.sel-n/2, len(rows)-n))
	return rows[start : start+n], start
}

func (m model) menuBox() string {
	p := m.menu
	title := p.song.Title
	if p.song.Artist != "" {
		title += " — " + p.song.Artist
	}
	switch p.kind {
	case menuPlaylists:
		title = "Add to Playlist"
	case menuName:
		title = "New Playlist"
	case menuSleep:
		title = "Sleep Timer"
	}
	lines := []string{"", " " + colored(fgBright, true, ansi.Truncate(title, menuWidth-2, "…")), ""}
	if p.kind == menuName {
		lines = append(lines, " "+colored(accentHi, false, "▸ ")+colored(fgBright, false, p.typed()))
	} else {
		rows, start := m.menuWindow()
		for i, label := range rows {
			label = ansi.Truncate(label, menuWidth-4, "…")
			line := colored(fgDim, false, "   "+label)
			if start+i == p.sel {
				line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, label), menuWidth))
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, "")
	for i := range lines {
		lines[i] = pad(lines[i], menuWidth)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// typed is the end of the name being typed, as much of it as fits.
func (p popupMenu) typed() string {
	r := []rune(p.name)
	for len(r) > 0 && width(string(r)) > menuWidth-5 {
		r = r[1:]
	}
	return string(r)
}

// menuCursor is where the terminal's cursor goes while a name is typed, for
// input methods.
func (m model) menuCursor() (on bool, x, y int) {
	if m.menu == nil || m.menu.kind != menuName || m.tooSmall() {
		return false, 0, 0
	}
	left, top := dialogOrigin(m.w, m.h, m.menuBox())
	// the border, then " ▸ " before the name
	return true, left + 1 + 3 + width(m.menu.typed()), top + menuTop
}

func (m model) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := *m.menu
	key := msg.String()
	if key == "ctrl+c" {
		return m.quit()
	}
	if key == "esc" {
		m.menu = nil
		return m, nil
	}
	if p.kind == menuName {
		switch {
		case key == "enter":
			return m.createPlaylist()
		case key == "backspace":
			if r := []rune(p.name); len(r) > 0 {
				p.name = string(r[:len(r)-1])
			}
		case msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace:
			p.name += string(msg.Runes)
		}
		m.menu = &p
		return m, nil
	}
	n := len(p.rows(m))
	switch key {
	case "up", "k":
		p.sel = max(0, p.sel-1)
	case "down", "j":
		p.sel = min(n-1, p.sel+1)
	case "m", "t":
		m.menu = nil
		return m, nil
	case "enter":
		return m.chooseRow()
	}
	m.menu = &p
	return m, nil
}

// act closes the menu and does something with the account, saying so.
func (m model) act(note string, do func() error) (model, tea.Cmd) {
	m.menu = nil
	return m, func() tea.Msg {
		if err := do(); err != nil {
			return scrobbleMsg(err.Error())
		}
		return scrobbleMsg(note) // a note that ends no loading
	}
}

func (m model) chooseRow() (tea.Model, tea.Cmd) {
	p, eng := *m.menu, m.eng
	song := p.song
	switch p.kind {
	case menuSleep:
		m.setSleep(sleepChoices[p.sel].minutes)
		m.menu = nil
	case menuPlaylists:
		switch {
		case p.sel == 0:
			p.kind, p.name = menuName, ""
			m.menu = &p
		case p.sel-1 < len(p.lists):
			list := p.lists[p.sel-1]
			m.note, m.noteAt = "adding to "+list.Title+"…", m.t
			return m.act("added to "+list.Title, func() error { return eng.AddToPlaylist(list.ID, song.ID) })
		}
	case menuSong:
		rows := p.entries(m)
		if p.sel >= len(rows) {
			return m, nil
		}
		switch rows[p.sel].act {
		case actRemoveFromPlaylist:
			return m.ask(deletion{kind: "song", id: song.ID, playlist: p.playlist, name: song.Title,
				before: "Remove “", after: "” from Playlist?"}), nil
		case actRemove:
			id := ""
			if p.list != nil {
				id = p.list.LibraryID
			} else if p.status != nil {
				id = p.status.LibraryID
			}
			kind := song.Kind
			if kind == "" {
				kind = "song"
			}
			return m.ask(deletion{kind: kind, id: id, shown: song.ID, name: song.Title,
				before: "Remove “", after: "” from Library?"}), nil
		case actDeletePlaylist:
			return m.ask(deletion{kind: "playlist", id: p.list.LibraryID, shown: song.ID, name: song.Title,
				before: "Delete Playlist “", after: "”?"}), nil
		case actAdd:
			if p.status != nil && p.status.InLibrary {
				return m, nil
			}
			return m.act("added to library: "+song.Title, func() error { return eng.AddToLibrary(song.ID) })
		case actFavorite:
			on := !m.favs[song.ID]
			m.setStar(song.ID, on)
			m.menu = nil
			// a refusal takes the star back
			return m, func() tea.Msg {
				if err := eng.SetFavorite(song.ID, on); err != nil {
					return favoriteFailedMsg{song.ID, on, err}
				}
				return nil
			}
		case actPlaylist:
			m.menu = &popupMenu{kind: menuPlaylists, song: song}
			return m, func() tea.Msg {
				items, err := eng.EditablePlaylists()
				return playlistsMsg{items, err}
			}
		case actStation:
			m.menu = nil
			m.note, m.noteAt = "opening…", m.t
			return m, func() tea.Msg {
				st, err := eng.SongStation(song.ID)
				return stationMsg{st, err}
			}
		}
	}
	return m, nil
}

type favoriteFailedMsg struct {
	id  string
	on  bool
	err error
}

func (m model) createPlaylist() (tea.Model, tea.Cmd) {
	name, song, eng := strings.TrimSpace(m.menu.name), m.menu.song.ID, m.eng
	if name == "" {
		return m, nil
	}
	m.note, m.noteAt = "creating "+name+"…", m.t
	return m.act("created "+name, func() error { return eng.CreatePlaylist(name, song) })
}

// menuMouse chooses the row clicked; a click elsewhere closes the menu.
func (m model) menuMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.updateMenu(tea.KeyMsg{Type: tea.KeyUp})
	case tea.MouseButtonWheelDown:
		return m.updateMenu(tea.KeyMsg{Type: tea.KeyDown})
	case tea.MouseButtonLeft:
		box := m.menuBox()
		left, top := dialogOrigin(m.w, m.h, box)
		if msg.X <= left || msg.X >= left+lipgloss.Width(box)-1 || msg.Y <= top || msg.Y >= top+lipgloss.Height(box)-1 {
			m.menu = nil
			return m, nil
		}
		if m.menu.kind == menuName {
			return m, nil
		}
		rows, start := m.menuWindow()
		if row := msg.Y - top - menuTop; row >= 0 && row < len(rows) {
			p := *m.menu
			p.sel = start + row
			m.menu = &p
			return m.chooseRow()
		}
	}
	return m, nil
}
