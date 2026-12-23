package main

// Searching while the box is typed in.

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const searchPause = 300 * time.Millisecond // the rest in typing that searches

// searchTickMsg is the end of a rest, after the change numbered seq.
type searchTickMsg struct{ seq int }

// typed follows a change of what is in the search box. What is listed belongs to
// other words from now on, and so does any answer still on the way.
func (m model) typed() (model, tea.Cmd) {
	m.sSeq++
	m.sDive = false
	m.sBusy = strings.TrimSpace(m.sQuery) != ""
	if !m.sBusy {
		return m, nil
	}
	seq := m.sSeq
	return m, tea.Tick(searchPause, func(time.Time) tea.Msg { return searchTickMsg{seq} })
}
