package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func paletteNames(m model) []string {
	var out []string
	for _, a := range m.paletteActions() {
		out = append(out, a.name)
	}
	return out
}

func runNamed(t *testing.T, m model, name string) model {
	t.Helper()
	m.palette = &palette{query: name}
	found := m.paletteMatches()
	i := slices.IndexFunc(found, func(a paletteAction) bool { return a.name == name })
	if i < 0 {
		t.Fatalf("no %q among %d", name, len(found))
	}
	next, _ := m.runPalette(i)
	return next.(model)
}

func clearModel(t *testing.T) model {
	t.Helper()
	m := wordsModel(t)
	m.resume = true
	m.st.Queue = []engine.Track{{ID: "0", Title: "Before"}, m.st.Now, {ID: "8", Title: "Later", Next: true}, {ID: "9", Title: "Last"}}
	m.st.QueuePos = 1
	m.saveResume()
	if _, err := os.Stat(resumePath()); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestClearingAsksFirstAndCancelIsChosen(t *testing.T) {
	for name, question := range map[string]string{"Clear up next": "Clear up next?", "Clear queue": "Clear the queue?"} {
		m := runNamed(t, clearModel(t), name)
		if m.confirm == nil || m.confirm.sel != clearNo || !strings.Contains(ansi.Strip(m.View()), question) {
			t.Fatalf("%s: %+v", name, m.confirm)
		}
		m = hit(t, m, "enter")
		if m.confirm != nil || len(m.st.Queue) != 4 {
			t.Errorf("%s: cancel cleared", name)
		}
	}
}

func TestClearUpNext(t *testing.T) {
	m := runNamed(t, clearModel(t), "Clear up next")
	m = hit(t, m, "y")
	if len(m.st.Queue) != 2 || m.st.QueuePos != 1 || !m.st.Playing || m.st.Now.ID == "" {
		t.Fatalf("%+v", m.st.Queue)
	}
	m.saveResume()
	if r, ok := loadResume(); !ok || len(r.IDs) != 2 {
		t.Errorf("resume %+v", r)
	}
	if slices.Contains(paletteNames(m), "Clear up next") {
		t.Error("offered with nothing to come")
	}
}

func TestClearQueueEmptiesAndStaysEmpty(t *testing.T) {
	m := clearModel(t)
	before := m.st
	before.Authed = true
	m = hit(t, runNamed(t, m, "Clear queue"), "y")
	if len(m.st.Queue) != 0 || m.st.Playing || m.st.Now.ID != "" || mprisState(m.st).TrackID != "" {
		t.Fatalf("%+v", m.st)
	}
	// an answer asked for before the clearing is not believed
	m = feed(m, stateMsg{st: before})
	if len(m.st.Queue) != 0 || m.st.Now.ID != "" {
		t.Errorf("came back: %+v", m.st.Queue)
	}
	if _, ok := loadResume(); ok {
		t.Error("the cleared queue would be resumed")
	}
	// something chosen afterwards is
	after := before
	after.Queue, after.QueuePos = []engine.Track{{ID: "77", Title: "New"}}, 0
	after.Now = after.Queue[0]
	m = feed(m, stateMsg{st: after})
	if len(m.st.Queue) != 1 {
		t.Errorf("new queue hidden: %+v", m.st.Queue)
	}
}

func TestPaletteReachesMore(t *testing.T) {
	m := clearModel(t)
	m.noViz = false
	names := paletteNames(m)
	for _, want := range []string{
		"Restart song", "Seek forward", "Seek back", "Volume up", "Volume down",
		"Playing song: go to album", "Playing song: go to artist", "Playing song: start station",
		"Playing song: favorite", "Playing song: add to library", "Playing song: add to playlist…", "Playing song: info",
		"Library: Playlists", "Library: Charts", "Sleep timer…", "Visualizer: torus", "Theme: nord", "Theme: system",
	} {
		if !slices.Contains(names, want) {
			t.Errorf("no %q", want)
		}
	}
	if slices.Contains(names, "Library: Music Videos") {
		t.Error("videos offered while off")
	}
	m.st.Live = true
	if slices.Contains(paletteNames(m), "Seek forward") || slices.Contains(paletteNames(m), "Playing song: favorite") {
		t.Error("offered for a station")
	}
}

func TestPaletteShowsKeys(t *testing.T) {
	m := clearModel(t)
	m.palette = &palette{query: "next song"}
	if got := ansi.Strip(m.paletteBox()); !strings.Contains(got, "Next song") || !strings.Contains(got, " n ") {
		t.Errorf("%s", got)
	}
	m.palette = &palette{query: "play pause"}
	if got := ansi.Strip(m.paletteBox()); !strings.Contains(got, "space") {
		t.Errorf("%s", got)
	}
}

func TestPaletteRuns(t *testing.T) {
	m := clearModel(t)
	m = runNamed(t, m, "Library: Albums")
	if !m.lib.open || m.lib.sec != secAlbums || m.lib.level != levelList {
		t.Errorf("library %v %d %d", m.lib.open, m.lib.sec, m.lib.level)
	}
	defer applyTheme(themes[0])
	m = runNamed(t, m, "Theme: nord")
	if m.themeName != "nord" || accent != themeByName("nord").accent || configString(m.cfg, "theme.name") == "nord" {
		t.Errorf("theme %q", m.themeName)
	}
	m.st.Pos = time.Minute
	m = runNamed(t, m, "Restart song")
	if m.st.Pos != 0 {
		t.Errorf("at %v", m.st.Pos)
	}
	m = runNamed(t, m, "Playing song: add to playlist…")
	if m.menu == nil || m.menu.kind != menuPlaylists {
		t.Errorf("menu %+v", m.menu)
	}
}

func TestPaletteFiltersAnyScriptAndAbbreviations(t *testing.T) {
	m := clearModel(t)
	m.cfg = parseConfig(strings.NewReader("[ui.layout]\ncolumns=[\"queue\"]\n[ui.layouts.Ночь]\ncolumns=[[\"queue\"],[\"lyrics\"]]\n"))
	m = m.applySettings().startLayout()
	for _, q := range []string{"ночь", "НОЧЬ layout", "lyt ночь"} {
		m.palette = &palette{query: q}
		if got := m.paletteMatches(); len(got) != 1 || got[0].name != "Layout: Ночь" {
			t.Errorf("%q: %d", q, len(got))
		}
	}
}
