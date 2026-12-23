package main

// Sixel artwork: real pixels on terminals that can draw them (foot, among
// others), instead of the half-block mosaic.
//
// Bubble Tea knows nothing about images, so a cover is laid out as placeholder
// characters of exactly its size and swapped out once the frame is assembled.
// Each row of the cover is its own strip, drawn from the end of its line, so a
// line the renderer repaints always puts its part of the image back.

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// placeholderBase starts a private-use plane; one rune per cover row on screen.
// The plane is one the Nerd Fonts leave empty: the explicit mark is U+F0B0C.
const placeholderBase = 0x100000

func isPlaceholder(r rune) bool { return r >= placeholderBase && r <= placeholderBase+0xFFFD }

type coverKey struct {
	img                      image.Image
	cols, rows, cellW, cellH int
}

type graphics struct {
	cellW, cellH int // pixels; zero until the terminal reports them

	slots []slot // this frame's cover rows, indexed by placeholder rune
	cache map[coverKey][]string

	// painted remembers finished lines: a strip is kilobytes long, and most
	// lines are the same from one frame to the next.
	painted map[string]paintedLine

	// frame counts the frames painted; rows is what each screen line has had
	// of covers, and since when.
	frame int
	rows  map[int]shownRow
}

type shownRow struct {
	slots []slot
	at    []int
	since int
}

// A cover is sent with the frames just after its line changed, in case the
// renderer drops some, and now and then after that, in case the terminal was
// cleared behind amtui's back.
const (
	coverHold    = 6
	coverRefresh = 60
)

type paintedLine struct {
	slots     []slot // the placements the line was painted with
	at        []int  // the column of each
	kept, all string // without and with the draw commands
}

type slot struct {
	strip string
	cols  int
}

func (g *graphics) ready() bool { return g != nil && g.cellW > 0 && g.cellH > 0 }

// reset forgets the previous frame's placements.
func (g *graphics) reset() { g.slots = g.slots[:0] }

// place reserves cols×rows cells for img and returns one line per row.
func (g *graphics) place(img image.Image, cols, rows int) []string {
	if img == nil || cols <= 0 || rows <= 0 {
		return nil
	}
	key := coverKey{img, cols, rows, g.cellW, g.cellH}
	strips, ok := g.cache[key]
	if !ok {
		scaled := fit(img, cols*g.cellW, rows*g.cellH)
		for r := range rows {
			strips = append(strips, sixelPaletted(scaled.SubImage(
				image.Rect(0, r*g.cellH, cols*g.cellW, (r+1)*g.cellH)).(*image.Paletted)))
		}
		if g.cache == nil || len(g.cache) >= 64 {
			g.cache = map[coverKey][]string{}
		}
		g.cache[key] = strips
	}
	out := make([]string, rows)
	for r := range out {
		out[r] = strings.Repeat(string(rune(placeholderBase+len(g.slots))), cols)
		g.slots = append(g.slots, slot{strips[r], cols})
	}
	return out
}

// paint takes the placeholders out and, when the line needs it, appends the
// draw commands to it. At other times the cursor only steps over a cover's
// cells, so that a line rewritten for what stands beside the picture leaves the
// picture there.
func (g *graphics) paint(view string) string {
	g.frame++
	if g.rows == nil {
		g.rows = map[int]shownRow{}
	}
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if !strings.ContainsFunc(line, isPlaceholder) {
			delete(g.rows, i)
			continue
		}
		// The same placeholders can stand for another cover in this frame.
		p, ok := g.painted[line]
		if !ok || !slices.Equal(p.slots, g.used(line)) {
			p = g.draw(line)
			if g.painted == nil || len(g.painted) >= 256 {
				g.painted = map[string]paintedLine{}
			}
			g.painted[line] = p
		}
		row, ok := g.rows[i]
		if !ok || !slices.Equal(row.slots, p.slots) || !slices.Equal(row.at, p.at) {
			row = shownRow{p.slots, p.at, g.frame}
			g.rows[i] = row
		}
		lines[i] = p.kept
		if age := g.frame - row.since; age < coverHold || age%coverRefresh == 0 {
			lines[i] = p.all
		}
	}
	return strings.Join(lines, "\n")
}

// draw is a line with covers in it, painted both ways.
func (g *graphics) draw(line string) paintedLine {
	// out wipes a cover's cells before the draw, as old text would show
	// through the margins of a picture; kept steps over them.
	var out, kept, draws strings.Builder
	p := paintedLine{slots: g.used(line)}
	col := 0                // what the line holds so far, in cells
	skipped, spare := 0, -1 // cells stepped over, and a column of text
	runes := []rune(line)
	var held strings.Builder
	flush := func() {
		out.WriteString(held.String())
		kept.WriteString(held.String())
		if spare < 0 && lipgloss.Width(held.String()) > 0 {
			spare = col
		}
		col += lipgloss.Width(held.String())
		held.Reset()
	}
	for j := 0; j < len(runes); {
		r := runes[j]
		if !isPlaceholder(r) {
			held.WriteRune(r)
			j++
			continue
		}
		n := 1
		for j+n < len(runes) && runes[j+n] == r {
			n++
		}
		flush()
		// A clipped cover is left blank: a strip cannot be drawn partly.
		if k := int(r - placeholderBase); k < len(g.slots) && g.slots[k].cols == n {
			// Save cursor, go to the column, draw, restore.
			fmt.Fprintf(&draws, "\x1b7\x1b[%dG%s\x1b8", col+1, g.slots[k].strip)
			fmt.Fprintf(&kept, "\x1b[%dC", n)
			p.at = append(p.at, col)
			skipped += n
		} else {
			kept.WriteString(strings.Repeat(" ", n))
			if spare < 0 {
				spare = col
			}
		}
		out.WriteString(strings.Repeat(" ", n))
		col += n
		j += n
	}
	flush()
	p.kept = kept.String()
	switch {
	case skipped == 0:
	case spare < 0: // nothing but covers: there is nowhere to make up the width
		p.kept = out.String() + draws.String()
	default:
		// The renderer erases to the end of a line it measures as short, which
		// would take the last column. A space written over and over where text
		// comes anyway makes up the cells stepped over.
		p.kept = fmt.Sprintf("\x1b[%dG%s\r", spare+1, strings.Repeat(" \b", skipped)) + p.kept
	}
	p.all = out.String() + draws.String()
	return p
}

// transparent is the palette index of pixels sixel output leaves untouched; quantize
// never uses it.
const transparent = 255

// fit scales img into the middle of a w×h canvas without changing its shape.
func fit(img image.Image, w, h int) *image.Paletted {
	b := img.Bounds()
	iw, ih := w, max(1, w*b.Dy()/b.Dx())
	if ih > h {
		iw, ih = max(1, h*b.Dx()/b.Dy()), h
	}
	art := quantize(resize(img, iw, ih))
	palette := make(color.Palette, transparent+1)
	for i := range palette {
		palette[i] = color.RGBA{}
	}
	copy(palette, art.Palette)
	out := image.NewPaletted(image.Rect(0, 0, w, h), palette)
	for i := range out.Pix {
		out.Pix[i] = transparent
	}
	left, top := (w-iw)/2, (h-ih)/2
	for y := range ih {
		copy(out.Pix[out.PixOffset(left, top+y):], art.Pix[art.PixOffset(0, y):art.PixOffset(iw, y)])
	}
	return out
}

// used lists the placements whose placeholders appear on line.
func (g *graphics) used(line string) []slot {
	var out []slot
	last := rune(0)
	for _, r := range line {
		if r != last && isPlaceholder(r) {
			if k := int(r - placeholderBase); k < len(g.slots) {
				out = append(out, g.slots[k])
			}
		}
		last = r
	}
	return out
}

// resize averages the source pixels under each destination pixel.
func resize(src image.Image, w, h int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	span := func(i, n, size int) (int, int) {
		lo := i * size / n
		return lo, max(lo+1, (i+1)*size/n)
	}
	for y := range h {
		y0, y1 := span(y, h, b.Dy())
		for x := range w {
			x0, x1 := span(x, w, b.Dx())
			var r, g, bl, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, _ := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, n = r+cr>>8, g+cg>>8, bl+cb>>8, n+1
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255})
		}
	}
	return dst
}

type bucket struct {
	key              int
	rgb              [3]int // average colour
	count            int
	sumR, sumG, sumB int
}

// quantize reduces img to at most 255 colours by median cut.
func quantize(img *image.RGBA) *image.Paletted {
	keyOf := func(c color.RGBA) int { return int(c.R>>3)<<10 | int(c.G>>3)<<5 | int(c.B>>3) }
	var hist [1 << 15]bucket
	b := img.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := img.RGBAAt(x, y)
			h := &hist[keyOf(c)]
			h.count++
			h.sumR, h.sumG, h.sumB = h.sumR+int(c.R), h.sumG+int(c.G), h.sumB+int(c.B)
		}
	}
	var all []*bucket
	for k := range hist {
		if h := &hist[k]; h.count > 0 {
			h.key = k
			h.rgb = [3]int{h.sumR / h.count, h.sumG / h.count, h.sumB / h.count}
			all = append(all, h)
		}
	}

	// widest returns the channel a box spreads furthest along, and how far.
	widest := func(box []*bucket) (ch, spread int) {
		for c := range 3 {
			lo, hi := 255, 0
			for _, h := range box {
				lo, hi = min(lo, h.rgb[c]), max(hi, h.rgb[c])
			}
			if hi-lo > spread {
				ch, spread = c, hi-lo
			}
		}
		return ch, spread
	}
	boxes := [][]*bucket{all}
	for len(boxes) < 255 {
		best, bestScore, bestCh := -1, 0, 0
		for i, box := range boxes {
			if len(box) < 2 {
				continue
			}
			ch, spread := widest(box)
			total := 0
			for _, h := range box {
				total += h.count
			}
			if score := (spread + 1) * total; score > bestScore {
				best, bestScore, bestCh = i, score, ch
			}
		}
		if best < 0 {
			break
		}
		box := boxes[best]
		slices.SortFunc(box, func(a, b *bucket) int { return a.rgb[bestCh] - b.rgb[bestCh] })
		total, half, cut := 0, 0, 1
		for _, h := range box {
			total += h.count
		}
		for i, h := range box[:len(box)-1] {
			half += h.count
			cut = i + 1
			if half*2 >= total {
				break
			}
		}
		boxes[best] = box[:cut]
		boxes = append(boxes, box[cut:])
	}

	var index [1 << 15]uint8
	palette := make(color.Palette, len(boxes))
	for i, box := range boxes {
		var r, g, bl, n int
		for _, h := range box {
			r, g, bl, n = r+h.sumR, g+h.sumG, bl+h.sumB, n+h.count
			index[h.key] = uint8(i)
		}
		palette[i] = color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255}
	}
	out := image.NewPaletted(b, palette)
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetColorIndex(x, y, index[keyOf(img.RGBAAt(x, y))])
		}
	}
	return out
}

// sixelPaletted writes img as one sixel sequence: six pixel rows per band, one
// pass over the band per colour, repeated characters run-length encoded.
func sixelPaletted(img *image.Paletted) string {
	r := img.Bounds()
	w := r.Dx()
	var out strings.Builder
	fmt.Fprintf(&out, "\x1bP0;1q\"1;1;%d;%d", w, r.Dy())

	var used [256]bool
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := img.ColorIndexAt(x, y)
			_, _, _, a := img.Palette[i].RGBA()
			used[i] = a != 0
		}
	}
	for i, c := range img.Palette {
		if used[i] {
			cr, cg, cb, _ := c.RGBA()
			pc := func(v uint32) uint32 { return (v*100 + 0x7fff) / 0xffff }
			fmt.Fprintf(&out, "#%d;2;%d;%d;%d", i, pc(cr), pc(cg), pc(cb))
		}
	}

	var rows [256][]byte
	for y := r.Min.Y; y < r.Max.Y; y += 6 {
		var order []uint8
		for x := range w {
			for k := 0; k < 6 && y+k < r.Max.Y; k++ {
				i := img.ColorIndexAt(r.Min.X+x, y+k)
				if !used[i] {
					continue
				}
				if rows[i] == nil {
					rows[i] = make([]byte, w)
					order = append(order, i)
				}
				rows[i][x] |= 1 << k
			}
		}
		for n, i := range order {
			if n > 0 {
				out.WriteByte('$')
			}
			fmt.Fprintf(&out, "#%d", i)
			for x := 0; x < w; {
				run := 1
				for x+run < w && rows[i][x+run] == rows[i][x] {
					run++
				}
				ch := 63 + rows[i][x]
				if run > 3 {
					fmt.Fprintf(&out, "!%d%c", run, ch)
				} else {
					for range run {
						out.WriteByte(ch)
					}
				}
				x += run
			}
			rows[i] = nil
		}
		out.WriteByte('-')
	}
	out.WriteString("\x1b\\")
	return out.String()
}

// hasSixel reads a primary device attributes reply, ESC [ ? 62 ; 4 ; … c,
// where attribute 4 means sixel.
func hasSixel(reply string) bool {
	_, rest, ok := strings.Cut(reply, "\x1b[?")
	if !ok {
		return false
	}
	attrs, _, ok := strings.Cut(rest, "c")
	if !ok {
		return false
	}
	list := strings.Split(attrs, ";")
	// The first number is the terminal class, not a feature.
	return slices.Contains(list[1:], "4")
}
