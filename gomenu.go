package main

// g on a song: its album or its artist, opened on the right as from a search.

import (
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

var goChoices = [2]string{"Go to Album", "Go to Artist"}

const (
	goMenuWidth = 36
	goMenuRow   = 4 // the first choice, counted from the border
)

type goMenu struct {
	song engine.Track
	sel  int // 0 the album, 1 the artist
}

type songLinksMsg struct {
	links  engine.SongLinks
	artist bool
	err    error
}

// openGoMenu takes the song under the cursor on the queue, else the playing one.
func (m model) openGoMenu() (model, tea.Cmd) {
	song := m.st.Now
	if !m.lib.open && !m.pageHasKeys() && m.focus == focusQueue && m.selIdx < len(m.st.Queue) {
		song = m.st.Queue[m.selIdx]
	}
	if song.ID != "" {
		m.goMenu = &goMenu{song: song}
	}
	return m, nil
}

func (m model) goMenuBox() string {
	lines := []string{
		" " + colored(fgBright, true, ansi.Truncate(m.goMenu.song.Title+" — "+m.goMenu.song.Artist, goMenuWidth-2, "…")),
		"",
	}
	for i, label := range goChoices {
		line := colored(fgDim, false, "   "+label)
		if i == m.goMenu.sel {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, label), goMenuWidth))
		}
		lines = append(lines, line)
	}
	lines = append(lines, "")
	lines = append([]string{""}, lines...)
	for i := range lines {
		lines[i] = pad(lines[i], goMenuWidth)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// follow closes the menu and reads where the chosen place is.
func (m model) follow() (model, tea.Cmd) {
	eng, id, artist := m.eng, m.goMenu.song.ID, m.goMenu.sel == 1
	m.goMenu = nil
	m.note, m.noteAt = "opening…", m.t
	return m, func() tea.Msg {
		links, err := eng.SongLinks(id)
		return songLinksMsg{links, artist, err}
	}
}

func (m model) gotSongLinks(msg songLinksMsg) (model, tea.Cmd) {
	err := msg.err
	switch {
	case err != nil:
	case msg.artist && msg.links.ArtistID == "":
		err = errors.New("no artist listed for this song")
	case !msg.artist && msg.links.Album.ID == "":
		err = errors.New("no album listed for this song")
	}
	if err != nil {
		m.note, m.noteAt = err.Error(), m.t
		return m, nil
	}
	m.note, m.eqOpen, m.searchOpen = "", false, false
	if msg.artist {
		return m.openArtist(msg.links.ArtistID)
	}
	m.artist = nil
	return m.openPage(msg.links.Album)
}

func (m model) updateGoMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc", "g":
		m.goMenu = nil
	case "enter":
		return m.follow()
	case "up", "k", "down", "j", "tab":
		g := *m.goMenu
		g.sel = 1 - g.sel
		m.goMenu = &g
	}
	return m, nil
}

// clickGoMenu chooses the row clicked; a click elsewhere closes the menu.
func (m model) clickGoMenu(x, y int) (tea.Model, tea.Cmd) {
	box := m.goMenuBox()
	left, top := dialogOrigin(m.w, m.h, box)
	row := y - top - goMenuRow
	if x > left && x < left+lipgloss.Width(box)-1 && row >= 0 && row < len(goChoices) {
		g := *m.goMenu
		g.sel = row
		m.goMenu = &g
		return m.follow()
	}
	m.goMenu = nil
	return m, nil
}
