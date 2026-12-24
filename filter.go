package main

// f narrows the list in hand, in the Library or an album or playlist opened on
// the right, by title or artist. It works like the search box: typing is text until an arrow goes down into the matches.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// finder is one list's filter.
type finder struct {
	on bool
	q  string
}

const filterPrompt = "filter: "

// find is the filter of the level shown.
func (l *libraryView) find() *finder {
	if l.level == levelOpen {
		return &l.finds[1]
	}
	return &l.finds[0]
}

// query is what the list is narrowed to, "" while it is whole.
func (l libraryView) query() string { return l.find().q }

// entries is the list on the right.
func (l libraryView) entries() []libEntry {
	all, q := l.all(), sortKey(l.query())
	if q == "" {
		return all
	}
	var out []libEntry
	for i, e := range all {
		if strings.Contains(sortKey(e.Title), q) || strings.Contains(sortKey(e.Artist), q) {
			e.at = i
			out = append(out, e)
		}
	}
	return out
}

// counted is the number for the title: of total, how many match.
func (l libraryView) counted(total int) string {
	if l.query() == "" {
		return fmt.Sprint(total)
	}
	return fmt.Sprintf("%d of %d", len(l.entries()), total)
}

// setQuery narrows to q, the cursor on the first match.
func (l *libraryView) setQuery(q string) {
	l.find().q = q
	if l.level == levelOpen {
		l.inSel = 0
	} else {
		l.sel = 0
	}
}

// clearFind shows the whole list again, the cursor staying on what it was on.
func (l *libraryView) clearFind() {
	_, at := l.playList()
	*l.find(), l.typing = finder{}, false
	if l.level == levelOpen {
		l.inSel = at
	} else {
		l.sel = at
	}
}

// openFind starts, or goes back to, typing into the filter.
func (l *libraryView) openFind() {
	l.level = max(l.level, levelList)
	l.find().on, l.typing = true, true
}

// filtered is the list f narrows: the one the panel keys are on, nil if that is
// none, as on the menu or an artist's page.
func (m *model) filtered() *libraryView {
	switch {
	case m.focus != focusQueue:
	case m.rightOpen():
		if m.page.open && !m.pageLeft {
			return &m.page
		}
	case m.lib.open && m.lib.level != levelMenu:
		return &m.lib
	}
	return nil
}

// filterKeys is whether the filter of the list in hand gets the keys first.
func (m model) filterKeys() bool {
	l := m.filtered()
	return l != nil && l.find().on && !m.eqOpen && !m.helpOpen && !m.acctOpen
}

// updateFilter takes the key if it is the filter's, and says whether it was.
func (m model) updateFilter(msg tea.KeyMsg) (model, bool) {
	l := m.filtered()
	switch key := msg.String(); {
	case key == "esc":
		l.clearFind()
	case key == "up" || key == "down":
		l.typing = false // on to the matches, where keys are commands again
		if key == "up" {
			l.move(-1)
		} else {
			l.move(1)
		}
	case key == "ctrl+u":
		l.setQuery("")
		l.typing = true
	case key == "backspace":
		if r := []rune(l.query()); len(r) > 0 {
			l.setQuery(string(r[:len(r)-1]))
		}
		l.typing = true
	case l.typing && (msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace):
		l.setQuery(l.query() + string(msg.Runes)) // a space arrives as a rune too
	case l.typing && (key == "left" || key == "right"):
	default:
		return m, false
	}
	return m, true
}

// typedFilter is the end of the text, as much as a w wide line has room for.
func typedFilter(q string, w int) string {
	r := []rune(q)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-len(filterPrompt)-2 {
		r = r[1:]
	}
	return string(r)
}

// filterCursor is where the next character typed into the filter will go, for
// the input method to stand at.
func (m model) filterCursor() (on bool, x, y int) {
	l := m.filtered()
	if !m.filterKeys() || !l.typing || m.searchOpen || m.phase != phaseReady || m.tooSmall() ||
		m.quitOpen || m.configDialogOpen() || m.confirm != nil {
		return false, 0, 0
	}
	lay := m.layout()
	if m.rightOpen() {
		lay = lay.forPage()
	}
	// past the panel on the left, the border and the space before the prompt
	x = lay.leftW + 2 + len(filterPrompt) + lipgloss.Width(typedFilter(l.query(), lay.vw))
	return true, x, lay.queueTop()
}

// filterClick takes a click on a list with a filter line: it gives the list's
// own row and height, and false if the click was on that line, to type there.
func (l *libraryView) filterClick(row, height int) (int, int, bool) {
	if !l.find().on {
		return row, height, true
	}
	l.typing = row == 0
	return row - 1, height - 1, row > 0
}
