package main

// The list L opens: a layout is shown behind it while the cursor is on it, and
// kept only when taken.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// layoutPicker is the list: the row the cursor is on, and what to go back to.
type layoutPicker struct {
	sel, was, viz int
	library       bool // whether the library was up, to go back to
}

const layoutListWidth = 24

func (m model) openLayouts() model {
	if len(m.layouts) > 1 && !m.tooSmall() {
		i := m.layoutIndex()
		m.layoutPick = &layoutPicker{sel: i, was: i, viz: m.vizMode, library: m.lib.open}
		m.lib.open = false // layouts are the player tab's
	}
	return m
}

// preview shows layout i without keeping it.
func (m model) preview(i int) (model, tea.Cmd) {
	p := *m.layoutPick
	p.sel = i
	m.layoutPick = &p
	m.vizMode = p.viz
	m = m.useLayout(i)
	return m.listenForLayout()
}

// cancelLayouts puts back what was there before the list.
func (m model) cancelLayouts() (model, tea.Cmd) {
	p := *m.layoutPick
	m.layoutPick = nil
	m.lib.open = p.library
	m.vizMode = p.viz
	m = m.useLayout(p.was)
	m.vizMode = p.viz
	return m.listenForLayout()
}

func (m model) takeLayout(i int) (model, tea.Cmd) {
	m.vizMode = m.layoutPick.viz
	m.layoutPick = nil
	return m.showLayout(i)
}

func (m model) updateLayouts(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	sel, n := m.layoutPick.sel, len(m.layouts)
	raw := msg.String()
	if len(raw) == 1 && raw >= "1" && raw <= "9" && int(raw[0]-'1') < n {
		return m.takeLayout(int(raw[0] - '1'))
	}
	switch m.keys.pressed(raw) {
	case "ctrl+c":
		return m.quit()
	case "esc", "q":
		return m.cancelLayouts()
	case "up", "k":
		return m.preview(max(0, sel-1))
	case "down", "j":
		return m.preview(min(n-1, sel+1))
	case "L":
		return m.preview((sel + 1) % n)
	case "enter":
		return m.takeLayout(sel)
	}
	return m, nil
}

func (m model) layoutList() string {
	lines := []string{colored(fgFaint, true, " LAYOUTS")}
	p := m.layoutPick
	for i, l := range m.layouts {
		name := fmt.Sprintf("%d %s", i+1, l.name)
		if i > 8 {
			name = "  " + l.name
		}
		if i == p.was {
			name += " ✓"
		}
		line := colored(fgDim, false, "   "+name)
		if i == p.sel {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, name), layoutListWidth))
		}
		lines = append(lines, line)
	}
	for i := range lines {
		lines[i] = pad(lines[i], layoutListWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// layoutsMouse takes the layout clicked; a click elsewhere keeps the old one.
func (m model) layoutsMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	sel, n := m.layoutPick.sel, len(m.layouts)
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.preview(max(0, sel-1))
	case tea.MouseButtonWheelDown:
		return m.preview(min(n-1, sel+1))
	case tea.MouseButtonLeft:
		x, y := dialogOrigin(m.w, m.h, m.layoutList())
		// below the border and the heading
		if row := msg.Y - y - 2; msg.X > x && msg.X <= x+layoutListWidth && row >= 0 && row < n {
			return m.takeLayout(row)
		}
		return m.cancelLayouts()
	}
	return m, nil
}
