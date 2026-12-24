package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// stated is a bar with every state there is to show.
func stated(t *testing.T, w int, large bool) model {
	t.Helper()
	m := largeModel(w, 40)
	m.largeBar = large
	m.kar.effect = "vocal cut"
	m.eqGains = preset(t, "Rock")
	m.sleepSong = "now"
	m.st.Quality, m.showQuality = "256kbps AAC", true
	return m
}

const allStates = "vocal cut · EQ Rock · sleep: end of song · 256kbps AAC"

func TestLargeBarGroupsTheStatesOnTheHintRow(t *testing.T) {
	ascii(t)
	m := stated(t, 208, true)
	l := barLines(m, 4)
	if !strings.Contains(l[2], allStates) || !strings.Contains(l[2], "? keys") {
		t.Errorf("row 3: %q", l[2])
	}
	for _, word := range []string{"vocal cut", "sleep", "256kbps", "EQ "} {
		if n := strings.Count(strings.Join(l, "\n"), word); n != 1 {
			t.Errorf("%q shown %d times", word, n)
		}
	}
	m.shortHints = true
	if l := barLines(m, 4); !strings.Contains(l[2], allStates+"   ? keys ") || strings.Contains(l[2], "select") {
		t.Errorf("short hints: %q", l[2])
	}
	m.note = "added to queue"
	if l := barLines(m, 4); !strings.Contains(l[2], allStates) || !strings.Contains(l[2], "added to queue") {
		t.Errorf("note: %q", l[2])
	}
}

func TestHintsGiveWayToTheStates(t *testing.T) {
	ascii(t)
	m := stated(t, 100, true)
	if l := barLines(m, 4); !strings.Contains(l[2], allStates) || strings.Contains(l[2], "select") {
		t.Errorf("row 3: %q", l[2])
	}
}

func TestOnlyActiveStatesAreShown(t *testing.T) {
	ascii(t)
	m := largeModel(208, 40)
	m.st.Quality = "256kbps AAC" // not asked for
	m.eqGains, m.eqOff = preset(t, "Rock"), true
	if got := strings.Join(barLines(m, 4), "\n"); strings.Contains(got, "kbps") || strings.Contains(got, "EQ ") {
		t.Errorf("shown: %q", got)
	}
	m = stated(t, 208, true)
	m.st.Now.Kind = videoKind
	if got := strings.Join(barLines(m, 4), "\n"); strings.Contains(got, "kbps") || strings.Contains(got, "vocal") ||
		strings.Contains(got, "EQ ") || !strings.Contains(got, "sleep") {
		t.Errorf("video: %q", got)
	}
}

func TestCompactBarDropsStatesThatDoNotFit(t *testing.T) {
	ascii(t)
	m := stated(t, 208, false)
	if l := barLines(m, 2); !strings.Contains(l[1], allStates+"  vol ") {
		t.Errorf("wide: %q", l[1])
	}
	m = stated(t, 120, false)
	l := barLines(m, 2)
	if !strings.Contains(l[1], "vocal cut · EQ Rock") || strings.Contains(l[1], "256kbps") || !strings.Contains(l[1], "vol ") {
		t.Errorf("narrow: %q", l[1])
	}
	if _, barW := m.progressGeometry(m.w - 2); barW < 20 {
		t.Errorf("the seek bar has %d", barW)
	}
}

func TestBarControlsAreDrawnAndClickable(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{80, 28}, {100, 34}, {208, 54}} {
		for _, large := range []bool{true, false} {
			m := largeModel(size[0], size[1])
			m.largeBar, m.st.Playing, m.st.QueuePos = large, true, 2
			rows := strings.Split(ansi.Strip(m.View()), "\n")
			line := []rune(rows[m.h-2])
			at := func(r rune) int {
				for i, c := range line {
					if c == r {
						return i
					}
				}
				t.Fatalf("%v: no %c in %q", size, r, string(line))
				return 0
			}
			if got := click(m, at('⏮'), m.h-2); got.st.Pos != 0 {
				t.Errorf("%v: previous left the position at %v", size, got.st.Pos)
			}
			if got := click(m, at('⏸'), m.h-2); got.st.Playing {
				t.Errorf("%v: still playing", size)
			}
			if got := click(m, at('⏭'), m.h-2); got.st.QueuePos != 3 {
				t.Errorf("%v: next went to %d", size, got.st.QueuePos)
			}
			barX, barW := m.progressGeometry(m.w - 2)
			first := -1
			for x := at('⏭'); x < len(line); x++ {
				if line[x] == '▅' {
					first = x
					break
				}
			}
			if first != barX+1 {
				t.Errorf("%v: bar drawn from %d, geometry %d", size, first, barX+1)
			}
			if got := click(m, 1+barX+barW/2, m.h-2); got.st.Pos < m.st.Dur/2-5*time.Second || got.st.Pos > m.st.Dur/2+5*time.Second {
				t.Errorf("%v: seeked to %v", size, got.st.Pos)
			}
		}
	}
}

func TestProgressBarMovesWithinACell(t *testing.T) {
	old := lipgloss.ColorProfile()
	defer lipgloss.SetColorProfile(old)
	lipgloss.SetColorProfile(termenv.TrueColor)
	m := model{}
	seen := map[string]bool{}
	for i := range 8 {
		got := m.progressBar(20, 5+float64(i)/8)
		if ansi.Strip(got) != strings.Repeat("▅", 20) {
			t.Fatalf("%q", ansi.Strip(got))
		}
		seen[got] = true
	}
	if len(seen) != 8 {
		t.Errorf("%d pictures within one cell, want 8", len(seen))
	}
}
