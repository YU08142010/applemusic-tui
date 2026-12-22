package main

// Generated covers for playlists that have no artwork: a big initial on a
// coloured gradient, the colour chosen by the name.

import (
	"context"
	"hash/fnv"
	"image"
	"image/color"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// coverColors are gradient ends, dark enough for a white letter.
var coverColors = [][2]color.RGBA{
	{{230, 57, 70, 255}, {128, 14, 46, 255}},  // red
	{{232, 121, 34, 255}, {140, 47, 10, 255}}, // orange
	{{34, 160, 94, 255}, {8, 82, 66, 255}},    // green
	{{20, 148, 166, 255}, {12, 62, 104, 255}}, // teal
	{{56, 108, 224, 255}, {30, 34, 120, 255}}, // blue
	{{134, 82, 214, 255}, {62, 24, 112, 255}}, // purple
	{{214, 62, 146, 255}, {112, 18, 92, 255}}, // pink
}

func letterCover(name string, px int) image.Image {
	h := fnv.New32a()
	h.Write([]byte(name))
	c := coverColors[h.Sum32()%uint32(len(coverColors))]
	img := image.NewRGBA(image.Rect(0, 0, px, px))
	span := max(1, 2*px-2)
	mix := func(a, b uint8, t int) uint8 { return uint8(int(a) + (int(b)-int(a))*t/span) }
	for y := range px {
		for x := range px {
			t := x + y
			img.SetRGBA(x, y, color.RGBA{mix(c[0].R, c[1].R, t), mix(c[0].G, c[1].G, t), mix(c[0].B, c[1].B, t), 255})
		}
	}
	drawInitial(img, initial(name))
	return img
}

// initial is the first letter or digit of the name, upper-cased.
func initial(name string) rune {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
	}
	return 0
}

// drawInitial centres r on img, its longer side filling three quarters of it.
// A rune no font here can draw leaves the plain gradient.
func drawInitial(img *image.RGBA, r rune) {
	f := fontFor(r)
	if f == nil {
		return
	}
	px := img.Bounds().Dx()
	face := func(size float64) (font.Face, fixed.Rectangle26_6, bool) {
		fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
		if err != nil {
			return nil, fixed.Rectangle26_6{}, false
		}
		box, _, ok := fc.GlyphBounds(r)
		return fc, box, ok
	}
	_, box, ok := face(float64(px))
	longest := max(box.Max.X-box.Min.X, box.Max.Y-box.Min.Y)
	if !ok || longest <= 0 {
		return
	}
	fc, box, ok := face(float64(px) * float64(px) * 0.75 * 64 / float64(longest))
	if !ok {
		return
	}
	mid := fixed.I(px) / 2
	d := font.Drawer{Dst: img, Src: image.White, Face: fc,
		Dot: fixed.Point26_6{X: mid - (box.Min.X+box.Max.X)/2, Y: mid - (box.Min.Y+box.Max.Y)/2}}
	d.DrawString(string(r))
}

// fontListTimeout bounds fc-list; a cover is decoration, never a stall.
const fontListTimeout = 3 * time.Second

// systemFonts lists installed TrueType fonts that cover Japanese, bold first.
var systemFonts = sync.OnceValue(func() []*sfnt.Font {
	ctx, cancel := context.WithTimeout(context.Background(), fontListTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-list", ":lang=ja:fontformat=TrueType",
		"-f", "%{style}\t%{file}\n").Output()
	if err != nil {
		return nil
	}
	var bold, rest []string
	for _, line := range strings.Split(string(out), "\n") {
		style, path, ok := strings.Cut(line, "\t")
		switch {
		case !ok:
		case strings.HasPrefix(style, "Bold"):
			bold = append(bold, path)
		default:
			rest = append(rest, path)
		}
	}
	var fonts []*sfnt.Font
	for _, p := range append(bold, rest...) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if c, err := sfnt.ParseCollection(data); err == nil {
			if f, err := c.Font(0); err == nil {
				fonts = append(fonts, f)
			}
		}
		if len(fonts) == 3 {
			break
		}
	}
	return fonts
})

var goBold = sync.OnceValue(func() *sfnt.Font {
	f, _ := sfnt.Parse(gobold.TTF)
	return f
})

// fontFor is the built-in bold face, or an installed one for runes it lacks.
func fontFor(r rune) *sfnt.Font {
	has := func(f *sfnt.Font) bool {
		var b sfnt.Buffer
		i, err := f.GlyphIndex(&b, r)
		return err == nil && i != 0
	}
	if r == 0 {
		return nil
	}
	if f := goBold(); f != nil && has(f) {
		return f
	}
	for _, f := range systemFonts() {
		if has(f) {
			return f
		}
	}
	return nil
}
