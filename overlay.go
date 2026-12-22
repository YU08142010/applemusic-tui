package main

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/engine"
)

var tabNames = [4]string{"RECENT", "SONGS", "ALBUMS", "PLAYLISTS"}

func (m model) curList() []engine.Track {
	switch m.sTab {
	case 1:
		return m.sRes.Songs
	case 2:
		return m.sRes.Albums
	case 3:
		return m.sRes.Playlists
	}
	return m.sRes.Recent
}

// searchCmd and libraryCmd number their requests: they run side by side, and
// the answer to an earlier one can come last.
func (m *model) searchCmd() tea.Cmd {
	m.sSeq++
	eng, term, seq := m.eng, m.sQuery, m.sSeq
	return func() tea.Msg {
		res, err := eng.Search(term)
		return searchMsg{res: res, err: err, seq: seq}
	}
}

func (m *model) libraryCmd() tea.Cmd {
	m.sSeq++
	eng, seq := m.eng, m.sSeq
	return func() tea.Msg {
		res, err := eng.Library()
		return searchMsg{res: res, err: err, keepInput: true, seq: seq}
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
			if strings.TrimSpace(m.sQuery) != "" {
				m.sBusy = true
				cmd := m.searchCmd()
				return m, cmd
			}
			m.sBusy = true // empty query = reload library
			cmd := m.libraryCmd()
			return m, cmd
		} else {
			return m.playResult(m.sSel)
		}
	case "tab":
		m.sTab, m.sSel = (m.sTab+1)%4, 0
	case "/":
		if m.sInput {
			m.sQuery += "/"
		}
		m.sInput = true
	case "backspace":
		m.sInput = true
		if len(m.sQuery) > 0 {
			r := []rune(m.sQuery)
			m.sQuery = string(r[:len(r)-1])
		}
	case "up":
		if m.sInput {
			m.sInput = false // arrow dives from input into the list
		} else {
			m.sSel = max(m.sSel-1, 0)
		}
	case "down":
		if m.sInput {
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
	case "a", "A":
		if !m.sInput {
			if m.sSel < len(list) {
				kind, id := list[m.sSel].Kind, list[m.sSel].ID
				f := eng.QueueLater
				m.note, m.noteAt = "added to queue: "+list[m.sSel].Title, m.t
				if msg.String() == "A" {
					f = eng.QueueNext
					m.note = "playing next: " + list[m.sSel].Title
				}
				return m, doCmd(func() error { return f(kind, id) })
			}
		} else {
			m.sQuery += msg.String()
		}
	default:
		if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
			m.sInput = true               // typing anywhere returns focus to the input
			m.sQuery += string(msg.Runes) // a space arrives as a rune too
		}
	}
	return m, nil
}

// searchRows is how many results fit under the box without covering the
// transport.
func (m model) searchRows() int { return max(1, min(12, m.h-13)) }

// searchStart is the first result shown: the list scrolls with the selection.
func (m model) searchStart() int {
	if m.sInput {
		return 0
	}
	return max(0, min(m.sSel-m.searchRows()+1, len(m.curList())-m.searchRows()))
}

// Rows of the dropdown, counted from its border, for the mouse.
const (
	dropTabsRow    = 1
	dropResultsRow = 3
	dropTabSep     = "  ·  "
)

// searchDropdown is the panel under the search box: categories, results, hint.
func (m model) searchDropdown() string {
	iw := m.searchWidth() - 2

	pink := lipgloss.NewStyle().Foreground(accentHi)
	dim := lipgloss.NewStyle().Foreground(fgDim)
	faint := lipgloss.NewStyle().Foreground(fgFaint)

	var tabs []string
	for i, name := range tabNames {
		st := faint
		if i == m.sTab {
			st = pink.Bold(true)
		}
		tabs = append(tabs, st.Render(name))
	}
	lines := []string{" " + strings.Join(tabs, faint.Render(dropTabSep)), ""}

	list := m.curList()
	switch {
	case m.sBusy:
		lines = append(lines, dim.Render(" searching…"))
	case len(list) == 0 && strings.TrimSpace(m.sQuery) != "":
		lines = append(lines, faint.Render(" no results — enter to search"))
	case len(list) == 0:
		lines = append(lines, faint.Render(" type to search the catalog"))
	default:
		start := m.searchStart()
		for i := start; i < min(start+m.searchRows(), len(list)); i++ {
			tr := list[i]
			line := dim.Render(" "+tr.Title) + faint.Render(" — "+tr.Artist)
			if tr.Duration > 0 {
				line += faint.Render("  " + fmtTime(tr.Duration))
			}
			if !m.sInput && i == m.sSel {
				line = lipgloss.NewStyle().Background(selBg).Render(pad(pink.Render(" ")+line, iw))
			}
			lines = append(lines, line)
		}
	}
	hint := faint.Render(" ↵ play · ↑↓ · a queue · A next · tab · esc")
	if m.note != "" {
		hint = dim.Render(" " + m.note)
	}
	lines = append(lines, "", hint)
	for i := range lines {
		lines[i] = pad(lines[i], iw)
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// playResult replaces the queue with the chosen result and closes the search.
func (m model) playResult(i int) (tea.Model, tea.Cmd) {
	list := m.curList()
	if i < 0 || i >= len(list) {
		return m, nil
	}
	if m.audioInitializing() {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	eng := m.eng
	kind, id, title := list[i].Kind, list[i].ID, list[i].Title
	m.searchOpen = false
	m.loading, m.loadSnap, m.loadStart = title, snap(m.st), m.t
	m.loadHideQueue = true // the whole queue is being replaced
	m.beginAudioInitialization()
	return m, doCmd(func() error { return eng.Play(kind, id) })
}

// searchMouse handles the pointer while the dropdown is open.
func (m model) searchMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	x := msg.X - lipgloss.Width(m.playerTab()) - 1 // inside the border
	row := msg.Y - tabBarH
	height := lipgloss.Height(m.searchDropdown())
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
	case tea.MouseButtonLeft:
		switch {
		case !inside:
			m.searchOpen = false
		case row == dropTabsRow:
			at := 1
			for i, name := range tabNames {
				if x >= at && x < at+len(name) {
					m.sTab, m.sSel = i, 0
				}
				at += len(name) + lipgloss.Width(dropTabSep)
			}
		case row >= dropResultsRow && !m.sBusy:
			i := m.searchStart() + row - dropResultsRow
			if i < m.searchStart()+m.searchRows() {
				return m.playResult(i)
			}
		}
	}
	return m, nil
}
