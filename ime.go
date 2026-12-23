package main

// Input methods draw the text being composed at the terminal's cursor. Bubble
// Tea hides the cursor and leaves it wherever a frame ended, so while the
// search box is being typed in, it is put there and shown.

import (
	"sync"

	"github.com/charmbracelet/lipgloss"
)

// cursor is where the terminal's cursor belongs. View sets it, and the output
// reads it from the renderer's goroutine.
type cursor struct {
	mu   sync.Mutex
	on   bool
	x, y int // cells, from the top left
}

func (c *cursor) set(on bool, x, y int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.on, c.x, c.y = on, x, y
}

func (c *cursor) get() (on bool, x, y int) {
	if c == nil {
		return false, 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.on, c.x, c.y
}

// searchRow is the line of the search box its text is on.
const searchRow = 1

// searchCursor is where the next character typed into the search box will go.
func (m model) searchCursor() (on bool, x, y int) {
	if m.palette != nil && !m.tooSmall() {
		x, y = dialogOrigin(m.w, m.h, m.paletteBox())
		// the border and the " : " before the query, below the heading
		return true, x + 4 + lipgloss.Width(m.paletteTyped()), y + 2
	}
	if !m.searchOpen || !m.sInput || m.phase != phaseReady || m.tooSmall() ||
		m.helpOpen || m.acctOpen || m.quitOpen || m.configDialogOpen() {
		return false, 0, 0
	}
	// the box's border and padding, then the "/ " before the query
	x = m.tabsWidth() + 2 + 2 + lipgloss.Width(m.typedQuery())
	return true, x, searchRow
}

// typedQuery is the part of the query the search box has room for: its end,
// where the typing happens.
func (m model) typedQuery() string {
	q := []rune(m.sQuery)
	for len(q) > 0 && lipgloss.Width(string(q)) > m.searchWidth()-4-3 {
		q = q[1:]
	}
	return string(q)
}
