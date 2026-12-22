package main

// The top bar: a Player tab and a search box whose results drop down over the
// player, the way a web site's search field does.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// tabBarH is the rows the top bar takes off the screen.
const tabBarH = 3

const (
	tabNone = iota
	tabPlayer
	tabSearch
)

const searchPlaceholder = "/ Search songs, albums, playlists"

// tabBox draws one bordered box of the bar, accented while it is selected.
func (m model) tabBox(body string, selected bool, padding int) string {
	border := borderDim
	if selected {
		border = m.pulsedAccent()
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(0, padding).Render(body)
}

func (m model) playerTab() string {
	label := lipgloss.NewStyle().Foreground(fgDim)
	if !m.searchOpen {
		label = lipgloss.NewStyle().Foreground(accentHi).Bold(true)
	}
	return m.tabBox(label.Render("Player"), !m.searchOpen, 2)
}

// searchWidth is the outer width of the search box, which its dropdown shares.
func (m model) searchWidth() int {
	return m.w - lipgloss.Width(m.playerTab())
}

func (m model) searchBox() string {
	inner := m.searchWidth() - 4 // border and padding
	var text string
	switch {
	case m.searchOpen && m.sInput:
		// Keep the end of a long query in view, where the typing happens.
		q := []rune(m.sQuery)
		for len(q) > 0 && lipgloss.Width(string(q)) > inner-3 {
			q = q[1:]
		}
		text = lipgloss.NewStyle().Foreground(accentHi).Render("/ ") +
			lipgloss.NewStyle().Foreground(fgBright).Render(string(q)) +
			lipgloss.NewStyle().Foreground(accentHi).Render("▊")
	case m.sQuery != "":
		text = lipgloss.NewStyle().Foreground(fgDim).Render("/ " + m.sQuery)
	default:
		text = lipgloss.NewStyle().Foreground(fgFaint).Render(searchPlaceholder)
	}
	return m.tabBox(pad(text, inner), m.searchOpen, 1)
}

func (m model) tabBar() string {
	return lipgloss.JoinHorizontal(lipgloss.Top, m.playerTab(), m.searchBox())
}

// tabAt is the box of the bar drawn at a screen cell.
func (m model) tabAt(x, y int) int {
	if x < 0 || y < 0 || y >= tabBarH {
		return tabNone
	}
	player := lipgloss.Width(m.playerTab())
	switch {
	case x < player:
		return tabPlayer
	case x < player+m.searchWidth():
		return tabSearch
	}
	return tabNone
}

// openSearch selects the search box. With nothing typed yet the dropdown opens
// on recently played, which a library load fills.
func (m model) openSearch() (model, tea.Cmd) {
	m.searchOpen, m.sInput = true, true
	if strings.TrimSpace(m.sQuery) == "" {
		m.sBusy, m.sTab, m.sSel = true, 0, 0
		return m, m.libraryCmd()
	}
	return m, nil
}
