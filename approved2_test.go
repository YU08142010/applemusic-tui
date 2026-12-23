package main

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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
			if e.keys == "g" {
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

func TestArtistPageHasLatestSinglesAndSimilar(t *testing.T) {
	m := featModel(t)
	m, _ = m.openArtist("5")
	one := func(id, kind, title string) engine.Track { return engine.Track{ID: id, Kind: kind, Title: title} }
	page := engine.ArtistPage{
		ID: "5", Name: "Drake",
		Latest:   []engine.Track{one("l1", "album", "Newest")},
		TopSongs: []engine.Track{one("s1", "song", "Hit"), one("s2", "song", "Other")},
		Albums:   []engine.Track{one("a1", "album", "Views")},
		Singles:  []engine.Track{one("g1", "album", "Single One")},
		Similar:  []engine.Track{one("77", "artist", "Future")},
		More:     "/next",
	}
	m = feed(m, artistMsg{id: "5", page: page})
	m.h = 200
	view := screen(m)
	at := -1
	for _, want := range []string{"Latest", "Newest", "Top Songs", "Hit", "Albums", "Views", "Singles", "Single One", "Similar Artists", "Future"} {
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
	if got := ids(); !slices.Equal(got, []string{"l1", "s1", "s2", "a1", "g1", "77"}) {
		t.Fatalf("%q", got)
	}
	// ↵ on the latest opens it, on a song plays from there
	if got, _ := keys(t, m, "enter"); !got.page.open || got.page.opened.ID != "l1" {
		t.Error("latest did not open")
	}
	m.artist.sel = 2
	if !m.playsOnEnter() {
		t.Error("a top song plays")
	}
	if got, cmd := keys(t, m, "enter"); cmd == nil || got.page.open {
		t.Error("top song")
	}
	// albums arriving later leave the cursor on what it was on
	m.artist.sel = 5
	m = feed(m, artistAlbumsMsg{from: m.artist, albums: []engine.Track{one("a2", "album", "More")}})
	if got, ok := m.artist.chosen(); !ok || got.ID != "77" {
		t.Fatalf("cursor moved to %+v", got)
	}
	if got, cmd := keys(t, m, "m"); got.menu != nil || cmd != nil {
		if got.menu != nil && got.menu.song.ID == "77" {
			t.Error("an artist has no song menu")
		}
	}
	if got, _ := keys(t, m, "enter"); got.artist == nil || got.artist.id != "77" {
		t.Error("a similar artist opens their page")
	}
}

func TestSearchSuggestionsWhileTyping(t *testing.T) {
	m := featModel(t)
	m.searchOpen, m.sInput = true, true
	m, cmd := keys(t, m, "h", "o", "t")
	if cmd == nil || m.sQuery != "hot" {
		t.Fatalf("no wait started: %q", m.sQuery)
	}
	// stale waits and replies are dropped
	if _, c := m.Update(sugTickMsg{"ho"}); c != nil {
		t.Error("asked for what is no longer typed")
	}
	if _, c := m.Update(sugTickMsg{"hot"}); c == nil {
		t.Error("did not ask")
	}
	m = feed(m, sugMsg{q: "ho", terms: []string{"house"}})
	if len(m.suggestions()) != 0 {
		t.Fatal("a stale reply was shown")
	}
	m = feed(m, sugMsg{q: "hot", terms: []string{"hotline bling", "hotel california"}})
	has(t, m, "hotline bling", "hotel california")
	down := func() { m, _ = keys(t, m, "down") }
	down()
	down()
	if !m.sInput || m.sSug != 1 {
		t.Fatalf("second suggestion: input %v %d", m.sInput, m.sSug)
	}
	got, cmd := keys(t, m, "enter")
	if got.sQuery != "hotel california" || !got.sBusy || cmd == nil || len(got.suggestions()) != 0 {
		t.Fatalf("%q busy %v", got.sQuery, got.sBusy)
	}
	x, y := find(t, m, "hotline bling")
	next, cmd := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model); got.sQuery != "hotline bling" || cmd == nil {
		t.Fatalf("click: %q", got.sQuery)
	}
	// below the suggestions, a click still lands on its result
	m.sRes = []engine.Track{{ID: "a9", Kind: "artist", Title: "Hothouse"}}
	x, y = find(t, m, "Hothouse")
	next, _ = m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model); got.artist == nil || got.artist.id != "a9" {
		t.Fatal("result click is off")
	}
	// past the last suggestion are the results
	down()
	if m.sInput || m.sSel != 0 {
		t.Fatalf("results: %v %d", m.sInput, m.sSel)
	}
}

func TestReplaySection(t *testing.T) {
	if sec, ok := sectionNamed("replay"); !ok || sec != secReplay || sectionSource[secReplay] != "replay" {
		t.Fatal("no Replay section")
	}
	m := libModel(t, 100, 34)
	items := libItems("song", "Hotline")
	items[0].Group = "Songs"
	artists := libItems("artist", "Drake")
	artists[0].Group = "Artists"
	m = feed(m, libraryListMsg{sec: secReplay, items: append(items, artists...)})
	m.lib.showSection(secReplay)
	m.lib.level, m.lib.sel = levelList, 1
	has(t, m, "1  Hotline", "Artists", "1  Drake")
	got, _ := keys(t, m, "enter")
	if got.artist == nil || got.artist.id != artists[0].ID {
		t.Fatal("an artist of the year opens their page")
	}
}
