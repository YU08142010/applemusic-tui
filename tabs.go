package main

// The top bar: the Player and Library tabs and a search box whose results drop down over the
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
	tabLibrary
	tabSearch
)

const searchPlaceholder = "/ Artists, Songs, Lyrics, and More"

// tabBox draws one bordered box of the bar, accented while it is selected.
func (m model) tabBox(body string, selected bool, padding int) string {
	border := borderDim
	if selected {
		border = m.pulsedAccent()
	}
	gap := strings.Repeat(" ", padding)
	body = gap + body + gap
	return box(body, width(body), 0, border)
}

func (m model) playerTab() string  { return m.screenTab("1 Player", !m.lib.open) }
func (m model) libraryTab() string { return m.screenTab("2 Library", m.lib.open) }

// screenTab is lit when its screen is shown and the search box is not selected.
func (m model) screenTab(name string, shown bool) string {
	lit := shown && !m.searchOpen
	fg := fgDim
	if lit {
		fg = accentHi
	}
	return m.tabBox(colored(fg, lit, name), lit, 2)
}

// tabsWidth is where the search box starts.
func (m model) tabsWidth() int {
	return lipgloss.Width(m.playerTab()) + lipgloss.Width(m.libraryTab())
}

// searchWidth is the outer width of the search box, which its dropdown shares.
func (m model) searchWidth() int {
	return m.w - m.tabsWidth()
}

func (m model) searchBox() string {
	inner := m.searchWidth() - 4 // border and padding
	var text string
	switch {
	case m.searchOpen && m.sInput:
		// The terminal's own cursor marks the end, see ime.go.
		text = lipgloss.NewStyle().Foreground(accentHi).Render("/ ") +
			lipgloss.NewStyle().Foreground(fgBright).Render(m.typedQuery())
	case m.sQuery != "":
		text = colored(fgDim, false, "/ "+m.sQuery)
	default:
		text = colored(fgFaint, false, searchPlaceholder)
	}
	return m.tabBox(pad(text, inner), m.searchOpen, 1)
}

func (m model) tabBar() string {
	return beside(beside(m.playerTab(), m.libraryTab()), m.searchBox())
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
	case x < m.tabsWidth():
		return tabLibrary
	case x < m.tabsWidth()+m.searchWidth():
		return tabSearch
	}
	return tabNone
}

// openSearch selects the search box. With nothing typed yet the dropdown lists
// what was chosen before.
func (m model) openSearch() (model, tea.Cmd) {
	m.searchOpen, m.sInput, m.sSug = true, true, -1
	if strings.TrimSpace(m.sQuery) == "" {
		m.history, m.sSel = loadHistory(), 0
	}
	return m, nil
}
