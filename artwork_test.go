package main

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/lyrics"
)

func solidImage(w, h int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestArtworkURLSubstitutesSize(t *testing.T) {
	got := artworkURL("https://example.com/img/{w}x{h}bb.jpg", 128)
	want := "https://example.com/img/128x128bb.jpg"
	if got != want {
		t.Errorf("artworkURL() = %q, want %q", got, want)
	}
	if got := artworkURL("", 128); got != "" {
		t.Errorf("artworkURL(\"\") = %q, want \"\"", got)
	}
}

func TestRenderArtworkGeometry(t *testing.T) {
	img := solidImage(64, 64, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	rows := renderArtwork(img, 10, 5)
	if len(rows) != 5 {
		t.Fatalf("len(rows) = %d, want 5", len(rows))
	}
	for i, r := range rows {
		if w := lipgloss.Width(r); w != 10 {
			t.Errorf("row %d width = %d, want 10", i, w)
		}
	}
}

func TestRenderArtworkUsesHalfBlocks(t *testing.T) {
	img := solidImage(8, 8, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	rows := renderArtwork(img, 4, 2)
	if !strings.Contains(rows[0], "▀") {
		t.Errorf("row does not use the half-block glyph: %q", rows[0])
	}
}

func TestRenderArtworkRejectsDegenerateSizes(t *testing.T) {
	img := solidImage(8, 8, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	if got := renderArtwork(img, 0, 4); got != nil {
		t.Errorf("renderArtwork(w=0) = %v, want nil", got)
	}
	if got := renderArtwork(img, 4, 0); got != nil {
		t.Errorf("renderArtwork(h=0) = %v, want nil", got)
	}
	if got := renderArtwork(nil, 4, 4); got != nil {
		t.Errorf("renderArtwork(nil) = %v, want nil", got)
	}
}

func TestArtworkCacheEvictsOldest(t *testing.T) {
	c := newArtCache(2)
	a := solidImage(2, 2, color.RGBA{R: 1, A: 255})
	b := solidImage(2, 2, color.RGBA{R: 2, A: 255})
	d := solidImage(2, 2, color.RGBA{R: 3, A: 255})

	c.put("a", a)
	c.put("b", b)
	if _, ok := c.get("a"); !ok {
		t.Error("a evicted too early")
	}
	c.put("d", d)
	if _, ok := c.get("a"); ok {
		t.Error("a should have been evicted")
	}
	if _, ok := c.get("d"); !ok {
		t.Error("d missing from the cache")
	}
}

func TestArtworkCacheNilIsSafe(t *testing.T) {
	var c *artCache
	c.put("a", solidImage(2, 2, color.RGBA{R: 1, A: 255})) // must not panic
	if _, ok := c.get("a"); ok {
		t.Error("nil cache reported a hit")
	}
}

// The player bar has the cover, so the lyrics have their whole panel.
func TestLyricsPanelHasNoCover(t *testing.T) {
	m := model{
		w: 120, h: 35, phase: phaseReady, st: demoState(),
		art: solidImage(32, 32, color.RGBA{200, 40, 40, 255}),
		ly:  lyrics.Lyrics{Lines: []lyrics.Line{{Text: "UNIQUELYRICLINE"}}},
	}
	with := m.lyricsPanel(80, 20)
	m.art = nil
	if without := m.lyricsPanel(80, 20); with != without {
		t.Errorf("the cover still changes the panel:\n%s", with)
	}
}

func TestArtworkURLFillsAppleSecondTemplateShape(t *testing.T) {
	// Apple hands out two shapes. The one with the crop code and format left to
	// the caller was not handled: {c} survived into the URL and mzstatic
	// answered 400 with JSON, which decodes to no image — so those covers came
	// up blank while the baked-in ones worked.
	got := artworkURL("https://example.com/img/{w}x{h}{c}.{f}", 128)
	if strings.ContainsAny(got, "{}") {
		t.Fatalf("artworkURL left a placeholder in %q", got)
	}
	if want := "https://example.com/img/128x128.jpg"; got != want {
		t.Errorf("artworkURL = %q, want %q", got, want)
	}
}

func TestArtworkURLLeavesNoPlaceholderBehind(t *testing.T) {
	// Whatever Apple adds next must degrade to a URL that still loads, not to a
	// 400. Every one of these is a real or plausible template shape.
	for _, template := range []string{
		"https://example.com/{w}x{h}bb.jpg",
		"https://example.com/{w}x{h}{c}.{f}",
		"https://example.com/{w}x{h}{c}bb.{f}",
		"https://example.com/{w}x{h}{unknown}.{f}",
		"https://example.com/{w}x{h}.jpg",
	} {
		got := artworkURL(template, 64)
		if strings.ContainsAny(got, "{}") {
			t.Errorf("%q -> %q still carries a placeholder", template, got)
		}
		if !strings.Contains(got, "64x64") {
			t.Errorf("%q -> %q lost the size", template, got)
		}
		if strings.HasSuffix(got, ".") {
			t.Errorf("%q -> %q ends in a bare dot", template, got)
		}
	}
}
