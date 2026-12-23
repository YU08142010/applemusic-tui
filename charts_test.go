package main

import (
	"image"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func chartsModel(t *testing.T, w, h int) model {
	t.Helper()
	m := libModel(t, w, h)
	item := func(id, title, kind, group, by string) engine.LibraryItem {
		return engine.LibraryItem{Track: engine.Track{ID: id, Title: title, Kind: kind, Artist: by, Art: "https://x/" + id + "/{w}x{h}.jpg"}, Group: group}
	}
	m = feed(m, libraryListMsg{sec: secCharts, items: []engine.LibraryItem{
		item("1", "Hit One", "song", "Songs", "Ann"), item("2", "Hit Two", "song", "Songs", "Bob"),
		item("al", "Big Album", "album", "Albums", "Cat"), item("pl", "Winter Hits", "playlist", "Playlists", "Apple Music")}})
	x, y := find(t, m, "Charts")
	return click(m, x, y)
}

func TestChartsAreCoversNotSongs(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {160, 45}} {
		m := chartsModel(t, size[0], size[1])
		m, _ = typeKeys(t, m, "enter")
		has(t, m, "Top Songs", "2 songs", "░░░░")
		if strings.Contains(screen(m), "Hit One") {
			t.Fatalf("songs listed flat\n%s", screen(m))
		}
		for _, want := range []string{"Big Album", "Winter Hits"} {
			m, _ = typeKeys(t, m, "down")
			has(t, m, want)
		}
		if s := screen(m); strings.Index(s, "Albums ─") > strings.Index(s, "Playlists ─") {
			t.Fatalf("albums come first\n%s", s)
		}
	}
}

func TestTopSongsOpenLikeAnAlbum(t *testing.T) {
	m := chartsModel(t, 160, 45)
	m, _ = typeKeys(t, m, "enter")
	m, _ = typeKeys(t, m, "enter")
	has(t, m, "‹ Top Songs · 2 songs", "[ ▶ Play ]", "⇄ Shuffle", "1  Hit One — Ann", "2  Hit Two — Bob")
	m, cmd := typeKeys(t, m, "down", "down", "enter")
	if cmd == nil || m.loading != "Hit Two" || m.source != "Top Songs" {
		t.Errorf("%q %q", m.loading, m.source)
	}
	if m, _ = typeKeys(t, m, "esc"); m.lib.level != levelList {
		t.Error("esc goes back to the charts")
	}
}

func TestPlayNextFromTheTopSongsRow(t *testing.T) {
	m := chartsModel(t, 160, 45)
	m, _ = typeKeys(t, m, "enter")
	m, cmd := typeKeys(t, m, "A")
	if cmd == nil || m.note != "playing next: Top Songs" {
		t.Errorf("%q", m.note)
	}
}

func TestChartClickAndFilter(t *testing.T) {
	m := chartsModel(t, 160, 45)
	x, y := find(t, m, "Big Album")
	m = click(m, x, y)
	if m.lib.level != levelOpen || m.lib.opened.ID != "al" {
		t.Fatalf("clicked %q", m.lib.opened.ID)
	}
	m, _ = typeKeys(t, m, "esc", "f", "b", "i", "g")
	has(t, m, "Big Album")
	if strings.Contains(screen(m), "Top 100") {
		t.Error("not filtered")
	}
}

func TestChartCoversLoadWhenSeen(t *testing.T) {
	m := chartsModel(t, 70, 22)
	m.lib.covers = map[string]image.Image{}
	if m.chartCovers() == nil || len(m.lib.covers) == 0 || len(m.lib.covers) >= 3 {
		t.Fatalf("asked for %d", len(m.lib.covers))
	}
	if m.chartCovers() != nil {
		t.Error("asked twice")
	}
	m = feed(m, chartCoverMsg{"chart-songs", image.NewRGBA(image.Rect(0, 0, 4, 4))})
	if m.lib.covers["chart-songs"] == nil {
		t.Error("cover not kept")
	}
}

func TestLiveStationShowsItsCoverNotLyrics(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {160, 45}} {
		m := featModel(t)
		m.w, m.h = size[0], size[1]
		m.st.Live = true
		m.st.Now = engine.Track{ID: "ra.1", Title: "Apple Music 1"}
		m.lyFor, m.lyBusy = "ra.1", false
		has(t, m, "● LIVE", "Apple Music 1", "RADIO")
		if s := screen(m); strings.Contains(s, "LYRICS") || strings.Contains(s, "no lyrics") {
			t.Fatal(s)
		}
		m.art = image.NewRGBA(image.Rect(0, 0, 4, 4))
		has(t, m, "● LIVE")
		if strings.Count(screen(m), "\n")+1 != size[1] {
			t.Error("height")
		}
	}
}

func TestNoLyricsLookupForALiveStream(t *testing.T) {
	m := featModel(t)
	m.lyFor = ""
	st := engine.State{Authed: true, Live: true, Playing: true, Now: engine.Track{ID: "ra.1", Title: "Apple Music 1"}}
	next, _ := m.Update(stateMsg{st: st})
	if m = next.(model); m.lyBusy || len(m.ly.Lines) != 0 {
		t.Error("a lookup was made")
	}
}

func TestChartRankingsComeAfterTopSongs(t *testing.T) {
	var l libraryView
	entry := func(kind, group, title string) libEntry {
		return libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{Kind: kind, Title: title}}, head: group}
	}
	got := l.gatherCharts([]libEntry{
		entry("song", "Songs", "Hit"), entry("playlist", "Playlists", "Winter Hits"),
		entry("album", "Albums", "Big Album"), entry("playlist", "City Charts", "Top 25: Osaka"),
		entry("playlist", "Daily Top 100", "Top 100: Global")})
	var order []string
	for _, e := range got {
		order = append(order, e.head+"/"+e.Title)
	}
	want := "Songs/Top Songs, Daily Top 100/Top 100: Global, City Charts/Top 25: Osaka, Albums/Big Album, Playlists/Winter Hits"
	if s := strings.Join(order, ", "); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}
