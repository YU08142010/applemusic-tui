package main

// Reading around the lyrics: a line cursor that goes back to the song when left
// alone, and seeking to a timed line.

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// lyIdle is how many seconds after the last move the lyrics go back to the song.
const lyIdle = 5

// lyricsShown is whether the lyrics panel is on the screen.
func (m model) lyricsShown() bool {
	return !m.lib.open && !m.noLyrics && !m.rightOpen() && !m.st.Live && !m.tooSmall() && m.layout().lh > 1
}

func (m model) lyBrowsing() bool { return m.lyBrowse && m.t-m.lyAt < lyIdle }

// lyStill is whether the lyrics stay put: a video's are timed for the song it
// was made from, and drift.
func (m model) lyStill() bool { return m.st.Now.Kind == videoKind }

// lyTimed is whether the lines follow what plays.
func (m model) lyTimed() bool { return m.ly.Synced && !m.lyStill() }

// lyCurrent is the line being sung: by its time, or by how far into the song
// untimed words are. -1 before the first, and in a video.
func (m model) lyCurrent() int {
	if m.lyStill() {
		return -1
	}
	if m.ly.Synced {
		return m.ly.Current(m.lyPos())
	}
	if m.st.Dur > 0 {
		return int(float64(m.st.Pos) / float64(m.st.Dur) * float64(len(m.ly.Lines)))
	}
	return -1
}

// lyShownAt is the line the lyrics are shown around: the one being sung, or
// where they were scrolled to.
func (m model) lyShownAt() int {
	if m.lyStill() || m.lyBrowsing() {
		return m.lyCursor
	}
	return m.lyCurrent()
}

// lyLine is the line the cursor is on.
func (m model) lyLine() int { return max(0, min(m.lyShownAt(), len(m.ly.Lines)-1)) }

// lyStart is the first row shown when the line at is to be in the middle.
func (m model) lyStart(flat []int, at, rows int) int {
	i, _ := slices.BinarySearch(flat, max(0, at))
	return max(0, min(i-rows/2, len(flat)-rows))
}

func (m model) browseLyrics(step int) model {
	if len(m.ly.Lines) == 0 {
		return m
	}
	m.lyCursor = max(0, min(m.lyLine()+step, len(m.ly.Lines)-1))
	m.lyBrowse, m.lyAt = true, m.t
	return m
}

func (m model) seekLyric(i int) (tea.Model, tea.Cmd) {
	if !m.lyTimed() || i < 0 || i >= len(m.ly.Lines) || m.audioInitializing() {
		return m, nil
	}
	m.lyBrowse = false
	// the line is shown as sung when the position and the offset reach it
	return m.seek(max(0, m.ly.Lines[i].At-m.lyOffset))
}

// lyricsMouse is the wheel and a click on the lyrics panel, and whether the
// pointer was on it.
func (m model) lyricsMouse(msg tea.MouseMsg, lay layout) (tea.Model, tea.Cmd, bool) {
	at, rows := lay.lyr, lay.lh-1
	row := msg.Y - at.y - 2 // below the border and the title
	if !m.lyricsShown() || !at.has(msg.X, msg.Y) || row < 0 || row >= rows {
		return m, nil, false
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.browseLyrics(-1), nil, true
	case tea.MouseButtonWheelDown:
		return m.browseLyrics(1), nil, true
	case tea.MouseButtonLeft:
		// the lines only, not the border
		if msg.X <= at.x || msg.X > at.x+lay.vw {
			return m, nil, true
		}
		line := m.lyShownAt()
		m.focus = focusLyrics
		flat, i := m.lyRows(lay.vw), -1
		if at := m.lyStart(flat, line, rows) + row; at < len(flat) {
			i = flat[at]
		}
		next, cmd := m.seekLyric(i)
		return next, cmd, true
	}
	return m, nil, true
}
