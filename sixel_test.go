package main

import (
	"image"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// decodeSixel is just enough of a decoder to check what encodeSixel wrote.
func decodeSixel(t *testing.T, s string) map[image.Point]color.RGBA {
	t.Helper()
	s = strings.TrimSuffix(s[strings.Index(s, "q")+1:], "\x1b\\")
	tok := regexp.MustCompile(`"[\d;]+|#[\d;]+|![0-9]+.|.`)
	palette := map[int]color.RGBA{}
	pixels := map[image.Point]color.RGBA{}
	x, y, cur := 0, 0, 0
	for _, m := range tok.FindAllString(s, -1) {
		n := 1
		switch {
		case m[0] == '"':
			continue
		case m[0] == '#':
			var f []int
			for _, p := range strings.Split(m[1:], ";") {
				v, _ := strconv.Atoi(p)
				f = append(f, v)
			}
			cur = f[0]
			if len(f) == 5 {
				pc := func(v int) uint8 { return uint8((v*255 + 50) / 100) }
				palette[cur] = color.RGBA{pc(f[2]), pc(f[3]), pc(f[4]), 255}
			}
			continue
		case m == "$":
			x = 0
			continue
		case m == "-":
			x, y = 0, y+6
			continue
		case m[0] == '!':
			n, _ = strconv.Atoi(m[1 : len(m)-1])
			m = m[len(m)-1:]
		}
		for ; n > 0; n-- {
			for k := 0; k < 6; k++ {
				if (m[0]-63)&(1<<k) != 0 {
					pixels[image.Pt(x, y+k)] = palette[cur]
				}
			}
			x++
		}
	}
	return pixels
}

func TestEncodeSixelRoundTripsEveryPixel(t *testing.T) {
	cols := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	img := image.NewRGBA(image.Rect(0, 0, 40, 33))
	for y := 0; y < 33; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, cols[(x/13+y/11)%len(cols)])
		}
	}
	out := encodeSixel(img)
	if !strings.HasPrefix(out, "\x1bP0;1q\"1;1;40;33") || !strings.HasSuffix(out, "\x1b\\") {
		t.Fatalf("bad framing: %.40q", out)
	}
	if !strings.Contains(out, "!") {
		t.Error("runs are not compressed")
	}
	got := decodeSixel(t, out)
	if len(got) != 40*33 {
		t.Fatalf("decoded %d pixels, want %d", len(got), 40*33)
	}
	for p, c := range got {
		if want := img.RGBAAt(p.X, p.Y); c != want {
			t.Fatalf("pixel %v = %v, want %v", p, c, want)
		}
	}
}

func TestGraphicsPaintDrawsWhereTheLayoutPutTheCover(t *testing.T) {
	g := &graphics{cellW: 10, cellH: 20}
	g.reset()
	cover := g.place(image.NewRGBA(image.Rect(0, 0, 64, 64)), 6, 3)
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Width(12).
		Render(strings.Join(cover, "\n"))
	view := lipgloss.JoinHorizontal(lipgloss.Top, "left\nleft\nleft\nleft\nleft", box)

	before := strings.Split(view, "\n")
	after := strings.Split(g.paint(view), "\n")
	for i := range before {
		if lipgloss.Width(after[i]) != lipgloss.Width(before[i]) {
			t.Errorf("line %d width %d, want %d", i, lipgloss.Width(after[i]), lipgloss.Width(before[i]))
		}
		drawn := strings.Count(after[i], "\x1bP")
		if want := map[bool]int{true: 1, false: 0}[i >= 1 && i <= 3]; drawn != want {
			t.Errorf("line %d draws %d images, want %d", i, drawn, want)
		}
		// "left" plus the border put the cover at column 6, counting from 1.
		if drawn == 1 && !strings.Contains(after[i], "\x1b7\x1b[6G\x1bP") {
			t.Errorf("line %d does not draw at column 6", i)
		}
		if strings.ContainsFunc(after[i], isPlaceholder) {
			t.Errorf("line %d still has a placeholder", i)
		}
	}
}

func TestCoverUsesGraphicsOnlyWhenTheTerminalHasThem(t *testing.T) {
	m := model{w: 120, h: 40, art: image.NewRGBA(image.Rect(0, 0, 64, 64))}
	if strings.ContainsFunc(strings.Join(m.cover(m.art, 20, 10), ""), isPlaceholder) {
		t.Fatal("placeholders without a graphics terminal")
	}
	m.gfx = &graphics{cellW: 10, cellH: 20}
	m.gfx.reset()
	if !strings.ContainsFunc(strings.Join(m.cover(m.art, 20, 10), ""), isPlaceholder) {
		t.Fatal("cover not placed for a graphics terminal")
	}
}

func TestHasSixel(t *testing.T) {
	for reply, want := range map[string]bool{
		"\x1b[?62;4;22c": true,
		"\x1b[?4;6c":     false, // a leading 4 is the terminal class
		"\x1b[?62;22c":   false,
		"\x1b[?64;14c":   false,
		"":               false,
		"garbage;4c":     false,
	} {
		if got := hasSixel(reply); got != want {
			t.Errorf("hasSixel(%q) = %t, want %t", reply, got, want)
		}
	}
}

// Cells are rarely exactly twice as tall as wide, so a square cover must be
// fitted into its cells rather than stretched over them.
func TestPlaceKeepsTheCoverSquare(t *testing.T) {
	art := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			art.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	g := &graphics{cellW: 10, cellH: 25} // 6x3 cells are 60x75 pixels
	g.reset()
	g.place(art, 6, 3)
	top, bottom, total := 75, -1, 0
	for r, s := range g.slots {
		for p := range decodeSixel(t, s.strip) {
			if p.Y >= 25 {
				continue // bits past the strip's declared height
			}
			top, bottom, total = min(top, r*25+p.Y), max(bottom, r*25+p.Y), total+1
		}
	}
	if total != 60*60 || top != 7 || bottom != 66 {
		t.Fatalf("drew %d pixels in rows %d..%d, want 3600 in 7..66", total, top, bottom)
	}
}

// encodeSixel draws a whole image at its own size.
func encodeSixel(img image.Image) string {
	return sixelPaletted(quantize(resize(img, img.Bounds().Dx(), img.Bounds().Dy())))
}
