package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/engine"
)

func searching(w, h, results int) model {
	m := tabModel(w, h)
	for i := range m.st.Queue {
		m.st.Queue[i].Artist = "日本語のアーティスト名前"
	}
	m.searchOpen, m.sTab = true, 1
	for i := range results {
		m.sRes.Songs = append(m.sRes.Songs, engine.Track{ID: "s", Kind: "song", Title: fmt.Sprintf("Result%02d", i), Artist: "歌手"})
	}
	return m
}

func press(m model, keys ...tea.KeyMsg) (model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		next, cmd = m.Update(k)
		m = next.(model)
	}
	return m, cmd
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestSearchDropsDownOverThePlayer(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{70, 22}, {100, 34}, {101, 35}, {200, 60}} {
		m := searching(size[0], size[1], 30)
		view := m.View()
		rows := strings.Split(view, "\n")
		if len(rows) != size[1] {
			t.Fatalf("%v: frame is %d rows", size, len(rows))
		}
		for _, want := range []string{"QUEUE", "PLAYLISTS", "Result00"} {
			if !strings.Contains(view, want) {
				t.Errorf("%v: %s is not on screen", size, want)
			}
		}
		// Cutting through wide characters must not shift what follows.
		for y := 3; y < size[1]-4; y++ {
			if got := lipgloss.Width(rows[y]); got != size[0] {
				t.Errorf("%v: row %d is %d wide: %q", size, y, got, rows[y])
			}
		}
		// The transport stays clear of the dropdown.
		closed := m
		closed.searchOpen = false
		before := strings.Split(closed.View(), "\n")
		for y := size[1] - 4; y < size[1]; y++ {
			if rows[y] != before[y] {
				t.Errorf("%v: the dropdown covers the transport at row %d", size, y)
			}
		}
	}
}

func TestSearchBoxIsWideAndTakesText(t *testing.T) {
	ascii(t)
	m := tabModel(100, 34)
	m, _ = press(m, runes("/"))
	m, _ = press(m, runes("ab"), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, runes("q"))
	if m.sQuery != "ab q" || m.quitOpen {
		t.Fatalf("query = %q, quit dialog %t", m.sQuery, m.quitOpen)
	}
	rows := strings.Split(m.View(), "\n")
	if !strings.Contains(rows[1], "/ ab q") {
		t.Fatalf("the text is not in the box: %q", rows[1])
	}
	if w := lipgloss.Width(strings.TrimRight(rows[0], " ")); w < 70 {
		t.Fatalf("tabs end at column %d, want a long search box", w)
	}
	m.sQuery = strings.Repeat("長い", 80) + "END"
	row := strings.Split(m.View(), "\n")[1]
	if !strings.Contains(row, "END ") || lipgloss.Width(row) > 100 {
		t.Fatalf("a long query must show its end inside the box: %q", row)
	}
}

func TestSearchSelectionScrollsIntoView(t *testing.T) {
	ascii(t)
	m := searching(70, 22, 30)
	m.sSel = 25
	if view := m.View(); !strings.Contains(view, "Result25") {
		t.Fatalf("the selected result is off screen:\n%s", view)
	}
}

func TestClickingInTheDropdown(t *testing.T) {
	ascii(t)
	m := searching(100, 34, 30)
	x, y := find(t, m, "Result03")
	if got := click(m, x, y); got.searchOpen || got.loading != "Result03" {
		t.Fatalf("clicking a result: open=%t loading=%q", got.searchOpen, got.loading)
	}
	x, y = find(t, m, "ALBUMS")
	if got := click(m, x, y); !got.searchOpen || got.sTab != 2 {
		t.Fatalf("clicking a category: open=%t tab=%d", got.searchOpen, got.sTab)
	}
	if got := click(m, 2, 20); got.searchOpen {
		t.Fatal("clicking outside did not close the dropdown")
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuitAsksFirst(t *testing.T) {
	ascii(t)
	m := tabModel(100, 34)
	asked, cmd := press(m, runes("q"))
	if isQuit(cmd) || !asked.quitOpen || !strings.Contains(asked.View(), "Quit amtui?") {
		t.Fatal("q did not ask first")
	}
	if rows := strings.Split(asked.View(), "\n"); len(rows) != 34 {
		t.Fatalf("dialog frame is %d rows", len(rows))
	}
	esc, left := tea.KeyMsg{Type: tea.KeyEsc}, tea.KeyMsg{Type: tea.KeyRight}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	for name, keys := range map[string][]tea.KeyMsg{
		"esc": {esc}, "n": {runes("n")}, "cancel button": {left, enter},
	} {
		if got, cmd := press(asked, keys...); got.quitOpen || isQuit(cmd) {
			t.Errorf("%s did not cancel", name)
		}
	}
	for name, keys := range map[string][]tea.KeyMsg{
		"y": {runes("y")}, "enter": {enter}, "back to quit": {left, left, enter},
	} {
		if _, cmd := press(asked, keys...); !isQuit(cmd) {
			t.Errorf("%s did not quit", name)
		}
	}
	if _, cmd := press(m, tea.KeyMsg{Type: tea.KeyCtrlC}); !isQuit(cmd) {
		t.Error("ctrl+c must still quit at once")
	}

	x, y := find(t, asked, "Cancel")
	if got := click(asked, x, y); got.quitOpen {
		t.Error("clicking Cancel did not close the dialog")
	}
	x, y = find(t, asked, "  Quit  ")
	if _, cmd := asked.updateMouse(tea.MouseMsg{X: x + 2, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}); !isQuit(cmd) {
		t.Error("clicking Quit did not quit")
	}
}

// The title and the two buttons say it all.
func TestQuitDialogHasNoExplanations(t *testing.T) {
	ascii(t)
	dialog := tabModel(100, 34).quitDialog()
	for _, extra := range []string{"Music will stop", "y quit", "to choose"} {
		if strings.Contains(dialog, extra) {
			t.Errorf("the dialog still explains itself: %q", extra)
		}
	}
}
