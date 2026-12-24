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
	qy     int // screen row the queue column, or an opened page, starts on

	// where each panel is, borders included, empty when it is not shown; side
	// is where an opened album or artist goes
	queue, lyr, viz, side rect
	tiled                 bool            // as [ui.layout] says
	extra                 map[string]rect // the layout's other panels
}

// hasQueue is whether the queue is on the Player tab.
func (l layout) hasQueue() bool { return l.queue.w > 0 }

func (m model) layout() layout {
	l := layout{topH: m.h - 2 - m.barRows() - tabBarH, qy: tabBarH}
	if m.tile != nil && !m.lib.open {
		if t, ok := m.tiled(l.topH); ok {
			return t
		}
	}
	percent := m.queueWidth
	// [ui.layout] is the Player tab's, and takes queue_width's place there only
	if percent == 0 || (m.tile != nil && !m.lib.open) {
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
	if l.leftW > 0 {
		l.queue = rect{0, tabBarH, l.leftW, l.topH}
	}
	if l.rightW > 0 {
		l.side = rect{l.leftW, tabBarH, l.rightW, l.topH}
		if l.vh > 0 {
			l.viz = rect{l.leftW, tabBarH, l.rightW, l.vh}
		}
		if l.lh > 0 {
			l.lyr = rect{l.leftW, tabBarH + l.vh, l.rightW, l.lh + 2}
		}
	}
	return l
}

// queueRows is how many tracks the queue panel shows at once, and queueTop the
// screen row the first of them is drawn on. panel() spends one row on the
// border and one on its title before the body starts.
func (l layout) queueRows() int { return l.qh - 1 }
func (l layout) queueTop() int  { return l.qy + 2 }

// progressGeometry returns the column the progress bar starts at within the
// transport's content, and its width. transportPanel lays the second line out
// as " ▄▄ " then the play icon then the elapsed time, which is six cells plus
// the clock before the bar begins. The large bar's last line has the icon and
// the clock after the cover, and the bar to itself.
func (m model) progressGeometry(w int) (x, width int) {
	times := fmtTime(m.st.Pos) + " "
	timee := " " + m.endTime()
	if m.barRows() > 2 {
		x = m.barLead() + controlsWidth + lipgloss.Width(times)
		return x, max(10, w-x-lipgloss.Width(timee)-1)
	}
	before, bars, after := m.volumeStatus()
	right := before + bars + after
	barW := max(10, w-lipgloss.Width(times)-lipgloss.Width(timee)-lipgloss.Width(right)-compactLead)
	return 4 + controlsWidth + lipgloss.Width(times), barW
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
	if m.helpOpen || m.acctOpen || m.aboutOpen {
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			m.helpOpen, m.acctOpen, m.aboutOpen = false, false, false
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
		if b := dialogButtonAt(msg.X, msg.Y, m.w, m.h, m.confirmDialog(), m.confirmButtons()); b >= 0 {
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
	if m.layoutPick != nil {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.layoutsMouse(msg)
	}
	if m.palette != nil || m.outputs != nil {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if m.palette != nil {
			return m.paletteMouse(msg)
		}
		return m.outputsMouse(msg)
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
	if next, cmd, on := m.panelMouse(msg); on {
		return next, cmd
	}
	inQueue := msg.X >= lay.queue.x && msg.X < lay.queue.x+lay.queue.w && msg.Y >= lay.queueTop() &&
		msg.Y < lay.queueTop()+lay.queueRows()
	if m.rightOpen() && lay.side.has(msg.X, msg.Y) {
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		return m.pageMouse(msg, lay.forPage())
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

	case msg.Y == m.h-2 && m.controlAt(msg.X) != "":
		m.focus = focusPlayer
		if m.audioInitializing() {
			m.note, m.noteAt = audioInitializingText, m.t
			return m, nil
		}
		return m.playback(m.controlAt(msg.X))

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
// transport's second line, or of the large bar's first.
func (m model) onVolume(x, y int) bool {
	row := m.h - 2
	if m.barRows() > 2 {
		row = m.h - 1 - m.barRows()
	}
	_, bars, after := m.volumeStatus()
	end := m.w - 1 // inside the border
	return y == row && x < end && x >= end-width("vol "+bars+after)
}
