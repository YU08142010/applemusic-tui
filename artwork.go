package main

import (
	"context"
	"image"
	_ "image/jpeg" // Apple serves JPEG artwork
	_ "image/png"  // …but decode PNG too rather than fail
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// artworkPx is the fetch size, and so the ceiling on the cover's detail: a
// cover of N columns samples N pixels across and 2N down. The cover grows with
// the panel, so this has to cover a tall terminal, not just a 24-column stamp.
const artworkPx = 640

// artworkTimeout bounds the cover fetch; artwork is decoration, never a stall.
const artworkTimeout = 5 * time.Second

// artworkPlaceholder matches anything still in braces after the substitutions
// below.
var artworkPlaceholder = regexp.MustCompile(`\{[^{}]*\}`)

// artworkURL fills MusicKit's placeholders. An empty template stays empty so
// callers can treat "" as "no artwork".
//
// Apple hands out two shapes of template: `{w}x{h}bb.jpg`, with the crop code
// and format already baked in, and `{w}x{h}{c}.{f}`, where both are left to the
// caller. Filling only {w}, {h} and {f} leaves a literal {c} in the URL, and
// mzstatic answers that with 400 and a JSON body — which decodes to no image,
// so the cover silently comes up blank while the baked-in ones work.
//
// Any leftover placeholder is dropped rather than guessed at: Apple serves
// `128x128.jpg` with no crop code perfectly well, so removing an unknown one
// yields a URL that works, and a placeholder Apple adds later fails the same
// safe way instead of 400ing.
func artworkURL(template string, px int) string {
	if template == "" {
		return ""
	}
	s := strconv.Itoa(px)
	// {f} is replaced rather than dropped — losing it would leave a URL ending
	// in a bare dot.
	r := strings.NewReplacer("{w}", s, "{h}", s, "{f}", "jpg")
	return artworkPlaceholder.ReplaceAllString(r.Replace(template), "")
}

func fetchArtwork(ctx context.Context, url string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	img, _, err := image.Decode(resp.Body)
	return img, err
}

// artCache keeps the last few decoded covers so switching back and forth in a
// queue does not refetch. ponytail: insertion-order eviction, not true LRU —
// the working set is a handful of tracks.
type artCache struct {
	max   int
	order []string
	items map[string]image.Image
}

func newArtCache(max int) *artCache {
	return &artCache{max: max, items: map[string]image.Image{}}
}

// get and put are nil-safe: artwork is decoration, so a model built without a
// cache (tests, future entry points) just goes uncached instead of crashing.
func (c *artCache) get(key string) (image.Image, bool) {
	if c == nil {
		return nil, false
	}
	img, ok := c.items[key]
	return img, ok
}

func (c *artCache) put(key string, img image.Image) {
	if c == nil || c.max <= 0 {
		return
	}
	if c.items == nil {
		c.items = map[string]image.Image{}
	}
	if _, ok := c.items[key]; ok {
		return
	}
	if len(c.order) >= c.max {
		delete(c.items, c.order[0])
		c.order = c.order[1:]
	}
	c.order = append(c.order, key)
	c.items[key] = img
}

// drawnArt keeps the half blocks of the last covers drawn: making them takes a
// good part of a frame's time. Only the drawing of the screen touches it.
var drawnArt = map[coverKey][]string{}

// renderArtwork is artBlocks, made once for a cover and a size.
func renderArtwork(img image.Image, w, h int) []string {
	if img == nil || w <= 0 || h <= 0 {
		return nil
	}
	key := coverKey{img: img, cols: w, rows: h}
	rows, ok := drawnArt[key]
	if !ok {
		if len(drawnArt) >= 64 {
			clear(drawnArt)
		}
		rows = artBlocks(img, w, h)
		drawnArt[key] = rows
	}
	return slices.Clone(rows) // callers may write over a row
}

// artBlocks draws img into w columns and h rows using the upper half block:
// the glyph's foreground paints the upper pixel and its background the lower
// one, so every cell carries two vertical pixels.
func artBlocks(img image.Image, w, h int) []string {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil
	}
	sample := func(cx, cy int) lipgloss.Color {
		x := b.Min.X + cx*b.Dx()/w
		y := b.Min.Y + cy*b.Dy()/(h*2)
		r, g, bl, _ := img.At(x, y).RGBA()
		return lipgloss.Color("#" +
			hex2(uint8(r>>8)) + hex2(uint8(g>>8)) + hex2(uint8(bl>>8)))
	}
	rows := make([]string, h)
	for row := 0; row < h; row++ {
		var sb strings.Builder
		for col := 0; col < w; col++ {
			top := sample(col, row*2)
			bottom := sample(col, row*2+1)
			sb.WriteString(lipgloss.NewStyle().
				Foreground(top).Background(bottom).Render("▀"))
		}
		rows[row] = sb.String()
	}
	return rows
}

func hex2(v uint8) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>4], digits[v&0x0F]})
}
