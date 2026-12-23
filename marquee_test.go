package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestATitleScrollsAndStartsOver(t *testing.T) {
	// 10 cells of 14: four steps between the two pauses
	at := func(el float64) string {
		a, b := window("abcdefghij", "klmn", 10, el)
		return a + "|" + b
	}
	for el, want := range map[float64]string{
		0: "abcdefghij|", 1.9: "abcdefghij|", 2.3: "bcdefghij|k", 3.1: "efghij|klmn",
		4.9: "efghij|klmn", 5.1: "abcdefghij|",
	} {
		if got := at(el); got != want {
			t.Errorf("at %.1fs: %q, want %q", el, got, want)
		}
	}
}

func TestWideCharactersKeepTheirWidth(t *testing.T) {
	for el := 0.0; el < 12; el += 0.1 {
		a, b := window("夜に駆けるロングバージョン", " — ヨアソビ", 11, el)
		if got := ansi.StringWidth(a + b); got != 11 {
			t.Fatalf("at %.1fs: %d cells: %q", el, got, a+b)
		}
	}
}

func TestOnlyTheSelectedAndPlayingRowsScroll(t *testing.T) {
	tr := func(name string) engine.Track {
		return engine.Track{ID: name, Kind: "song", Title: name + strings.Repeat("-abcdefghij", 8) + "-END",
			Artist: "Who", Duration: 3 * time.Minute, Explicit: true}
	}
	m := mouseModel(100, 40, 3)
	m.marq = &marquee{}
	m.st.Queue = []engine.Track{tr("playing"), tr("chosen"), tr("other")}
	m.st.Now, m.selIdx = m.st.Queue[0], 1
	frame := func() []string {
		m.marq.next()
		return strings.Split(ansi.Strip(m.queuePanel(40, 8)), "\n")
	}
	row := func(lines []string, has string) string {
		t.Helper()
		for _, l := range lines {
			if strings.Contains(l, has) {
				return l
			}
		}
		t.Fatalf("no row with %q in\n%s", has, strings.Join(lines, "\n"))
		return ""
	}
	first := frame()
	for _, name := range []string{"playing", "chosen"} {
		if l := row(first, name); strings.Contains(l, "…") || !strings.Contains(l, explicitMark+" 3:00") {
			t.Errorf("%s: %q", name, l)
		}
	}
	m.t = 2.3 // one step
	moved := frame()
	for _, has := range []string{"laying-", "hosen-"} {
		if l := row(moved, has); !strings.Contains(l, explicitMark+" 3:00") || ansi.StringWidth(l) != 40 {
			t.Errorf("%q", l)
		}
	}
	if strings.Contains(strings.Join(moved, ""), "chosen") {
		t.Error("the selected row did not move")
	}
	if l := row(moved, "other"); !strings.Contains(l, "…") {
		t.Errorf("another row: %q", l)
	}
	m.selIdx = 2 // a newly selected row starts from the beginning
	row(frame(), "other-")
	m.selIdx = 1
	row(frame(), "chosen")
}

func TestTheOtherListsScrollTheSelection(t *testing.T) {
	long := strings.Repeat("abcdefghij", 12)
	tr := engine.Track{ID: "1", Kind: "song", Title: "first" + long, Artist: "Who", Explicit: true}
	m := mouseModel(100, 40, 1)
	m.marq = &marquee{}
	m.searchOpen, m.history = true, []engine.Track{tr}
	a := queenPage()
	a.page.TopSongs[0] = tr
	entry := libEntry{LibraryItem: engine.LibraryItem{Track: tr}}
	draw := map[string]func() string{
		"transport": func() string { m.st.Now = tr; return m.transportPanel(60) },
		"library":   func() string { return m.libraryRow(libraryView{}, entry, 40, true) },
		"search":    func() string { return m.searchDropdown() },
		"artist":    func() string { m.artist = a; return m.artistPanel(a, 40, 60) },
	}
	for where, f := range draw {
		m.t = 0
		m.marq.next()
		if out := ansi.Strip(f()); !strings.Contains(out, "firstabc") || !strings.Contains(out, explicitMark) {
			t.Errorf("%s at the start:\n%s", where, out)
		}
		m.t = 2.3
		m.marq.next()
		if out := ansi.Strip(f()); strings.Contains(out, "firstabc") || !strings.Contains(out, "irstabc") {
			t.Errorf("%s did not move:\n%s", where, out)
		}
	}
}

// Cover placeholders are private-use runes too, and must not swallow the mark.
func TestSixelPaintLeavesTheMarkAlone(t *testing.T) {
	g := &graphics{cellW: 8, cellH: 16}
	cover := g.place(image.NewRGBA(image.Rect(0, 0, 8, 8)), 4, 2)
	got := g.paint("Song " + explicitMark + " " + cover[0])
	if !strings.HasPrefix(got, "Song "+explicitMark+"     ") || !strings.Contains(got, "\x1b7") {
		t.Errorf("%q", got)
	}
	m := mouseModel(100, 40, 2)
	m.gfx = &graphics{cellW: 8, cellH: 16}
	m.st.Queue[1].Explicit = true
	if !strings.Contains(m.View(), explicitMark) {
		t.Error("no mark on screen with sixel covers")
	}
}
