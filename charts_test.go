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
	item := func(id, title, group string) engine.LibraryItem {
		return engine.LibraryItem{Track: engine.Track{ID: id, Title: title, Kind: "playlist", Artist: "Apple Music", Art: "https://x/" + id + "/{w}x{h}.jpg"}, Group: group}
	}
	m = feed(m, libraryListMsg{sec: secCharts, items: []engine.LibraryItem{
		item("g", "Top 100: Global", "Daily Top 100"), item("b", "Top 100: Brazil", "Daily Top 100"),
		item("o", "Top 25: Osaka", "City Charts")}})
	x, y := find(t, m, "Charts")
	return click(m, x, y)
}

func TestChartsAreCovers(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {160, 45}} {
		m := chartsModel(t, size[0], size[1])
		m, _ = typeKeys(t, m, "enter")
		has(t, m, "Daily Top 100 ─", "Top 100: Global", "░░░░")
		for _, want := range []string{"Top 100: Brazil", "Top 25: Osaka"} {
			m, _ = typeKeys(t, m, "down")
			has(t, m, want)
		}
		has(t, m, "City Charts ─")
	}
}

func TestChartClickAndFilter(t *testing.T) {
	m := chartsModel(t, 160, 45)
	x, y := find(t, m, "Top 25: Osaka")
	m = click(m, x, y)
	if m.lib.level != levelOpen || m.lib.opened.ID != "o" {
		t.Fatalf("clicked %q", m.lib.opened.ID)
	}
	m, _ = typeKeys(t, m, "esc", "f", "o", "s", "a")
	has(t, m, "Top 25: Osaka")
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
	m = feed(m, chartCoverMsg{"g", image.NewRGBA(image.Rect(0, 0, 4, 4))})
	if m.lib.covers["g"] == nil {
		t.Error("cover not kept")
	}
}

func TestChartsComeBeforeRadio(t *testing.T) {
	s := screen(libModel(t, 160, 45))
	if c, r := strings.Index(s, "Charts"), strings.Index(s, "Radio"); c < 0 || r < 0 || c > r {
		t.Errorf("charts at %d, radio at %d\n%s", c, r, s)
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
