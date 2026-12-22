package main

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// An input method draws what is being composed at the terminal's cursor, so the
// cursor has to sit where the next character of the query will go.
func TestTheCursorFollowsTheSearchQuery(t *testing.T) {
	for _, query := range []string{"", "abc", "米津げんし", strings.Repeat("長い検索語", 40)} {
		m := model{w: 100, h: 30, phase: phaseReady, searchOpen: true, sInput: true, sQuery: query, cursor: &cursor{}}
		frame := strings.Split(ansi.Strip(m.View()), "\n")
		on, x, y := m.cursor.get()
		if !on || y != 1 {
			t.Fatalf("%q: on=%v row %d", query, on, y)
		}
		before := ansi.Truncate(frame[y], x, "")
		typed := []rune(query)
		tail := string(typed[max(0, len(typed)-3):])
		if ansi.StringWidth(before) != x || !strings.HasSuffix(before, "/ "+tail) && !strings.HasSuffix(before, tail) {
			t.Errorf("%q: cursor at %d, after %q", query, x, before)
		}
		if strings.Contains(frame[y], "▊") {
			t.Error("the drawn cursor is still there beside the real one")
		}
	}
}

func TestTheCursorIsHiddenOutsideTheSearchInput(t *testing.T) {
	base := model{w: 100, h: 30, phase: phaseReady, searchOpen: true, sInput: true}
	for name, change := range map[string]func(*model){
		"closed":        func(m *model) { m.searchOpen = false },
		"in the list":   func(m *model) { m.sInput = false },
		"quit question": func(m *model) { m.quitOpen = true },
		"too small":     func(m *model) { m.w = 40 },
	} {
		m := base
		m.cursor = &cursor{}
		change(&m)
		m.View()
		if on, _, _ := m.cursor.get(); on {
			t.Errorf("%s: the cursor shows", name)
		}
	}
}

func TestTheCursorIsPlacedAfterEachFrame(t *testing.T) {
	read := func(c *cursor, p string) string {
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := (syncOutput{f: f, cursor: c}).Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f.Name())
		return string(b)
	}
	c := &cursor{}
	c.set(true, 12, 1)
	frame := ansi.CursorHomePosition + "screen"
	if got := read(c, frame); got != "\x1b[?2026h\x1b[?25l"+frame+"\x1b[2;13H\x1b[?25h\x1b[?2026l" {
		t.Errorf("frame with the cursor on: %q", got)
	}
	// what Bubble Tea writes to set up and leave the screen is not a frame
	if got := read(c, "\x1b[?1049l"); got != "\x1b[?2026h\x1b[?1049l\x1b[?2026l" {
		t.Errorf("other output: %q", got)
	}
	c.set(false, 0, 0)
	if got := read(c, frame); got != "\x1b[?2026h\x1b[?25l"+frame+"\x1b[?2026l" {
		t.Errorf("frame with the cursor off: %q", got)
	}
}
