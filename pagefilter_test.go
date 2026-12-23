package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// onPage has an album chosen from search, with three songs.
func onPage(t *testing.T, onLibrary bool) model {
	t.Helper()
	m := libModel(t, 160, 48)
	if !onLibrary {
		m.lib.open = false
	}
	m, _ = m.openPage(engine.Track{ID: "al", Kind: "album", Title: "Night"})
	return feed(m, pageMsg{id: "al", items: libItems("song", "Alpha", "Bravo", "Charlie")})
}

func TestFFiltersAnOpenedPage(t *testing.T) {
	for _, onLibrary := range []bool{false, true} {
		m := onPage(t, onLibrary)
		m, _ = typeKeys(t, m, "f", "a", "r")
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "filter: ar") || !strings.Contains(view, "1 of 3") ||
			!strings.Contains(view, "Charlie") || strings.Contains(view, "Bravo") {
			t.Fatalf("library=%v:\n%s", onLibrary, view)
		}
		if on, x, y := m.filterCursor(); !on || x <= m.layout().leftW || y != m.layout().queueTop() {
			t.Errorf("library=%v: cursor %v %d,%d", onLibrary, on, x, y)
		}
		if m.lib.finds[0].q != "" {
			t.Error("the library's own list was filtered")
		}
		// a match plays the whole album from that song
		m, _ = typeKeys(t, m, "down")
		if list, i := m.page.playList(); len(list) != 3 || i != 2 {
			t.Errorf("library=%v: %d songs from %d", onLibrary, len(list), i)
		}
		got, cmd := typeKeys(t, m, "enter")
		if cmd == nil || got.loading != "Charlie" {
			t.Errorf("library=%v: loading %q", onLibrary, got.loading)
		}
		// esc clears first, then closes
		if m, _ = typeKeys(t, m, "esc"); !m.page.open || m.page.query() != "" || m.page.find().on {
			t.Fatalf("library=%v: esc did not just clear", onLibrary)
		}
		if m, _ = typeKeys(t, m, "esc"); m.page.open {
			t.Errorf("library=%v: second esc did not close", onLibrary)
		}
	}
}

func TestFOnAPageNeedsItsKeys(t *testing.T) {
	m := onPage(t, false)
	m.pageLeft = true
	if m, _ = typeKeys(t, m, "f"); m.page.find().on {
		t.Error("f opened a filter while the queue has the keys")
	}
	m = onPage(t, true)
	m.pageLeft = true
	if m, _ = typeKeys(t, m, "f"); m.page.find().on || m.lib.finds[0].on {
		t.Error("f opened a filter on a list that is not in hand")
	}
	m = onArtist(t, 160, 48)
	if m, _ = typeKeys(t, m, "f"); m.filterKeys() {
		t.Error("the artist page has no filter")
	}
}

func TestClickingOnAFilteredPage(t *testing.T) {
	m := onPage(t, false)
	m, _ = typeKeys(t, m, "f", "a", "r", "down")
	x, y := find(t, m, "filter:")
	if got := click(m, x, y); !got.page.typing || got.loading != "" {
		t.Errorf("clicking the filter line: typing=%v loading=%q", got.page.typing, got.loading)
	}
	x, y = find(t, m, "Charlie")
	got := click(m, x, y)
	if got.loading != "Charlie" || got.page.typing {
		t.Errorf("clicking a match: loading=%q typing=%v", got.loading, got.page.typing)
	}
	next, _ := m.updateMouse(tea.MouseMsg{X: m.layout().leftW + 3, Y: y, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if next.(model).page.cursorAt() != -1 {
		t.Error("the wheel did not move over the matches")
	}
}

func TestThePageHintsNameF(t *testing.T) {
	m := onPage(t, false)
	if !strings.Contains(m.rightHints(), "f filter") {
		t.Errorf("hints %q", m.rightHints())
	}
	if m = onArtist(t, 160, 48); strings.Contains(m.rightHints(), "f filter") {
		t.Error("the artist page offers a filter")
	}
}
