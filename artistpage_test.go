package main

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func queenPage() *artistView {
	p := engine.ArtistPage{ID: "1", Name: "Queen", Art: "https://x/{w}x{h}.jpg",
		Bio: strings.Repeat("For Queen, rock was merely a jumping-off point. ", 20)}
	for _, n := range []string{"Bohemian Rhapsody", "Don't Stop Me Now", "Another One Bites the Dust"} {
		p.TopSongs = append(p.TopSongs, engine.Track{ID: n, Title: n, Kind: "song", Duration: 3 * time.Minute})
	}
	p.Albums = []engine.Track{{ID: "o", Title: "A Night at the Opera", Album: "1975", Kind: "album"},
		{ID: "w", Title: "News of the World", Album: "1977", Kind: "album"}}
	a := &artistView{id: "1", loading: true}
	a.update(artistMsg{id: "1", page: p})
	return a
}

func shown(t *testing.T, a *artistView, w, h int) string {
	t.Helper()
	out := model{}.artistPanel(a, w, h)
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Errorf("%dx%d: %d lines", w, h, len(lines))
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Errorf("%dx%d: line %d is %d wide", w, h, i, got)
		}
	}
	return ansi.Strip(out)
}

func TestArtistPageShowsEverything(t *testing.T) {
	out := shown(t, queenPage(), 80, 80)
	for _, want := range []string{"‹ back", "░", "▀", "For Queen", "…", "Top Songs", "▸  1  Bohemian Rhapsody", "3:00", "Albums", "A Night at the Opera", "1975"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Index(out, "Top Songs") > strings.Index(out, "Albums") {
		t.Error("albums come first")
	}
}

func TestArtistPageScrollsToTheSelection(t *testing.T) {
	for _, size := range [][2]int{{49, 20}, {120, 45}, {30, 8}} {
		a := queenPage()
		rows := []string{"Bohemian", "Don't Stop", "Another One", "A Night", "News of"}
		for i := 0; i < len(rows)+2; i++ {
			want := rows[min(i, len(rows)-1)]
			if out := shown(t, a, size[0], size[1]); !strings.Contains(out, "▸") || !strings.Contains(out, want) {
				t.Errorf("%v: %q is out of sight\n%s", size, want, out)
			}
			a.move(1)
		}
		for range rows {
			a.move(-1)
		}
		if out := shown(t, a, size[0], size[1]); !strings.Contains(out, "Bohemian") {
			t.Errorf("%v: did not come back\n%s", size, out)
		}
	}
}

func TestArtistPageShowsThePhoto(t *testing.T) {
	a := queenPage()
	a.update(artistPhotoMsg{id: "1", img: image.NewRGBA(image.Rect(0, 0, 8, 8))})
	// the albums below have placeholders of their own
	out := shown(t, a, 49, 60)
	if photo, _, _ := strings.Cut(out, "Top Songs"); strings.Contains(photo, "░") {
		t.Errorf("still the placeholder:\n%s", out)
	}
}

func TestArtistPageChoosing(t *testing.T) {
	a := queenPage()
	a.move(-1)
	if got, ok := a.chosen(); !ok || got.Title != "Bohemian Rhapsody" {
		t.Errorf("%v %v", got, ok)
	}
	for range 3 {
		a.move(1)
	}
	if got, ok := a.chosen(); !ok || got.ID != "o" || got.Kind != "album" {
		t.Errorf("%v %v", got, ok)
	}
	empty := &artistView{id: "2", loading: true}
	if _, ok := empty.chosen(); ok {
		t.Error("chose something while loading")
	}
}

func TestArtistPageWaitsAndFails(t *testing.T) {
	a := &artistView{id: "2", loading: true}
	if out := shown(t, a, 60, 20); !strings.Contains(out, "loading artist") {
		t.Errorf("no spinner:\n%s", out)
	}
	a.update(artistMsg{id: "other", page: engine.ArtistPage{Name: "Someone"}})
	if !a.loading {
		t.Error("took the answer for another artist")
	}
	a.update(artistMsg{id: "2", err: errors.New("artist not found")})
	if out := shown(t, a, 60, 20); !strings.Contains(out, "artist not found") {
		t.Errorf("no reason:\n%s", out)
	}
}

func TestArtistPageWithANameTooBigToDraw(t *testing.T) {
	a := queenPage()
	a.page.Name = "A Very Long Artist Name Indeed"
	if out := shown(t, a, 40, 60); !strings.Contains(out, a.page.Name) {
		t.Errorf("no name:\n%s", out)
	}
}
