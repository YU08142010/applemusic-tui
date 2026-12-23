package main

// The box that lists the mistakes in config.toml, shown at start.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	configDialogWidth = 56
	configOK          = "  OK  "
)

// configDialogOpen is false on a screen too small to show anything, where the
// keys have to keep working.
func (m model) configDialogOpen() bool { return len(m.mistakes) > 0 && m.form == nil && !m.tooSmall() }

func (m model) updateConfigDialog(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", "esc":
		m.mistakes = nil
	}
	return m, nil
}

func (m model) configDialog() string {
	center := lipgloss.NewStyle().Width(configDialogWidth).Align(lipgloss.Center)
	// Borders, the heading above and the button below take 9 rows, and each
	// mistake 3; a line is kept to say how many did not fit.
	shown := len(m.mistakes)
	if shown*3+9 > m.h {
		shown = max(1, (m.h-11)/3)
	}
	lines := []string{
		"",
		center.Bold(true).Foreground(fgBright).Render("Config error"),
		center.Foreground(fgFaint).Render("~/.config/amtui/config.toml"),
		"",
	}
	for _, c := range m.mistakes[:shown] {
		number := colored(fgDim, false, fmt.Sprintf("   line %-4d ", c.line))
		indent := strings.Repeat(" ", width(number))
		room := configDialogWidth - width(number) - 1
		lines = append(lines,
			number+colored(fgBright, false, ansi.Truncate(c.text, room, "…")),
			indent+colored(fgDim, false, ansi.Truncate(c.problem, room, "…")),
			"")
	}
	if more := len(m.mistakes) - shown; more > 0 {
		lines = append(lines, center.Foreground(fgDim).Render(fmt.Sprintf("+%d more", more)), "")
	}
	button := lipgloss.NewStyle().Foreground(fgBright).Background(accent).Bold(true).Render(configOK)
	lines = append(lines, strings.Repeat(" ", (configDialogWidth-len(configOK))/2)+button, "")
	for i := range lines {
		lines[i] = pad(lines[i], configDialogWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// configDialogOrigin is the screen cell of the box's top left corner.
func (m model) configDialogOrigin() (x, y int) {
	d := m.configDialog()
	return (m.w - lipgloss.Width(d)) / 2, (m.h - lipgloss.Height(d)) / 2
}

func (m model) clickConfigDialog(x, y int) (tea.Model, tea.Cmd) {
	left, top := m.configDialogOrigin()
	// the button is the third row from the bottom: blank line and border follow
	row := top + lipgloss.Height(m.configDialog()) - 3
	at := left + 1 + (configDialogWidth-len(configOK))/2
	if y == row && x >= at && x < at+len(configOK) {
		m.mistakes = nil
	}
	return m, nil
}
