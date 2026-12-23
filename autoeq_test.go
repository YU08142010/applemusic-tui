package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func gainsOf(t *testing.T, name string) [10]int {
	t.Helper()
	for _, p := range eqPresets {
		if p.name == name {
			return p.gains
		}
	}
	t.Fatalf("no preset %q", name)
	return [10]int{}
}

func TestAutoFollowsTheGenre(t *testing.T) {
	m := eqModel(t)
	m.st.Now = engine.Track{ID: "1", Title: "Song"}
	if m.eqChoices()[0].name != "Auto" {
		t.Fatalf("first choice %q", m.eqChoices()[0].name)
	}
	m, cmd := pick(t, m, "Auto")
	if !m.eqAuto || cmd == nil || m.autoFor != "1" {
		t.Fatalf("auto=%v cmd=%v for=%q", m.eqAuto, cmd != nil, m.autoFor)
	}
	send := func(id string, genres ...string) {
		next, _ := m.Update(genreMsg{id: id, genres: genres})
		m = next.(model)
	}
	send("1", "Hip-Hop/Rap", "Music")
	if m.eqGains != gainsOf(t, "Hip-Hop") || !strings.Contains(ansi.Strip(m.View()), "AUTO (HIP-HOP)") {
		t.Errorf("gains %v", m.eqGains)
	}
	send("old", "Rock")
	if m.eqGains != gainsOf(t, "Hip-Hop") {
		t.Error("took the genre of another song")
	}
	send("1", "Anime", "Music")
	if m.eqGains != ([10]int{}) {
		t.Errorf("a genre with no preset is flat, got %v", m.eqGains)
	}
	if s := loadEQ(); !s.auto {
		t.Error("auto was not saved")
	}
	if m, _ = typeKeys(t, m, "P"); *m.eqPick != 0 {
		t.Errorf("the list opens on %d, not Auto", *m.eqPick)
	}
	m, _ = typeKeys(t, m, "esc", "up")
	if m.eqAuto || eqPresetName(m.eqGains) != "Custom" || loadEQ().auto {
		t.Error("a change by hand should end auto")
	}
}

func TestEveryGenreOfTheTableHasItsPreset(t *testing.T) {
	for genre, preset := range map[string]string{
		"Pop": "Pop", "J-Pop": "Pop", "K-Pop": "Pop", "Rock": "Rock", "Alternative": "Rock", "Metal": "Rock",
		"Hip-Hop/Rap": "Hip-Hop", "Electronic": "Electronic", "Dance": "Electronic", "Jazz": "Jazz",
		"Classical": "Classical", "Singer/Songwriter": "Acoustic", "Folk": "Acoustic", "Country": "Acoustic",
		"R&B/Soul": "Bass Boost", "Anime": "Flat", "Soundtrack": "Flat",
	} {
		if got := (model{}).genreGains([]string{genre, "Music"}); got != gainsOf(t, preset) {
			t.Errorf("%s: not %s", genre, preset)
		}
	}
	if (model{}).genreGains(nil) != ([10]int{}) {
		t.Error("unknown is flat")
	}
}

func TestExplicitSongsAreMarked(t *testing.T) {
	marked := func(view, title string) bool {
		return strings.Contains(ansi.Strip(view), title+" "+explicitMark)
	}
	m := mouseModel(160, 48, 3)
	m.st.Queue[1].Explicit = true
	m.st.Now = m.st.Queue[1]
	view := m.View()
	if got := strings.Count(ansi.Strip(view), explicitMark); got != 2 || !marked(view, "Track01") {
		t.Errorf("queue and transport: %d marks\n%s", got, ansi.Strip(view))
	}
	row := model{}.libraryRow(libraryView{}, libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{Title: "Loud", Kind: "album", Explicit: true}}}, 40, false)
	if !marked(row, "Loud") {
		t.Errorf("library: %q", ansi.Strip(row))
	}
	a := queenPage()
	a.page.TopSongs[0].Explicit, a.page.Albums[0].Explicit = true, true
	out := shown(t, a, 80, 80)
	if !marked(out, "Bohemian Rhapsody") || !marked(out, "A Night at the Opera") {
		t.Errorf("artist page:\n%s", out)
	}
}

func TestAnOpenedExplicitAlbumIsMarked(t *testing.T) {
	m := mouseModel(100, 40, 3)
	l := libraryView{level: levelOpen, opened: libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{Kind: "album", Title: "Loud", Explicit: true}}}}
	var head strings.Builder
	for _, r := range m.headerRows(l, false, 60, 40) {
		head.WriteString(ansi.Strip(r.text) + "\n")
	}
	if !strings.Contains(head.String(), "Loud "+explicitMark) {
		t.Errorf("header:\n%s", head.String())
	}
}

func TestANarrowRowKeepsTheMark(t *testing.T) {
	long := strings.Repeat("Long Title ", 30)
	tr := engine.Track{ID: "1", Kind: "song", Title: long, Artist: strings.Repeat("Somebody ", 30), Duration: 3 * time.Minute, Explicit: true}
	check := func(where, out string, wants ...string) {
		t.Helper()
		out = ansi.Strip(out)
		for _, want := range append(wants, "… "+explicitMark, "— Some") {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %q in\n%s", where, want, out)
			}
		}
	}
	m := mouseModel(100, 40, 1)
	m.st.Queue, m.st.QueuePos, m.focus = []engine.Track{tr}, -1, focusPlayer
	check("queue", m.queuePanel(40, 5), "3:00")

	entry := libEntry{LibraryItem: engine.LibraryItem{Track: tr, Number: 7}}
	check("library", m.libraryRow(libraryView{}, entry, 40, false), "3:00")
	album := libraryView{level: levelOpen, opened: libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{Kind: "album", Artist: "Other"}}}}
	check("album", m.libraryRow(album, entry, 40, false), "3:00", "  7  ")

	s := mouseModel(70, 40, 1)
	s.searchOpen, s.sInput, s.history = true, true, []engine.Track{tr}
	check("search", s.searchDropdown(), "3:00")

	// a title that fits stays whole, however long the artist
	tr.Title = "Short"
	m.st.Queue = []engine.Track{tr}
	if out := ansi.Strip(m.queuePanel(40, 5)); !strings.Contains(out, "Short "+explicitMark+" — Somebody") || !strings.Contains(out, "… 3:00") {
		t.Errorf("short title:\n%s", out)
	}
}
