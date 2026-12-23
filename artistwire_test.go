package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/engine"
)

// onArtist has Queen chosen from search on a player with a queue.
func onArtist(t *testing.T, w, h int) model {
	t.Helper()
	ascii(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := mouseModel(w, h, 5)
	m.eng = &engine.Engine{}
	m.searchOpen, m.sQuery = true, "queen"
	m.sRes = []engine.Track{{ID: "1", Kind: "artist", Title: "Queen"}}
	next, cmd := m.playResult(0)
	m = next.(model)
	if m.artist == nil || cmd == nil || m.searchOpen {
		t.Fatalf("the artist page did not open: %v %q", m.artist, m.note)
	}
	return feed(m, artistMsg{id: "1", page: queenPage().page})
}

func frameFits(t *testing.T, m model) string {
	t.Helper()
	view := m.View()
	rows := strings.Split(view, "\n")
	if len(rows) != m.h {
		t.Errorf("%dx%d: %d rows", m.w, m.h, len(rows))
	}
	for i, r := range rows {
		if lipgloss.Width(r) > m.w {
			t.Errorf("%dx%d: row %d is %d wide", m.w, m.h, i, lipgloss.Width(r))
		}
	}
	return view
}

func TestArtistPageStandsOnTheRight(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {100, 30}, {208, 54}} {
		m := onArtist(t, size[0], size[1])
		view := frameFits(t, m)
		for _, want := range []string{"QUEUE", "Track00", "‹ back"} {
			if !strings.Contains(view, want) {
				t.Errorf("%v: no %q in\n%s", size, want, view)
			}
		}
		if strings.Contains(view, "LYRICS") {
			t.Errorf("%v: the lyrics are still there", size)
		}
		lib, _ := m.showLibrary()
		lib.artist = m.artist
		if view := frameFits(t, lib); !strings.Contains(view, "LIBRARY") || !strings.Contains(view, "‹ back") {
			t.Errorf("%v: not on the Library tab\n%s", size, view)
		}
	}
}

func TestArtistPageTakesTheKeys(t *testing.T) {
	m := onArtist(t, 100, 30)
	m, _ = typeKeys(t, m, "j", "down", "k")
	if m.artist.sel != 1 || m.selIdx != 0 {
		t.Fatalf("sel %d, queue %d", m.artist.sel, m.selIdx)
	}
	got, cmd := typeKeys(t, m, "enter")
	if cmd == nil || got.loading != "Don't Stop Me Now" {
		t.Fatalf("enter on a song: loading %q", got.loading)
	}
	if m, _ = typeKeys(t, m, "esc"); m.artist != nil {
		t.Fatal("esc did not close the page")
	}
}

func TestAlbumOfAnArtistOpensAndEscComesBack(t *testing.T) {
	m := onArtist(t, 100, 30)
	m.initPending = true // looking around needs no audio
	m, cmd := typeKeys(t, m, "j", "j", "j", "enter")
	if !m.page.open || m.page.opened.ID != "o" || cmd == nil {
		t.Fatalf("the album did not open: %+v %q", m.page.opened, m.note)
	}
	m = feed(m, pageMsg{id: "o", items: libItems("song", "You're My Best Friend")})
	if view := frameFits(t, m); !strings.Contains(view, "You're My Best Friend") {
		t.Fatalf("no songs:\n%s", view)
	}
	if m, _ = typeKeys(t, m, "esc"); m.page.open || m.artist == nil || m.artist.sel != 3 {
		t.Fatalf("esc did not come back to the artist: %v %v", m.page.open, m.artist)
	}
}

func TestArtistPageWaitsForAudioToPlayASong(t *testing.T) {
	m := onArtist(t, 100, 30)
	m.initPending = true
	got, cmd := typeKeys(t, m, "enter")
	if cmd != nil || got.note != audioInitializingText {
		t.Fatalf("note %q", got.note)
	}
}

func TestArtistPageMouse(t *testing.T) {
	m := onArtist(t, 208, 54)
	x, y := find(t, m, "Another One Bites")
	if got := click(m, x, y); got.loading != "Another One Bites the Dust" {
		t.Fatalf("clicking a song: loading %q", got.loading)
	}
	x, y = find(t, m, "A Night at the Opera")
	if got := click(m, x, y); got.page.opened.ID != "o" || !got.page.open {
		t.Fatalf("clicking an album: %+v", got.page.opened)
	}
	lay := m.layout()
	before := m.artist.sel // the copies above share the page
	next, _ := m.updateMouse(tea.MouseMsg{X: lay.leftW + 3, Y: y, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if got := next.(model).artist.sel; got != before+1 {
		t.Fatalf("wheel: sel %d", got)
	}
	x, y = find(t, m, "‹ back")
	if got := click(m, x, y); got.artist != nil {
		t.Fatal("clicking back did not close the page")
	}
}

func TestArtistPageCloses(t *testing.T) {
	m := onArtist(t, 100, 30)
	x, y := find(t, m, "Player")
	if got := click(m, x, y); got.artist != nil {
		t.Error("the Player tab kept the page")
	}
	m = onArtist(t, 100, 30)
	if got, _ := typeKeys(t, m, "1"); got.artist != nil {
		t.Error("1 kept the page")
	}
	// Another choice from search takes the whole right side.
	m = onArtist(t, 100, 30)
	m.searchOpen = true
	m.sRes = []engine.Track{{ID: "a", Kind: "album", Title: "Jazz"}}
	if next, _ := m.playResult(0); next.(model).artist != nil {
		t.Error("an album from search kept the artist underneath")
	}
}
