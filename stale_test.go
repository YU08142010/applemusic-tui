package main

import (
	"slices"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func deleted(m model, d deletion) model { return feed(m, deletedMsg{what: d}) }

func TestADeletedPlaylistStaysGoneWhenAppleStillListsIt(t *testing.T) {
	m := libModel(t, 100, 34)
	m.lib.level = levelList
	m = deleted(m, deletion{kind: "playlist", id: "playlist-Zeta Mix", name: "Zeta Mix"})
	// the reading that follows can still hold it
	m = feed(m, libraryListMsg{sec: secPlaylists, turn: m.lib.turn,
		items: libItems("playlist", "Zeta Mix", "Alpha Mix")})
	if got := titles(m.lib.lists[secPlaylists]); !slices.Equal(got, []string{"Alpha Mix"}) {
		t.Errorf("playlists = %q", got)
	}
}

func TestASongTakenOutOfAPlaylistStaysOut(t *testing.T) {
	m := inPlaylist(t)
	m = deleted(m, deletion{kind: "song", id: "i.b", playlist: "p.1"})
	n := len(m.lib.tracks)
	m.lib.busy = true
	m = feed(m, libraryTracksMsg{id: "p.1", items: []engine.LibraryItem{
		{Track: engine.Track{ID: "i.a", Kind: "song", Title: "A"}},
		{Track: engine.Track{ID: "i.b", Kind: "song", Title: "B"}},
	}})
	if len(m.lib.tracks) != 1 || m.lib.tracks[0].ID != "i.a" {
		t.Errorf("tracks = %q (were %d)", titles(m.lib.tracks), n)
	}
	// added again, it is listed again
	m = feed(m, wroteMsg{"added to Night Drive"})
	m = feed(m, libraryTracksMsg{id: "p.1", again: true, items: []engine.LibraryItem{
		{Track: engine.Track{ID: "i.a", Kind: "song", Title: "A"}},
		{Track: engine.Track{ID: "i.b", Kind: "song", Title: "B"}},
	}})
	if len(m.lib.tracks) != 2 {
		t.Errorf("after adding, tracks = %q", titles(m.lib.tracks))
	}
}

func TestPanelsDoNotBringBackWhatWasDeleted(t *testing.T) {
	m := libModel(t, 100, 34)
	m = deleted(m, deletion{kind: "song", id: "song-Zebra", name: "Zebra"})
	got := m.withoutGone(libItems("song", "Zebra", "apple"))
	if len(got) != 1 || got[0].Title != "apple" {
		t.Errorf("got %+v", got)
	}
}

func TestAChangeReadsTheShownLibraryAgain(t *testing.T) {
	m := libModel(t, 100, 34)
	turn := m.lib.turn
	next, cmd := m.Update(wroteMsg{"created Road"})
	m = next.(model)
	if cmd == nil || m.lib.turn == turn || !m.lib.asked[secPlaylists] {
		t.Error("the library on screen was not read again")
	}
	// a favorite mark has nothing to read
	turn = m.lib.turn
	m = feed(m, wroteMsg{})
	if m.lib.turn != turn {
		t.Error("a favorite read the whole library again")
	}
}
