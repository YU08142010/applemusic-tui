package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// longBio has a line for each number, so a test can tell which are in sight.
func longBio() string {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "Sentence number %02d of the story.\n", i)
	}
	return b.String()
}

func onBio(t *testing.T, w, h int) model {
	m := onArtist(t, w, h)
	m.artist.page.Bio = longBio()
	return m
}

func TestALongBioHasMOREAboveTheSongs(t *testing.T) {
	m := onBio(t, 208, 54)
	if view := ansi.Strip(m.View()); !strings.Contains(view, "[ MORE ]") || strings.Contains(view, "number 40") {
		t.Fatalf("no MORE, or all of it is on the page:\n%s", view)
	}
	m, _ = typeKeys(t, m, "up")
	if m.artist.sel != moreRow || m.playsOnEnter() {
		t.Fatalf("sel %d, want MORE", m.artist.sel)
	}
	if _, cmd := typeKeys(t, m, "A"); cmd != nil {
		t.Error("there is nothing to play next on MORE")
	}
	if got, _ := typeKeys(t, m, "up"); got.artist.sel != moreRow {
		t.Error("nothing is above MORE")
	}
	if got, _ := typeKeys(t, m, "down"); got.artist.sel != 0 {
		t.Error("the first song is under MORE")
	}
}

func TestAShortBioHasNoMORE(t *testing.T) {
	m := onArtist(t, 208, 54)
	m.artist.page.Bio = "Four words, no more."
	if strings.Contains(m.View(), "MORE") {
		t.Error("MORE with nothing more to show")
	}
	if got, _ := typeKeys(t, m, "up"); got.artist.sel != 0 {
		t.Errorf("sel %d", got.artist.sel)
	}
}

func TestMOREShowsAllOfTheBio(t *testing.T) {
	for _, size := range [][2]int{{208, 54}, {70, 22}} {
		m := onBio(t, size[0], size[1])
		m, _ = typeKeys(t, m, "up", "enter")
		if !m.bioOpen {
			t.Fatal("did not open")
		}
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "number 00") || !strings.Contains(view, "▼") || len(strings.Split(view, "\n")) != size[1] {
			t.Fatalf("%v:\n%s", size, view)
		}
		for range 100 {
			m, _ = typeKeys(t, m, "down")
		}
		view = ansi.Strip(m.View())
		if !strings.Contains(view, "number 59") || !strings.Contains(view, "▲") || strings.Contains(view, "▼") {
			t.Fatalf("%v at the end:\n%s", size, view)
		}
		// no scrolling past the end: one step back moves at once
		up, _ := typeKeys(t, m, "up")
		if up.bioScroll != m.bioScroll-1 {
			t.Errorf("%v: scroll %d after %d", size, up.bioScroll, m.bioScroll)
		}
		if m, _ = typeKeys(t, m, "esc"); m.bioOpen || m.artist == nil {
			t.Error("esc should close the biography only")
		}
	}
}

func TestMOREByPointer(t *testing.T) {
	m := onBio(t, 208, 54)
	x, y := find(t, m, "[ MORE ]")
	m = click(m, x, y)
	if !m.bioOpen {
		t.Fatal("clicking MORE did nothing")
	}
	next, _ := m.updateMouse(tea.MouseMsg{X: 100, Y: 27, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if next.(model).bioScroll != 1 {
		t.Error("the wheel did not scroll")
	}
	if got := click(m, 1, 1); got.bioOpen || got.artist == nil {
		t.Error("a click outside should close the biography only")
	}
}
