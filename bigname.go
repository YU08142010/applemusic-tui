package main

// An artist's name in letters several rows tall, drawn from a font into half
// blocks, two pixels to a cell.

import (
	"image"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	bigLatinPx = 11
	bigOtherPx = 14 // kana and kanji have too many strokes to go smaller
	bigBase    = 14 // pixel row the letters stand on
	bigHeight  = 20
	bigInk     = 100 // how much of a pixel a letter has to cover to light it
)

// bigName draws name no wider than w, or returns nil if it does not fit or a
// letter is in no font here.
func bigName(name string, w int) []string {
	if strings.TrimSpace(name) == "" || w <= 0 {
		return nil
	}
	img := image.NewGray(image.Rect(0, 0, w, bigHeight))
	d := font.Drawer{Dst: img, Src: image.White, Dot: fixed.P(0, bigBase)}
	faces := map[int]font.Face{}
	for _, r := range name {
		size := bigLatinPx
		f := goBold()
		if r != ' ' {
			if f = fontFor(r); f == nil {
				return nil
			}
			if f != goBold() {
				size = bigOtherPx
			}
		}
		face := faces[size]
		if r == ' ' || face == nil || size == bigOtherPx {
			var err error
			face, err = opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
			if err != nil {
				return nil
			}
			faces[size] = face
		}
		d.Face = face
		advance, ok := face.GlyphAdvance(r)
		if !ok || (d.Dot.X+advance).Ceil() > w {
			return nil
		}
		d.DrawString(string(r))
	}

	width := d.Dot.X.Ceil()
	var lines []string
	for y := 0; y < bigHeight; y += 2 {
		var b strings.Builder
		for x := range width {
			top, bottom := img.GrayAt(x, y).Y > bigInk, img.GrayAt(x, y+1).Y > bigInk
			switch {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		if line := b.String(); len(lines) > 0 || strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
