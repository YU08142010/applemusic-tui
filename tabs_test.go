package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/YU08142010/applemusic-tui/engine"
)

func tabModel(w, h int) model {
	m := mouseModel(w, h, 30)
	m.recent = []engine.Track{{ID: "1", Title: "Album", Kind: "album"}}
	return m
}

// find returns the cell where label is drawn.
func find(t *testing.T, m model, label string) (x, y int) {
	t.Helper()
	for y, row := range strings.Split(m.View(), "\n") {
		if i := strings.Index(row, label); i >= 0 {
			return lipgloss.Width(row[:i]), y
		}
	}
	t.Fatalf("%q is not on screen", label)
	return 0, 0
}

func ascii(t *testing.T) {
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	lipgloss.SetColorProfile(termenv.Ascii)
}

func TestTabBarIsBoxedOnTopOfBothScreens(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{70, 22}, {100, 34}, {200, 60}} {
		m := tabModel(size[0], size[1])
		search := m
		search.searchOpen = true
		for i := range 20 {
			search.sRes.Songs = append(search.sRes.Songs, engine.Track{ID: "s", Title: strings.Repeat("long ", 30), Artist: string(rune('a' + i))})
		}
		search.sTab = 1
		for name, screen := range map[string]model{"player": m, "search": search} {
			rows := strings.Split(screen.View(), "\n")
			if len(rows) != size[1] {
				t.Errorf("%v %s: frame is %d rows", size, name, len(rows))
				continue
			}
			if !strings.Contains(rows[0], "╭") || !strings.Contains(rows[2], "╰") ||
				!strings.Contains(rows[1], "Player") || !strings.Contains(rows[1], "/ ") {
				t.Errorf("%v %s: no boxed tabs on top:\n%s", size, name, strings.Join(rows[:3], "\n"))
			}
		}
	}
}

func TestTabBarMarksTheOpenScreen(t *testing.T) {
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	lipgloss.SetColorProfile(termenv.TrueColor)

	m := tabModel(100, 34)
	before := strings.Join(strings.Split(m.View(), "\n")[:3], "\n")
	next, _ := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	opened := next.(model)
	if !opened.searchOpen {
		t.Fatal("/ did not open search")
	}
	after := strings.Join(strings.Split(opened.View(), "\n")[:3], "\n")
	if !strings.Contains(before, "Search") || !strings.Contains(after, "/ ") {
		t.Fatal("no tabs to compare")
	}
	if after == before {
		t.Fatal("the selected tab looks the same on both screens")
	}
}

func TestClickingTheTabsSwitchesScreens(t *testing.T) {
	ascii(t)
	m := tabModel(100, 34)
	x, y := find(t, m, "/ Search")
	// The whole box is the target, border included.
	for _, p := range [][2]int{{x, y}, {x - 2, y - 1}, {x, y + 1}} {
		got := click(m, p[0], p[1])
		if !got.searchOpen || !got.sInput {
			t.Fatalf("click at %v did not open search", p)
		}
	}
	open := click(m, x, y)
	px, py := find(t, open, "Player")
	if got := click(open, px, py); got.searchOpen {
		t.Fatal("clicking Player did not return")
	}
	if got := click(open, 90, 20); got.searchOpen {
		t.Fatal("a click outside the dropdown did not close it")
	}
}

func TestSearchBoxReachesTheRightEdge(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{70, 22}, {100, 34}, {200, 60}} {
		rows := strings.Split(tabModel(size[0], size[1]).View(), "\n")
		for y, corner := range []string{"╮", "│", "╯"} {
			if !strings.HasSuffix(rows[y], corner) || lipgloss.Width(rows[y]) != size[0] {
				t.Errorf("%v: row %d stops short of the edge: %q", size, y, rows[y])
			}
		}
	}
}
