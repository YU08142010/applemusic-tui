package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Clicking only works if the hit-test agrees with the renderer down to the
// cell, so the panel arithmetic lives here once and View reads it rather than
// recomputing it. Same for the progress bar: transportPanel takes its width
// from progressGeometry, so a click cannot land where the bar is not drawn.

type layout struct {
	topH   int // rows between the tab bar and the transport
	leftW  int // full width of the queue column, borders included
	rightW int
	qw, qh int // queue panel content size
	vw, vh int // visualizer panel
	lh     int // lyrics panel content height
}

func (m model) layout() layout {
	l := layout{topH: m.h - 4 - tabBarH}
	percent := m.queueWidth
	if percent == 0 {
		percent = defaultQueueWidth
	}
	l.leftW = m.w * percent / 100
	// The Player tab's columns can be hidden. With nothing to show on the
	// right the queue takes its place, whatever show_queue says.
	if !m.lib.open {
		switch {
		case m.noViz && m.noLyrics && !m.rightOpen():
			l.leftW = m.w
		case m.noQueue:
			l.leftW = 0
		}
	}
	l.rightW = m.w - l.leftW
	l.qw = l.leftW - 2
	l.qh = l.topH - 2
	l.vh = l.topH * 62 / 100
	l.vw = l.rightW - 2
	switch {
	case m.noViz:
		l.vh = 0
	case m.noLyrics:
		l.vh = l.topH
	}
	l.lh = max(0, l.topH-l.vh-2)
	return l
}

// queueRows is how many tracks the queue panel shows at once, and queueTop the
// screen row the first of them is drawn on. panel() spends one row on the
// border and one on its title before the body starts.
func (l layout) queueRows() int { return l.qh - 1 }
func (l layout) queueTop() int  { return tabBarH + 2 }

// progressGeometry returns the column the progress bar starts at within the
// transport's content, and its width. transportPanel lays the second line out
// as " ▄▄ " then the play icon then the elapsed time, which is six cells plus
// the clock before the bar begins.
func (m model) progressGeometry(w int) (x, width int) {
	times := fmtTime(m.st.Pos) + " "
	timee := " " + m.endTime()
	before, bars, after := m.volumeStatus()
	right := before + bars + after
	barW := max(10, w-lipgloss.Width(times)-lipgloss.Width(timee)-lipgloss.Width(right)-8)
	return 6 + lipgloss.Width(times), barW
}

func (m model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.configDialogOpen() {
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			return m.clickConfigDialog(msg.X, msg.Y)
		}
		return m, nil
	}
	if m.noMouse {
		return m, nil
	}
	if m.phase != phaseReady {
		return m, nil
	}
	if m.helpOpen || m.acctOpen {
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			m.helpOpen, m.acctOpen = false, false
		}
		return m, nil
	}
	if m.quitOpen {
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			return m.clickQuit(msg.X, msg.Y)
		}
		return m, nil
	}
	if m.confirm != nil {
		if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if b := dialogButtonAt(msg.X, msg.Y, m.w, m.h, m.confirmDialog(), clearButtons); b >= 0 {
			return m.answer(b)
		}
		return m, nil
	}
	if m.eqPick != nil {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.eqListMouse(msg)
	}
	if m.bioOpen && m.artist != nil {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.bioMouse(msg)
	}
	if m.eqOpen {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.eqMouse(msg)
	}
	if m.doomed != nil {
		if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if b := dialogButtonAt(msg.X, msg.Y, m.w, m.h, m.doomedDialog(), deleteButtons); b >= 0 {
			return m.answerDelete(b)
		}
		return m, nil
	}
	if m.menu != nil {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.menuMouse(msg)
	}
	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
		switch m.tabAt(msg.X, msg.Y) {
		case tabSearch:
			if m.searchOpen {
				m.sInput = true
				return m, nil
			}
			return m.openSearch()
		case tabPlayer:
			m.searchOpen, m.lib.open = false, false
			m.closeRight()
			return m, nil
		case tabLibrary:
			m.closeRight()
			return m.showLibrary()
		}
	}
	if m.searchOpen {
		return m.searchMouse(msg)
	}
	lay := m.layout()
	if msg.Action == tea.MouseActionPress && m.onVolume(msg.X, msg.Y) {
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			return m.changeVolume(m.volumeStep())
		case tea.MouseButtonWheelDown:
			return m.changeVolume(-m.volumeStep())
		}
	}
	if msg.Action == tea.MouseActionPress {
		if next, cmd, on := m.lyricsMouse(msg, lay); on {
			return next, cmd
		}
	}
	inQueue := msg.X < lay.leftW && msg.Y >= lay.queueTop() &&
		msg.Y < lay.queueTop()+lay.queueRows()
	if m.rightOpen() && msg.X >= lay.leftW && msg.Y >= tabBarH && msg.Y < tabBarH+lay.topH {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.pageMouse(msg, lay)
	}
	if inQueue && msg.Action == tea.MouseActionPress && !m.lib.open {
		m.pageLeft = true // the pointer on the queue takes the keys back
	}
	if m.lib.open && msg.Y >= tabBarH && msg.Y < tabBarH+lay.topH {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.libraryMouse(msg, lay)
	}
	if m.lib.open {
		inQueue = false
	}

	switch msg.Button {
	case tea.MouseButtonRight:
		if msg.Action != tea.MouseActionPress || !inQueue || len(m.st.Queue) == 0 {
			return m, nil
		}
		lines, row := m.queueWindow(lay.queueRows()), msg.Y-lay.queueTop()
		if row < 0 || row >= len(lines) || lines[row].i < 0 {
			return m, nil
		}
		m.focus, m.selIdx = focusQueue, lines[row].i
		return m.openSongMenu()

	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		step := 1
		if msg.Button == tea.MouseButtonWheelUp {
			step = -1
		}
		if inQueue {
			m.focus = focusQueue
			m.selIdx = max(0, min(m.selIdx+step, len(m.st.Queue)-1))
		}
		return m, nil

	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.click(msg, lay, inQueue)
	}
	return m, nil
}

func (m model) click(msg tea.MouseMsg, lay layout, inQueue bool) (tea.Model, tea.Cmd) {
	eng := m.eng
	switch {
	case inQueue && len(m.st.Queue) > 0 && !m.queueHidden():
		rows := lay.queueRows()
		lines, row := m.queueWindow(rows), msg.Y-lay.queueTop()
		if row < 0 || row >= len(lines) || lines[row].i < 0 {
			return m, nil
		}
		i := lines[row].i
		m.focus, m.selIdx = focusQueue, i
		if m.audioInitializing() {
			m.note, m.noteAt = audioInitializingText, m.t
			return m, nil
		}
		m.loading = m.st.Queue[i].Title
		m.loadSnap, m.loadStart, m.loadHideQueue = snap(m.st), m.t, false
		return m, doCmd(func() error { return eng.JumpTo(i) })

	case msg.Y == m.h-2 && m.st.Dur > 0:
		// The transport's second line. Seeking is the one thing a pointer does
		// better than a keyboard, so it is worth the geometry.
		barX, barW := m.progressGeometry(m.w - 2)
		x := msg.X - 1 - barX
		if x < 0 || x >= barW {
			return m, nil
		}
		m.focus = focusPlayer
		return m.seek(time.Duration(float64(m.st.Dur) * float64(x) / float64(barW)))
	}
	return m, nil
}

// onVolume is whether the pointer is over the volume at the end of the
// transport's second line.
func (m model) onVolume(x, y int) bool {
	_, bars, after := m.volumeStatus()
	end := m.w - 1 // inside the border
	return y == m.h-2 && x < end && x >= end-width("vol "+bars+after)
}
