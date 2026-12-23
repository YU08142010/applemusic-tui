package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

// No test may write into the real config directory, nor reach the desktop's
// session bus: with one, a ready player publishes MPRIS and returns a command more.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "amtui-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("AMTUI_CONFIG_DIR", dir)
	os.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent")
	os.Setenv("WAYLAND_DISPLAY", "test") // videos need a screen
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var mixed = []engine.Track{
	{ID: "r1", Kind: "artist", Title: "Queen"},
	{ID: "s1", Kind: "song", Title: "Bohemian Rhapsody", Artist: "Queen"},
	{ID: "l1", Kind: "album", Title: "Jazz", Artist: "Queen"},
	{ID: "p1", Kind: "playlist", Title: "Essentials", Artist: "Apple Music"},
}

// found is the search box with mixed results, the cursor on entry sel.
func found(t *testing.T, sel int) model {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	m := tabModel(100, 34)
	m.eng = &engine.Engine{}
	m.searchOpen, m.sQuery = true, "queen"
	m.sRes, m.sSel = mixed, sel
	return m
}

func TestEveryResultIsLabelledWithItsKind(t *testing.T) {
	ascii(t)
	view := found(t, 0).View()
	for _, want := range []string{"Artist    Queen", "Song      Bohemian", "Album     Jazz", "Playlist  Essentials"} {
		if !strings.Contains(view, want) {
			t.Errorf("no row %q", want)
		}
	}
	for _, gone := range []string{"RECENT", "SONGS", "tab ·"} {
		if strings.Contains(view, gone) {
			t.Errorf("the category tabs are still there: %q", gone)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	ascii(t)
	if view := tabModel(100, 34).View(); !strings.Contains(view, "/ Artists, Songs, Lyrics, and More") {
		t.Error("no placeholder")
	}
}

// An empty box shows what was chosen before, and nothing else.
func TestHistoryOfChosenResults(t *testing.T) {
	ascii(t)
	m := found(t, 1)
	closed := m
	closed.searchOpen, closed.sQuery = false, ""
	opened, cmd := closed.openSearch()
	if cmd != nil || opened.View() == "" || opened.searchDropdown() != "" {
		t.Fatalf("with no history there is nothing to drop down: %q", opened.searchDropdown())
	}

	// choose a song, then an artist, then the song again
	for _, sel := range []int{1, 0, 1} {
		m.searchOpen, m.sInput, m.sQuery, m.sSel, m.initPending = true, false, "queen", sel, false
		m.st.Initializing = false
		m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	}
	m.sQuery = ""
	m, _ = m.openSearch()
	if got := m.curList(); len(got) != 2 || got[0].ID != "s1" || got[1].ID != "r1" {
		t.Fatalf("history = %+v, want the song then the artist", got)
	}
	if view := m.View(); !strings.Contains(view, "Song      Bohemian") {
		t.Error("history is not shown")
	}
}

func TestHistoryIsCapped(t *testing.T) {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	for i := range historyMax + 5 {
		remember(engine.Track{ID: fmt.Sprint(i), Kind: "song"})
	}
	if got := loadHistory(); len(got) != historyMax || got[0].ID != fmt.Sprint(historyMax+4) {
		t.Fatalf("%d entries", len(got))
	}
}

func TestClearingTheQueryBringsHistoryBack(t *testing.T) {
	m := found(t, 3)
	remember(mixed[2])
	m.sQuery = ""
	m, _ = m.openSearch()
	if got := m.curList(); len(got) != 1 || got[0].ID != "l1" || m.sSel != 0 {
		t.Fatalf("list = %v, cursor %d", got, m.sSel)
	}
	m, _ = press(m, runes("q"))
	m = feed(m, searchMsg{seq: m.sSeq, res: mixed})
	if len(m.curList()) != len(mixed) {
		t.Fatal("typing should show the results again")
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyBackspace}, tea.KeyMsg{Type: tea.KeyDown})
	if got := m.curList(); len(got) != 1 || m.sInput {
		t.Fatal("backspacing to empty should show history")
	}
}

func TestArtistsAreNotQueued(t *testing.T) {
	m := found(t, 0)
	for _, k := range []string{"a", "A"} {
		if got, cmd := press(m, runes(k)); cmd != nil || got.note != "" || !got.searchOpen {
			t.Errorf("%s queued an artist", k)
		}
	}
	m.sSel = 2
	if got, cmd := press(m, runes("a")); cmd == nil || got.note != "added to queue: Jazz" {
		t.Errorf("an album: %q", got.note)
	}
}

func TestChoosingAnArtist(t *testing.T) {
	m, cmd := press(found(t, 0), tea.KeyMsg{Type: tea.KeyEnter})
	if m.searchOpen || cmd == nil || m.artist == nil || m.page.open || m.loading != "" {
		t.Fatalf("open %t, artist %v", m.searchOpen, m.artist)
	}
}

var albumSongs = libItems("song", "Mustapha", "Fat Bottomed Girls", "Jealousy")

// opened has the album of the results open on the right.
func opened(t *testing.T) model {
	m, cmd := press(found(t, 2), tea.KeyMsg{Type: tea.KeyEnter})
	if m.searchOpen || !m.page.open || cmd == nil || m.loading != "" {
		t.Fatalf("search %t, page %t", m.searchOpen, m.page.open)
	}
	return feed(m, pageMsg{id: "l1", items: albumSongs})
}

func TestAnAlbumOpensOnTheRight(t *testing.T) {
	ascii(t)
	m := opened(t)
	view := m.View()
	for _, want := range []string{"QUEUE", "Track00", "Jazz", "3 songs", "Fat Bottomed Girls"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q is not on screen", want)
		}
	}
	if strings.Contains(view, "LYRICS") || len(strings.Split(view, "\n")) != 34 {
		t.Error("the page should stand where the visualizer and lyrics are")
	}

	// the keys are the page's, the queue stays where it was
	// it opens on Play, the songs are below
	m, _ = typeKeys(t, m, "j", "j")
	if m.page.cursorAt() != 1 || m.selIdx != 0 {
		t.Fatalf("cursor %d, queue %d", m.page.cursorAt(), m.selIdx)
	}
	played, cmd := typeKeys(t, m, "enter")
	if cmd == nil || played.loading != "Fat Bottomed Girls" || !played.page.open {
		t.Fatalf("loading %q", played.loading)
	}
	m, _ = typeKeys(t, m, "esc")
	if m.page.open || !strings.Contains(m.View(), "LYRICS") {
		t.Fatal("esc should close the page")
	}
}

func TestAPageOnTheLibraryTab(t *testing.T) {
	ascii(t)
	m := libModel(t, 100, 34)
	m.searchOpen, m.sQuery, m.sRes, m.sSel = true, "queen", mixed, 3
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = feed(m, pageMsg{id: "p1", items: albumSongs})
	view := m.View()
	if !strings.Contains(view, "LIBRARY") || !strings.Contains(view, "Essentials") || !strings.Contains(view, "Mustapha") {
		t.Fatalf("not open beside the menu:\n%s", view)
	}
	// choosing on the menu goes back to the library's own list
	x, y := find(t, m, "Albums")
	if got := click(m, x, y); got.page.open || got.lib.sec != secAlbums {
		t.Errorf("page %t, section %d", got.page.open, got.lib.sec)
	}
	if got, _ := typeKeys(t, m, "g"); got.page.open || got.lib.open {
		t.Error("switching tabs should close the page")
	}
}

func TestMouseOnAPage(t *testing.T) {
	ascii(t)
	m := opened(t)
	x, y := find(t, m, "Jealousy")
	if got := click(m, x, y); got.loading != "Jealousy" {
		t.Errorf("clicking a song: loading %q", got.loading)
	}
	next, _ := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if got := next.(model); got.page.cursorAt() != 0 {
		t.Errorf("wheel: cursor %d", got.page.cursorAt())
	}
	// the queue still works beside it, and takes the keys
	qx, qy := find(t, m, "Track03")
	got := click(m, qx, qy)
	if !got.page.open || got.loading != "Track03" {
		t.Errorf("queue click: page %t, loading %q", got.page.open, got.loading)
	}
	if got, _ = typeKeys(t, got, "j"); got.selIdx != 4 || got.page.cursorAt() != -1 {
		t.Errorf("queue %d, page %d", got.selIdx, got.page.cursorAt())
	}
	x, y = find(t, m, "Jazz")
	if got := click(m, x, y); got.page.open {
		t.Error("clicking the title should close the page")
	}
}

// Answers for something no longer open are dropped.
func TestALatePageAnswer(t *testing.T) {
	m := found(t, 2)
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	m.searchOpen, m.sInput, m.sSel = true, false, 3
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = feed(m, pageMsg{id: "l1", items: albumSongs})
	if !m.page.busy || len(m.page.tracks) != 0 {
		t.Fatalf("busy %t, %d tracks", m.page.busy, len(m.page.tracks))
	}
}
