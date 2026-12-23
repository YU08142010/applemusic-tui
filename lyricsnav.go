package main

// Reading around the lyrics: a line cursor that goes back to the song when left
// alone, and seeking to a timed line.

import tea "github.com/charmbracelet/bubbletea"

// lyIdle is how many seconds after the last move the lyrics go back to the song.
const lyIdle = 5

// lyricsShown is whether the lyrics panel is on the screen.
func (m model) lyricsShown() bool {
	return !m.lib.open && !m.noLyrics && !m.rightOpen() && !m.st.Live && !m.tooSmall() && m.layout().lh > 1
}

func (m model) lyBrowsing() bool { return m.lyBrowse && m.t-m.lyAt < lyIdle }

// lyCurrent is the line being sung: by its time, or by how far into the song
// untimed words are. -1 before the first.
func (m model) lyCurrent() int {
	if m.ly.Synced {
		return m.ly.Current(m.st.Pos)
	}
	if m.st.Dur > 0 {
		return int(float64(m.st.Pos) / float64(m.st.Dur) * float64(len(m.ly.Lines)))
	}
	return -1
}

// lyLine is the line the cursor is on.
func (m model) lyLine() int {
	if m.lyBrowsing() {
		return m.lyCursor
	}
	return max(0, min(m.lyCurrent(), len(m.ly.Lines)-1))
}

// lyStart is the first line shown when at is to be in the middle.
func (m model) lyStart(at, rows int) int {
	return max(0, min(at-rows/2, len(m.ly.Lines)-rows))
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
	if !m.ly.Synced || i < 0 || i >= len(m.ly.Lines) || m.audioInitializing() {
		return m, nil
	}
	m.lyBrowse = false
	return m.seek(m.ly.Lines[i].At)
}

// lyricsMouse is the wheel and a click on the lyrics panel, and whether the
// pointer was on it.
func (m model) lyricsMouse(msg tea.MouseMsg, lay layout) (tea.Model, tea.Cmd, bool) {
	rows := lay.lh - 1
	row := msg.Y - tabBarH - lay.vh - 2 // below the border and the title
	if !m.lyricsShown() || msg.X < lay.leftW || row < 0 || row >= rows {
		return m, nil, false
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.browseLyrics(-1), nil, true
	case tea.MouseButtonWheelDown:
		return m.browseLyrics(1), nil, true
	case tea.MouseButtonLeft:
		// the lines only: not the border, and not the cover beside them
		left := lay.leftW + 1
		if art, _ := m.lyricsArt(lay.vw, rows); art > 0 {
			left += art + artworkGap
		}
		if msg.X < left || msg.X > lay.leftW+lay.vw {
			return m, nil, true
		}
		at := m.lyCurrent()
		if m.lyBrowsing() {
			at = m.lyCursor
		}
		m.focus = focusLyrics
		next, cmd := m.seekLyric(m.lyStart(at, rows) + row)
		return next, cmd, true
	}
	return m, nil, true
}
