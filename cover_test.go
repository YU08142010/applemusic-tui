package main

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// ink is the box around the near-white pixels, which only the letter has.
func ink(img image.Image) image.Rectangle {
	box := image.Rectangle{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); c.R > 235 && c.G > 235 && c.B > 235 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func TestLetterCoverDrawsABigCentredInitial(t *testing.T) {
	for _, name := range []string{"US", "i love it", "  (quiet) mix"} {
		img := letterCover(name, 256)
		if img.Bounds() != image.Rect(0, 0, 256, 256) {
			t.Fatalf("bounds = %v", img.Bounds())
		}
		box := ink(img)
		if side := max(box.Dx(), box.Dy()); side < 180 || side > 210 {
			t.Errorf("%q: letter is %v, want its longer side near 3/4 of the tile", name, box.Size())
		}
		c := box.Min.Add(box.Max).Div(2)
		if abs(c.X-128) > 3 || abs(c.Y-128) > 3 {
			t.Errorf("%q: letter centre = %v", name, c)
		}
	}
}

func abs(n int) int { return max(n, -n) }

func TestLetterCoverIsStableAndVariesByName(t *testing.T) {
	at := func(n string) color.Color { return letterCover(n, 64).At(1, 1) }
	if at("US") != at("US") {
		t.Fatal("same name, different colour")
	}
	seen := map[color.Color]bool{}
	for _, n := range []string{"US", "Rock", "Pop", "Jazz", "Chill", "Drive", "Sleep", "Work"} {
		seen[at(n)] = true
	}
	if len(seen) < 3 {
		t.Fatalf("only %d colours across 8 names", len(seen))
	}
}

func TestPlaylistWithoutArtworkGetsALetterCover(t *testing.T) {
	m := model{recent: []engine.Track{
		{ID: "own", Kind: "playlist", Title: "US"},
		{ID: "bare", Kind: "album", Title: "No art"},
	}}
	cmds := m.fetchTileArtCmds()
	if len(cmds) != 1 {
		t.Fatalf("commands = %d, want 1 for the playlist only", len(cmds))
	}
	msg, ok := cmds[0]().(tileArtMsg)
	if !ok || msg.id != "own" || msg.img == nil {
		t.Fatalf("msg = %#v", msg)
	}
}

func TestBannerFitsTheWidth(t *testing.T) {
	for _, test := range []struct{ w, rows int }{{100, 6}, {74, 6}, {60, 12}, {54, 12}, {53, 1}, {30, 1}} {
		lines := banner(test.w, 30)
		if len(lines) != test.rows {
			t.Errorf("banner(%d) has %d rows, want %d", test.w, len(lines), test.rows)
		}
		for _, l := range lines {
			if lipgloss.Width(l) > test.w {
				t.Errorf("banner(%d) is %d wide", test.w, lipgloss.Width(l))
			}
		}
	}
}

// The logo takes the visualizer's place only while nothing is loaded.
func TestLogoShowsOnTheBootScreenAndWhileIdle(t *testing.T) {
	const piece = `| '_ \| '_ \| |/ _ \`
	m := model{w: 120, h: 44}
	if !strings.Contains(ansi.Strip(m.View()), piece) {
		t.Error("boot screen has no logo")
	}
	m.phase = phaseReady
	if !strings.Contains(ansi.Strip(m.View()), piece) {
		t.Error("idle screen has no logo")
	}
	m.st.Now = engine.Track{ID: "1", Title: "Song"}
	if strings.Contains(ansi.Strip(m.View()), piece) {
		t.Error("logo still covers the visualizer while a song is loaded")
	}
}

func TestStackedBannerCentresItsSecondHalf(t *testing.T) {
	lines := banner(60, 30)
	// The dash is the leftmost thing in the second half.
	dash := lines[len(lines)/2+3]
	left := len(dash) - len(strings.TrimLeft(dash, " "))
	right := len(dash) - len(strings.TrimRight(dash, " "))
	if abs(left-right) > 1 {
		t.Fatalf("margins = %d and %d", left, right)
	}
}

// The logo stands in the visualizer's box, so it must never make the frame
// taller than it is while a song is playing, at any supported terminal size.
func TestIdleLogoNeverGrowsTheFrame(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {100, 22}, {100, 26}, {130, 22}, {120, 44}, {220, 60}} {
		m := model{w: size[0], h: size[1], phase: phaseReady}
		idle := lipgloss.Height(m.View())
		m.st.Now = engine.Track{ID: "1", Title: "Song"}
		if playing := lipgloss.Height(m.View()); idle != playing {
			t.Errorf("%dx%d: idle frame is %d rows, playing %d", size[0], size[1], idle, playing)
		}
	}
}
