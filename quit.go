package main

// The question asked before q closes the player.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	quitYes = iota
	quitNo
)

var quitButtons = [2]string{"  Quit  ", " Cancel "}

// quit shuts everything down and ends the program.
func (m model) quit() (model, tea.Cmd) {
	m.closeVisualizerAsync()
	m.mpris.Close()
	if m.eng != nil {
		m.eng.Close()
	}
	return m, tea.Quit
}

func (m model) updateQuit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "ctrl+c":
		return m.quit()
	case "n", "esc":
		m.quitOpen = false
	case "enter":
		if m.quitSel == quitYes {
			return m.quit()
		}
		m.quitOpen = false
	case "left", "right", "tab", "h", "l":
		m.quitSel = 1 - m.quitSel
	}
	return m, nil
}

// Rows and columns inside the dialog, counted from its border, for the mouse.
const (
	quitButtonRow = 5
	quitGap       = 4
	quitWidth     = 44
)

// quitButtonX is the column the first button starts at.
func quitButtonX() int {
	return 1 + (quitWidth-lipgloss.Width(quitButtons[0])-quitGap-lipgloss.Width(quitButtons[1]))/2
}

func (m model) quitDialog() string {
	center := lipgloss.NewStyle().Width(quitWidth).Align(lipgloss.Center)
	var buttons [2]string
	for i, label := range quitButtons {
		st := lipgloss.NewStyle().Foreground(fgDim).Background(selBg)
		if i == m.quitSel {
			st = lipgloss.NewStyle().Foreground(fgBright).Background(accent).Bold(true)
		}
		buttons[i] = st.Render(label)
	}
	lines := []string{
		"",
		center.Bold(true).Foreground(fgBright).Render("Quit amtui?"),
		center.Foreground(fgDim).Render("Music will stop playing."),
		"",
		strings.Repeat(" ", quitButtonX()-1) + buttons[0] + strings.Repeat(" ", quitGap) + buttons[1],
		"",
		center.Foreground(fgFaint).Render("y quit · n cancel · ←→ and ↵ to choose"),
	}
	for i := range lines {
		lines[i] = pad(lines[i], quitWidth)
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// quitOrigin is the screen cell of the dialog's top left corner.
func (m model) quitOrigin() (x, y int) {
	d := m.quitDialog()
	return (m.w - lipgloss.Width(d)) / 2, (m.h - lipgloss.Height(d)) / 2
}

func (m model) clickQuit(x, y int) (tea.Model, tea.Cmd) {
	left, top := m.quitOrigin()
	if y != top+quitButtonRow {
		return m, nil
	}
	at := left + quitButtonX()
	for i, label := range quitButtons {
		w := lipgloss.Width(label)
		if x >= at && x < at+w {
			if i == quitYes {
				return m.quit()
			}
			m.quitOpen = false
		}
		at += w + quitGap
	}
	return m, nil
}
