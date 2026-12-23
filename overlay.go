package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

var kindNames = map[string]string{"artist": "Artist", "song": "Song", "album": "Album", "playlist": "Playlist"}

// curList is what the dropdown lists: the history while the box is empty, the
// search results once something is typed.
func (m model) curList() []engine.Track {
	if strings.TrimSpace(m.sQuery) == "" {
		return m.history
	}
	return m.sRes
}

// searchCmd numbers its requests: they run side by side, and the answer to an
// earlier one can come last.
func (m *model) searchCmd() tea.Cmd {
	m.sSeq++
	eng, term, seq := m.eng, m.sQuery, m.sSeq
	return func() tea.Msg {
		res, err := eng.Search(term)
		return searchMsg{res: res, err: err, seq: seq}
	}
}

func (m model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	eng := m.eng
	list := m.curList()
	switch msg.String() {
	case "esc", "ctrl+c":
		m.searchOpen = false
	case "enter":
		if m.sInput {
			if m.sSug >= 0 && m.sSug < len(m.suggestions()) {
				return m.useSuggestion(m.sSug)
			}
			if strings.TrimSpace(m.sQuery) != "" {
				m.sBusy, m.sSugDone = true, m.sQuery
				cmd := m.searchCmd()
				return m, cmd
			}
		} else {
			return m.playResult(m.sSel)
		}
	case "/":
		if m.sInput {
			m.sQuery += "/"
		}
		m.sInput = true
	case "backspace":
		m.sInput, m.sSel = true, 0
		if len(m.sQuery) > 0 {
			r := []rune(m.sQuery)
			m.sQuery = string(r[:len(r)-1])
		}
	case "up":
		if m.sInput && m.sSug >= 0 {
			m.sSug--
		} else if !m.sInput && m.sSel == 0 && len(m.suggestions()) > 0 {
			m.sInput, m.sSug = true, len(m.suggestions())-1
		} else if m.sInput {
			m.sInput = false // arrow dives from input into the list
			m.sSel = max(0, min(m.sSel, len(list)-1))
		} else {
			m.sSel = max(m.sSel-1, 0)
		}
	case "down":
		// the suggestions stand between the box and the results
		if n := len(m.suggestions()); m.sInput && n > 0 && m.sSug < n-1 {
			m.sSug++
		} else if m.sInput && n > 0 && len(list) == 0 {
			break
		} else if m.sInput {
			m.sSug = -1
			m.sInput, m.sSel = false, 0
		} else {
			m.sSel = min(m.sSel+1, max(0, len(list)-1))
		}
	case "k":
		if m.sInput {
			m.sQuery += "k"
		} else {
			m.sSel = max(m.sSel-1, 0)
		}
	case "j":
		if m.sInput {
			m.sQuery += "j"
		} else {
			m.sSel = min(m.sSel+1, max(0, len(list)-1))
		}
	case "m":
		if !m.sInput {
			return m.openSongMenu()
		}
		m.sInput = true
		m.sQuery += "m"
	case "a", "A":
		if !m.sInput {
			if m.sSel < len(list) && list[m.sSel].Kind != "artist" {
				return m.addToQueue(msg.String() == "a", list[m.sSel], nil, eng.CatalogTracks)
			}
		} else {
			m.sQuery += msg.String()
		}
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			m.sInput, m.sSel = true, 0    // typing anywhere returns focus to the input
			m.sQuery += string(msg.Runes) // a space arrives as a rune too
		}
	}
	return m, nil
}

// searchRows is how many results fit under the box without covering the
// transport.
func (m model) searchRows() int { return max(1, min(14, m.h-11)-m.sugRows()) }

// searchStart is the first result shown: the list scrolls with the selection.
func (m model) searchStart() int {
	if m.sInput {
		return 0
	}
	return max(0, min(m.sSel-m.searchRows()+1, len(m.curList())-m.searchRows()))
}

// The row of the first result, counted from the dropdown's border.
const dropResultsRow = 1

// searchDropdown is the panel under the search box: results and hint. With
// nothing typed and no history there is no panel.
func (m model) searchDropdown() string {
	empty := strings.TrimSpace(m.sQuery) == ""
	if empty && len(m.history) == 0 {
		return ""
	}
	iw := m.searchWidth() - 2

	pink := lipgloss.NewStyle().Foreground(accentHi)
	dim := lipgloss.NewStyle().Foreground(fgDim)
	faint := lipgloss.NewStyle().Foreground(fgFaint)

	var lines []string
	list := m.curList()
	for i, term := range m.suggestions() {
		line := dim.Render("  " + ansi.Truncate(term, iw-2, "…"))
		if m.sInput && i == m.sSug {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(pink.Render("▸ ")+colored(fgBright, false, ansi.Truncate(term, iw-2, "…")), iw))
		}
		lines = append(lines, line)
	}
	if len(lines) > 0 {
		lines = append(lines, colored(borderDim, false, " "+strings.Repeat("─", max(0, iw-2))))
	}
	switch {
	case m.sBusy && !empty:
		lines = append(lines, dim.Render(" searching…"))
	case len(list) == 0 && len(lines) > 0:
	case len(list) == 0:
		lines = append(lines, faint.Render(" no results — enter to search"))
	default:
		start := m.searchStart()
		for i := start; i < min(start+m.searchRows(), len(list)); i++ {
			tr := list[i]
			kind := fmt.Sprintf(" %-10s", kindNames[tr.Kind])
			by, dur := "", ""
			if tr.Artist != "" && tr.Kind != "artist" {
				by = " — " + tr.Artist
			}
			if tr.Duration > 0 {
				dur = "  " + fmtTime(tr.Duration)
			}
			// one cell is kept for the mark of the chosen row
			selected := !m.sInput && i == m.sSel
			title, mark, by, end := m.rowName("search", fmt.Sprint(i, tr.ID), selected,
				tr.Title, by, m.marks(tr.ID, tr.Explicit), iw-1-width(kind)-width(dur))
			line := faint.Render(kind) + dim.Render(title) + mark + faint.Render(by) + end + faint.Render(dur)
			if selected {
				line = lipgloss.NewStyle().Background(selBg).Render(pad(pink.Render(" ")+line, iw))
			} else {
				line = " " + line
			}
			lines = append(lines, line)
		}
	}
	hint := faint.Render(" ↵ open · ↑↓ · m menu · a queue · A next · esc")
	if m.note != "" {
		hint = dim.Render(" " + m.note)
	}
	lines = append(lines, "", hint)
	for i := range lines {
		lines[i] = pad(lines[i], iw)
	}
	return lipgloss.NewStyle().
		Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// playResult acts on the chosen result and closes the search: a song plays, an
// album or playlist opens on the right, an artist opens their page.
func (m model) playResult(i int) (tea.Model, tea.Cmd) {
	list := m.curList()
	if i < 0 || i >= len(list) {
		return m, nil
	}
	r := list[i]
	if r.Kind == "song" && m.audioInitializing() {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	remember(r)
	m.history = loadHistory()
	m.searchOpen, m.sSel = false, 0
	switch r.Kind {
	case "artist":
		return m.openArtist(r.ID)
	case "album", "playlist":
		m.artist = nil
		return m.openPage(r)
	}
	return m.replaceQueue(func(m model) (tea.Model, tea.Cmd) {
		eng := m.eng
		m.loading, m.loadSnap, m.loadStart = r.Title, snap(m.st), m.t
		m.loadHideQueue = true // the whole queue is being replaced
		m.source = ""
		m.beginAudioInitialization()
		return m, doCmd(func() error { return eng.Play(r.Kind, r.ID) })
	})
}

// searchMouse handles the pointer while the dropdown is open.
func (m model) searchMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	x := msg.X - m.tabsWidth() - 1 // inside the border
	row := msg.Y - tabBarH
	sug := m.sugRows() // the results start below the suggestions
	height := 0
	if drop := m.searchDropdown(); drop != "" {
		height = lipgloss.Height(drop)
	}
	inside := x >= 0 && x < m.searchWidth()-2 && row >= 0 && row < height

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inside {
			m.sInput, m.sSel = false, max(m.sSel-1, 0)
		}
	case tea.MouseButtonWheelDown:
		if inside {
			m.sInput, m.sSel = false, min(m.sSel+1, max(0, len(m.curList())-1))
		}
	case tea.MouseButtonRight:
		i := m.searchStart() + row - dropResultsRow - sug
		if inside && row >= dropResultsRow+sug && !m.sBusy && i < m.searchStart()+m.searchRows() && i < len(m.curList()) {
			m.sInput, m.sSel = false, i
			return m.openSongMenu()
		}
	case tea.MouseButtonLeft:
		switch {
		case !inside:
			m.searchOpen = false
		case row >= dropResultsRow && row < dropResultsRow+sug-1:
			return m.useSuggestion(row - dropResultsRow)
		case row >= dropResultsRow+sug && !m.sBusy:
			i := m.searchStart() + row - dropResultsRow - sug
			if i < m.searchStart()+m.searchRows() {
				return m.playResult(i)
			}
		}
	}
	return m, nil
}
