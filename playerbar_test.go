package main

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func largeModel(w, h int) model {
	m := mouseModel(w, h, 5)
	m.largeBar = true
	m.st.Volume = 55
	m.st.Now.ID, m.st.Now.Title = "now", "Hotline Bling"
	m.st.Now.Artist, m.st.Now.Album = "Drake", "Views"
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	img.Set(1, 1, color.White)
	m.art, m.artFor = img, "now"
	return m
}

// barLines are the rows inside the transport's border.
func barLines(m model, n int) []string {
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	return rows[m.h-1-n : m.h-1]
}

func TestLargeBarHasTheCoverAndFourRows(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{80, 28}, {100, 30}, {208, 54}} {
		m := largeModel(size[0], size[1])
		view := strings.Split(m.View(), "\n")
		if len(view) != m.h {
			t.Fatalf("%v: frame is %d rows", size, len(view))
		}
		for y, row := range view {
			if y >= tabBarH && lipgloss.Width(row) != m.w {
				t.Errorf("%v: row %d is %d wide", size, y, lipgloss.Width(row))
			}
		}
		l := barLines(m, 4)
		t.Logf("%v:\n%s", size, strings.Join(view[m.h-6:], "\n"))
		for i, want := range [][]string{{"▀▀▀▀▀▀▀▀", "Hotline Bling", "vol "}, {"▀▀▀▀▀▀▀▀", "Drake · Views", "⇄ off"}, {"▀▀▀▀▀▀▀▀", "? keys"}, {"▀▀▀▀▀▀▀▀", "▶", "%!"}} {
			for _, w := range want {
				if w != "%!" && !strings.Contains(l[i], w) {
					t.Errorf("%v: row %d lacks %q: %q", size, i, w, l[i])
				}
			}
		}
	}
}

func TestSmallTerminalsAndCompactKeepTwoRows(t *testing.T) {
	ascii(t)
	for _, m := range []model{largeModel(70, 22), largeModel(100, 27), largeModel(79, 40), func() model {
		m := largeModel(100, 40)
		m.largeBar = false
		return m
	}()} {
		if m.barRows() != 2 {
			t.Errorf("%dx%d large=%t: %d rows", m.w, m.h, m.largeBar, m.barRows())
		}
		view := strings.Split(m.View(), "\n")
		if len(view) != m.h {
			t.Fatalf("%dx%d: frame is %d rows", m.w, m.h, len(view))
		}
		if !strings.Contains(barLines(m, 2)[0], " ▀▀ ") {
			t.Errorf("%dx%d: not the compact bar: %q", m.w, m.h, barLines(m, 2)[0])
		}
		if m.w == 70 {
			t.Logf("70x22:\n%s", strings.Join(view, "\n"))
		}
	}
}

func TestLargeBarCoverColumn(t *testing.T) {
	ascii(t)
	m := largeModel(100, 34)
	m.art = nil
	if l := barLines(m, 4); !strings.Contains(l[0], "░░░░░░░░") {
		t.Errorf("no placeholder while there is no cover: %q", l[0])
	}
	m.cfg = map[string]string{"artwork.enabled": "false"}
	l := barLines(m, 4)
	if strings.Contains(l[0], "░") || !strings.HasPrefix(l[0], "│ Hotline") && !strings.Contains(l[0][:12], "Hotline") {
		t.Errorf("a cover column with artwork off: %q", l[0])
	}
}

func TestLargeBarSeekAndVolume(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{80, 28}, {100, 34}, {208, 54}} {
		m := largeModel(size[0], size[1])
		row := []rune(barLines(m, 4)[3])
		barX, barW := m.progressGeometry(m.w - 2)
		first, last := -1, -1
		for x := 12; x < len(row); x++ {
			if strings.ContainsRune("▁▂▃▄▅▆▇█─━░", row[x]) {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first != barX+1 || last-first+1 != barW {
			t.Errorf("%v: bar drawn at %d..%d, geometry %d+%d", size, first, last, barX+1, barW)
		}
		got := click(m, 1+barX+barW/2, m.h-2)
		if d := got.st.Pos - m.st.Dur/2; d > 5*time.Second || d < -5*time.Second {
			t.Errorf("%v: seeked to %v of %v", size, got.st.Pos, m.st.Dur)
		}
		top := []rune(barLines(m, 4)[0])
		at := strings.Index(string(top), "vol ")
		x := len([]rune(string(top)[:at])) + 2
		if !m.onVolume(x, m.h-5) || m.onVolume(x, m.h-2) {
			t.Errorf("%v: the volume is on the title row, column %d", size, x)
		}
	}
}

func TestLargeBarMakesRoomAboveAndKeepsOverlaysOff(t *testing.T) {
	ascii(t)
	m := largeModel(100, 34)
	small := m
	small.largeBar = false
	if got := small.layout().topH - m.layout().topH; got != 2 {
		t.Errorf("the panels give up %d rows", got)
	}
	s := searching(100, 34, 30)
	s.largeBar = true
	open := strings.Split(s.View(), "\n")
	s.searchOpen = false
	closed := strings.Split(s.View(), "\n")
	for y := 34 - 6; y < 34; y++ {
		if open[y] != closed[y] {
			t.Errorf("the dropdown covers the bar at row %d", y)
		}
	}
}

func TestLargeBarLoadingAndNote(t *testing.T) {
	ascii(t)
	m := largeModel(100, 34)
	m.loading = "Views"
	if l := barLines(m, 4); !strings.Contains(l[0], "loading Views") {
		t.Errorf("no loading line: %q", l[0])
	}
	m.loading, m.note = "", "added to queue"
	if l := barLines(m, 4); !strings.Contains(l[2], "added to queue") || !strings.Contains(l[0], "Hotline") {
		t.Errorf("note: %q", l)
	}
	m.st.Live = true
	if l := barLines(m, 4); !strings.Contains(l[3], "LIVE") {
		t.Errorf("live: %q", l[3])
	}
}

func TestLargeBarSixelCover(t *testing.T) {
	m := largeModel(100, 34)
	m.gfx = &graphics{cellW: 10, cellH: 20}
	view := m.View()
	if strings.ContainsFunc(view, isPlaceholder) {
		t.Fatal("a placeholder was left in the frame")
	}
	rows := strings.Split(view, "\n")
	for y := m.h - 5; y < m.h-1; y++ {
		if !strings.Contains(rows[y], "\x1bP") {
			t.Errorf("row %d has no strip of the cover", y)
		}
	}
}
