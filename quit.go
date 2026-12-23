package main

// The questions asked before something is lost: before q closes the player, and
// before songs chosen to play next are dropped.

import (
	"os"
	"strings"
	"time"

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
	m.shutdown()
	return m, tea.Quit
}

// shutdown saves what is kept and closes what was opened, once.
func (m *model) shutdown() {
	if m.closed {
		return
	}
	m.closed = true
	m.saveStats()
	m.saveResume()
	m.closeVisualizerAsync()
	m.mpris.Close()
	if m.eng != nil {
		m.eng.Close()
	} else if m.closing != nil {
		select {
		case <-m.closing:
		case <-time.After(25 * time.Second):
		}
	}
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

// Rows and columns inside a dialog, counted from its border, for the mouse.
const (
	dialogButtonRow = 4
	dialogGap       = 4
	dialogWidth     = 44
)

// dialogButtonX is the column the first button starts at.
func dialogButtonX(labels [2]string) int {
	return 1 + (dialogWidth-lipgloss.Width(labels[0])-dialogGap-lipgloss.Width(labels[1]))/2
}

// dialog is a question with two buttons under it, sel the chosen one.
func dialog(question string, labels [2]string, sel int) string {
	center := lipgloss.NewStyle().Width(dialogWidth).Align(lipgloss.Center)
	var buttons [2]string
	for i, label := range labels {
		st := lipgloss.NewStyle().Foreground(fgDim).Background(selBg)
		if i == sel {
			st = lipgloss.NewStyle().Foreground(fgBright).Background(accent).Bold(true)
		}
		buttons[i] = st.Render(label)
	}
	lines := []string{
		"",
		center.Bold(true).Foreground(fgBright).Render(question),
		"",
		strings.Repeat(" ", dialogButtonX(labels)-1) + buttons[0] + strings.Repeat(" ", dialogGap) + buttons[1],
		"",
	}
	for i := range lines {
		lines[i] = pad(lines[i], dialogWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// dialogOrigin is the screen cell of a dialog's top left corner.
func dialogOrigin(w, h int, box string) (x, y int) {
	return (w - lipgloss.Width(box)) / 2, (h - lipgloss.Height(box)) / 2
}

// dialogButtonAt is the button under the pointer, -1 for none.
func dialogButtonAt(x, y, w, h int, box string, labels [2]string) int {
	left, top := dialogOrigin(w, h, box)
	if y != top+dialogButtonRow {
		return -1
	}
	at := left + dialogButtonX(labels)
	for i, label := range labels {
		width := lipgloss.Width(label)
		if x >= at && x < at+width {
			return i
		}
		at += width + dialogGap
	}
	return -1
}

func (m model) quitDialog() string { return dialog("Quit amtui?", quitButtons, m.quitSel) }

// quitOrigin is the screen cell of the quit dialog's top left corner.
func (m model) quitOrigin() (x, y int) { return dialogOrigin(m.w, m.h, m.quitDialog()) }

func (m model) clickQuit(x, y int) (tea.Model, tea.Cmd) {
	switch dialogButtonAt(x, y, m.w, m.h, m.quitDialog(), quitButtons) {
	case quitYes:
		return m.quit()
	case quitNo:
		m.quitOpen = false
	}
	return m, nil
}

// endOnSignal has the first signal end amtui as q does. The signals are then
// left to their defaults, so that another one ends a quit that hangs.
func endOnSignal(signals <-chan os.Signal, stop, send func()) {
	for {
		s, ok := <-signals
		// an editor's Ctrl+C is not for amtui
		if !ok || s != os.Interrupt || !editing.Load() {
			break
		}
	}
	stop()
	send()
}

// signalMsg is that the terminal is gone or amtui is being killed.
type signalMsg struct{}
