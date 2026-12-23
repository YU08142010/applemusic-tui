package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func labels(m model) []string {
	var out []string
	for _, e := range m.menu.entries(m) {
		out = append(out, e.label)
	}
	return out
}

func TestGoIsPartOfTheSongMenu(t *testing.T) {
	m := featModel(t)
	m.selIdx = 3
	if got, _ := keys(t, m, "g"); got.menu != nil {
		t.Fatal("g does nothing now")
	}
	m, _ = keys(t, m, "m")
	if got := labels(m); !slices.Equal(got[:3], []string{"Go to Album", "Go to Artist", ""}) || got[3] != "Add to Library" {
		t.Fatalf("%q", got)
	}
	// the rule is stepped over
	if got, _ := keys(t, m, "down", "down"); got.menu.sel != 3 {
		t.Errorf("down: %d", got.menu.sel)
	}
	if got, _ := keys(t, m, "down", "down", "up"); got.menu.sel != 1 {
		t.Errorf("up: %d", got.menu.sel)
	}
	links := engine.SongLinks{Album: engine.Track{ID: "70", Kind: "album", Title: "Album"}, ArtistID: "700"}
	for row, artist := range []bool{false, true} {
		x := m
		if row == 1 {
			x, _ = keys(t, x, "down")
		}
		x, cmd := keys(t, x, "enter")
		if x.menu != nil || cmd == nil {
			t.Fatalf("row %d: nothing asked", row)
		}
		x = feed(x, songLinksMsg{links: links, artist: artist})
		if artist && (x.artist == nil || x.artist.id != "700") {
			t.Error("no artist page")
		}
		if !artist && (!x.page.open || x.page.opened.ID != "70") {
			t.Error("no album page")
		}
	}
	for _, s := range helpSections {
		for _, e := range s.entries {
			if e.keys == "g" && e.action != "player / library" {
				t.Error("help still lists g")
			}
		}
	}
}

func TestRecentlyPlayedHasSongsFirst(t *testing.T) {
	m := libModel(t, 100, 34)
	items := libItems("song", "Zulu", "Alpha")
	items[0].Group, items[1].Group = "Songs", "Songs"
	mix := libItems("playlist", "Mix")
	mix[0].Group = "Albums & Playlists"
	m = feed(m, libraryListMsg{sec: secRecent, items: append(items, mix...)})
	m.lib.showSection(secRecent)
	m.lib.level = levelList
	has(t, m, "Songs", "Albums & Playlists", "Zulu")
	if got := titles(m.lib.lists[secRecent]); !slices.Equal(got, []string{"Zulu", "Alpha", "Mix"}) {
		t.Fatalf("%q", got)
	}
}

func TestArtistPageHasSinglesUnderAlbums(t *testing.T) {
	m := featModel(t)
	m, _ = m.openArtist("5")
	one := func(id, kind, title string) engine.Track { return engine.Track{ID: id, Kind: kind, Title: title} }
	page := engine.ArtistPage{
		ID: "5", Name: "Drake",
		TopSongs: []engine.Track{one("s1", "song", "Hit"), one("s2", "song", "Other")},
		Albums:   []engine.Track{one("a1", "album", "Views")},
		Singles:  []engine.Track{one("g1", "album", "Single One")},
		More:     "/next",
	}
	m = feed(m, artistMsg{id: "5", page: page})
	m.h = 200
	view := screen(m)
	at := -1
	for _, want := range []string{"Top Songs", "Hit", "Albums", "Views", "Singles", "Single One"} {
		i := strings.Index(view[at+1:], want)
		if i < 0 {
			t.Fatalf("no %q in order on\n%s", want, view)
		}
		at += 1 + i
	}
	ids := func() (out []string) {
		for _, x := range m.artist.items() {
			out = append(out, x.ID)
		}
		return
	}
	if got := ids(); !slices.Equal(got, []string{"s1", "s2", "a1", "g1"}) {
		t.Fatalf("%q", got)
	}
	// ↵ on a top song plays from there
	m.artist.sel = 1
	if !m.playsOnEnter() {
		t.Error("a top song plays")
	}
	if got, cmd := keys(t, m, "enter"); cmd == nil || got.page.open {
		t.Error("top song")
	}
	// albums arriving later leave the cursor on the single it was on
	m.artist.sel = 3
	m = feed(m, artistAlbumsMsg{from: m.artist, albums: []engine.Track{one("a2", "album", "More")}})
	if got, ok := m.artist.chosen(); !ok || got.ID != "g1" {
		t.Fatalf("cursor moved to %+v", got)
	}
}

func TestReplayIsNoSection(t *testing.T) {
	if _, ok := sectionNamed("Replay"); ok {
		t.Fatal("Replay is still a section")
	}
}
