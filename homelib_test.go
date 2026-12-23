package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func homeModel(t *testing.T) model {
	m := libModel(t, 120, 34)
	made := libItems("playlist", "Zulu", "Alpha", "Mike")
	made[0].Group, made[1].Group, made[2].Group = "Your Mixes", "Your Mixes", "Because You Played"
	return feed(m, libraryListMsg{sec: secMade, items: made})
}

// inSection opens the list of the n-th menu entry.
func inSection(t *testing.T, m model, sec int) model {
	t.Helper()
	for range sec {
		m, _ = typeKeys(t, m, "down")
	}
	m, _ = typeKeys(t, m, "enter")
	return m
}

func TestTheMenuHasNoHeavyRotation(t *testing.T) {
	m := inSection(t, homeModel(t), secMade)
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Made for You") || strings.Contains(view, "Heavy Rotation") {
		t.Errorf("menu:\n%s", view)
	}
	m, cmd := typeKeys(t, m, "enter")
	if m.lib.level != levelOpen || m.lib.opened.Title != "Zulu" || cmd == nil {
		t.Errorf("level %d opened %q", m.lib.level, m.lib.opened.Title)
	}
}

func TestMadeForYouStandsUnderItsGroups(t *testing.T) {
	m := inSection(t, homeModel(t), secMade)
	view := ansi.Strip(m.View())
	a, b := strings.Index(view, "Your Mixes ─"), strings.Index(view, "Because You Played ─")
	if a < 0 || b < a || strings.Index(view, "Zulu") > strings.Index(view, "Alpha") {
		t.Errorf("groups or order wrong:\n%s", view)
	}
}

func TestFilterNarrowsAList(t *testing.T) {
	m := inSection(t, homeModel(t), secSongs)
	m, _ = typeKeys(t, m, "f")
	m, cmd := typeKeys(t, m, "E", "c", "l")
	if got := titles(m.lib.entries()); !slices.Equal(got, []string{"Éclair"}) || cmd != nil {
		t.Fatalf("matches %q", got)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "SONGS · 1 of 7") || !strings.Contains(view, "filter: Ecl") {
		t.Errorf("title or line missing:\n%s", view)
	}
	on, x, y := m.filterCursor()
	line := strings.Split(view, "\n")[y]
	if !on || !strings.HasSuffix(ansi.Cut(line, 0, x), "filter: Ecl") {
		t.Errorf("cursor %v %d,%d on %q", on, x, y, line)
	}
	m, _ = typeKeys(t, m, "esc")
	if len(m.lib.entries()) != 7 || m.lib.level != levelList || m.lib.entries()[m.lib.cursorAt()].Title != "Éclair" {
		t.Errorf("esc: %d entries, level %d", len(m.lib.entries()), m.lib.level)
	}
}

func TestFilterMatchesArtistsKanaAndTakesKeysAsText(t *testing.T) {
	m := homeModel(t)
	songs := libItems("song", "One", "Two", "リンゴ")
	songs[1].Artist = "Beyoncé"
	m = feed(m, libraryListMsg{sec: secSongs, items: songs})
	m = inSection(t, m, secSongs)
	m, _ = typeKeys(t, m, "f")
	for _, q := range []string{"beyonce", "りんご"} {
		next, _ := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(q)})
		m = next.(model)
		if len(m.lib.entries()) != 1 {
			t.Errorf("%q: %q", q, titles(m.lib.entries()))
		}
		for range []rune(q) {
			next, _ = m.updateKeys(tea.KeyMsg{Type: tea.KeyBackspace})
			m = next.(model)
		}
	}
	m, _ = typeKeys(t, m, "q", " ", "n", "p", "l", "Q", "A", "f")
	if m.quitOpen || !m.lib.open || m.eqOpen || m.lib.query() != "q npl"+"QAf" {
		t.Errorf("a key was not text: %q", m.lib.query())
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "0 of 3") || !strings.Contains(view, "nothing here") {
		t.Errorf("no empty result:\n%s", view)
	}
	if _, cmd := typeKeys(t, m, "enter"); cmd != nil {
		t.Error("played nothing")
	}
}

func TestArrowsLeaveTheTextForTheMatches(t *testing.T) {
	m := inSection(t, homeModel(t), secSongs)
	m, _ = typeKeys(t, m, "f", "a", "down")
	at := m.lib.cursorAt()
	m, _ = typeKeys(t, m, "j", "k")
	if m.lib.query() != "a" || m.lib.cursorAt() != at {
		t.Errorf("j and k should move after an arrow: %q %d", m.lib.query(), m.lib.cursorAt())
	}
	if on, _, _ := m.filterCursor(); on {
		t.Error("the text cursor should be gone")
	}
	m, _ = typeKeys(t, m, "f", "p")
	if m.lib.query() != "ap" {
		t.Errorf("f should return to the text: %q", m.lib.query())
	}
	m, _ = typeKeys(t, m, "down", "esc")
	if m.lib.find().on || m.lib.level != levelList {
		t.Error("esc should clear the filter first")
	}
}

func TestPlayingAFilteredSongQueuesTheWholeList(t *testing.T) {
	m := inSection(t, homeModel(t), secSongs)
	m, _ = typeKeys(t, m, "f", "z")
	list, i := m.lib.playList()
	if len(list) != 7 || list[i].Title != "Zebra" || i != 4 {
		t.Fatalf("%d entries, at %d", len(list), i)
	}
	got, cmd := typeKeys(t, m, "enter")
	if cmd == nil || got.loading != "Zebra" || got.source != "Songs" {
		t.Errorf("loading %q source %q", got.loading, got.source)
	}
}

func TestShuffleOnSongsTakesEverySong(t *testing.T) {
	m := homeModel(t)
	names := make([]string, 451)
	for i := range names {
		names[i] = fmt.Sprintf("Song %03d", i)
	}
	m = feed(m, libraryListMsg{sec: secSongs, items: libItems("song", names...)})
	m = inSection(t, m, secSongs)
	m, _ = typeKeys(t, m, "f", "0", "0", "7", "down", "up", "up")
	if m.lib.cursorAt() != -1 || len(m.lib.entries()) >= 451 {
		t.Fatalf("not on the buttons of a filtered list: %d of %d", m.lib.cursorAt(), len(m.lib.entries()))
	}
	m, _ = typeKeys(t, m, "right")
	got, cmd := typeKeys(t, m, "enter")
	if cmd == nil || !got.st.Shuffle || got.source != "Songs" || len(songIDs(got.lib.all())) != 451 {
		t.Errorf("shuffle=%v source=%q", got.st.Shuffle, got.source)
	}
	if list, i := m.lib.playList(); len(list) != 451 || i != -1 {
		t.Errorf("the buttons play %d songs from %d", len(list), i)
	}
}

func TestFilterInAnOpenedListAndItsOwn(t *testing.T) {
	m := inSection(t, homeModel(t), secAlbums)
	m, _ = typeKeys(t, m, "f", "n", "e", "v", "enter")
	if m.lib.level != levelOpen || m.lib.opened.Title != "Nevermind" {
		t.Fatalf("opened %q", m.lib.opened.Title)
	}
	m = feed(m, libraryTracksMsg{id: m.lib.opened.ID, items: libItems("song", "Lithium", "Breed", "Polly")})
	if len(m.lib.entries()) != 3 {
		t.Fatal("the list's filter leaked into the album")
	}
	m, _ = typeKeys(t, m, "f", "l")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "2 of 3") {
		t.Errorf("count:\n%s", view)
	}
	x, y := find(t, m, "Polly")
	if got := click(m, x, y); got.loading != "Polly" {
		t.Errorf("clicked %q", got.loading)
	}
	m, _ = typeKeys(t, m, "esc", "esc")
	if m.lib.level != levelList || titles(m.lib.entries())[0] != "Nevermind" || len(m.lib.entries()) != 1 {
		t.Errorf("back: level %d, %q", m.lib.level, titles(m.lib.entries()))
	}
}

func TestFFromTheMenuFiltersTheShownList(t *testing.T) {
	m := homeModel(t)
	m, _ = typeKeys(t, m, "f", "z")
	if m.lib.level != levelList || !slices.Equal(titles(m.lib.entries()), []string{"Zeta Mix"}) {
		t.Errorf("level %d %q", m.lib.level, titles(m.lib.entries()))
	}
	// a reload keeps the chosen match
	m = feed(m, libraryListMsg{sec: secPlaylists, items: []engine.LibraryItem{
		{Track: engine.Track{ID: "new", Title: "Zoo", Kind: "playlist"}},
		{Track: engine.Track{ID: "playlist-Zeta Mix", Title: "Zeta Mix", Kind: "playlist"}},
	}})
	if m.lib.entries()[m.lib.cursorAt()].Title != "Zeta Mix" {
		t.Error("lost the selection")
	}
}
