package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/YU08142010/applemusic-tui/engine"
)

// width is a shortcut for ansi.StringWidth and must never disagree with it.
func TestWidthMatchesTheSlowMeasure(t *testing.T) {
	cases := []string{
		"", "plain ascii", "\x1b[38;2;1;2;3m██\x1b[0m ▔▔", "╭──╮│╰╯", "日本語 title",
		"é e\u0301 👨‍👩‍👧 ⇄ ↻ ▸ ▶ ⏸ … · —", "\x1b[1m曲\x1b[0mx", "tab\tand\rcontrol",
	}
	for r := rune(0x2500); r <= 0x259f; r++ {
		cases = append(cases, "a"+string(r)+"b")
	}
	for _, s := range cases {
		if got, want := width(s), ansi.StringWidth(s); got != want {
			t.Errorf("width(%q) = %d, want %d", s, got, want)
		}
	}
}

// The screen is redrawn 30 times a second, so a frame must not rebuild and
// measure every box from scratch.
func TestDrawingAFrameStaysCheap(t *testing.T) {
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	lipgloss.SetColorProfile(termenv.TrueColor)

	m := tabModel(208, 54)
	m.st.Now, m.st.Playing = engine.Track{ID: "1", Title: "Song", Duration: time.Minute}, true
	m.vizBands = simulatedBands(1, true)
	m.View()
	if n := testing.AllocsPerRun(20, func() { m.View() }); n > 4000 {
		t.Errorf("one frame makes %.0f allocations, want at most 4000", n)
	}
}

// A finished line is reused from frame to frame, but two covers lay out as the
// very same placeholders, so the pictures behind them have to be compared too.
func TestPaintNeverShowsThePreviousCover(t *testing.T) {
	solid := func(c color.RGBA) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		return img
	}
	g := &graphics{cellW: 8, cellH: 16}
	frame := func(img image.Image) string {
		g.reset()
		return g.paint("x " + g.place(img, 4, 2)[0])
	}
	red := solid(color.RGBA{255, 0, 0, 255})
	first, second := frame(red), frame(solid(color.RGBA{0, 0, 255, 255}))
	if first == second {
		t.Fatal("the next cover was painted with the previous one")
	}
	if again := frame(red); again != first {
		t.Fatal("returning to a cover painted something else")
	}
}
