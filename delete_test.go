package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

// inPlaylist has an own playlist open in the Library, the cursor on its second song.
func inPlaylist(t *testing.T) model {
	m := libModel(t, 100, 34)
	m.st.Now = engine.Track{ID: "99", Title: "Playing"}
	m = feed(m, libraryListMsg{sec: secPlaylists, items: []engine.LibraryItem{{Track: engine.Track{ID: "p.1", Title: "Night Drive", Kind: "playlist"}}}})
	m.lib.showSection(secPlaylists)
	m.lib.level = levelList
	m, _ = typeKeys(t, m, "enter")
	m = feed(m, libraryTracksMsg{id: "p.1", items: []engine.LibraryItem{
		{Track: engine.Track{ID: "i.a", Title: "Alpha", Kind: "song"}},
		{Track: engine.Track{ID: "i.b", Title: "Bravo", Kind: "song"}}}})
	m.lib.inSel = 1
	return m
}

func TestRemovingASongAsksFirst(t *testing.T) {
	m := inPlaylist(t)
	m, cmd := typeKeys(t, m, "m")
	if cmd == nil || m.menu.song.ID != "i.b" || m.menu.playlist != "p.1" {
		t.Fatalf("menu %+v", m.menu)
	}
	if v := screen(m); strings.Contains(v, "Remove from") {
		t.Fatal("offered before it is known")
	}
	m = feed(m, songStatusMsg{id: "i.b", playlist: "p.1", status: engine.SongStatus{InLibrary: true, LibraryID: "i.b"}, own: true})
	has(t, m, "Remove from Playlist", "Remove from Library")
	x, y := find(t, m, "Remove from Playlist")
	m = click(m, x, y)
	if m.doomed == nil || m.menu != nil || m.doomed.sel != deleteNo {
		t.Fatalf("no question, or Delete chosen already: %+v", m.doomed)
	}
	has(t, m, "Remove “Bravo” from Playlist?", "Delete", "Cancel")
	// ↵ at once is Cancel
	n, cmd := typeKeys(t, m, "enter")
	if n.doomed != nil || cmd != nil || len(n.lib.tracks) != 2 {
		t.Fatal("cancel did something")
	}
	n, cmd = typeKeys(t, m, "left", "enter")
	if n.doomed != nil || cmd == nil || len(n.lib.tracks) != 2 {
		t.Fatal("removed before the server answered")
	}
	n = feed(n, deletedMsg{what: *m.doomed, err: errors.New("Apple refused (403)")})
	if len(n.lib.tracks) != 2 {
		t.Error("removed though refused")
	}
	has(t, n, "Apple refused (403)")
	n = feed(n, deletedMsg{what: *m.doomed})
	if len(n.lib.tracks) != 1 || n.lib.tracks[0].ID != "i.a" || n.lib.level != levelOpen {
		t.Errorf("after: %+v", n.lib.tracks)
	}
}

func TestDeletingAPlaylist(t *testing.T) {
	m := inPlaylist(t)
	m.lib.inSel = -1 // on Play and Shuffle: the playlist itself
	m, _ = typeKeys(t, m, "m")
	if m.menu.song.ID != "p.1" || m.menu.song.Kind != "playlist" {
		t.Fatalf("menu %+v", m.menu)
	}
	m = feed(m, listStatusMsg{id: "p.1", status: engine.ListStatus{LibraryID: "p.1", Deletable: true, Own: true}})
	has(t, m, "Delete Playlist")
	if strings.Contains(screen(m), "Remove from Library") || strings.Contains(screen(m), "Favorite") {
		t.Error("offers what does not apply")
	}
	m, _ = typeKeys(t, m, "enter")
	has(t, m, "Delete Playlist “Night Drive”?")
	box := m.doomedDialog()
	_, top := dialogOrigin(m.w, m.h, box)
	x, _ := find(t, m, "  Delete  ")
	next, cmd := m.updateMouse(tea.MouseMsg{X: x + 2, Y: top + dialogButtonRow, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	what := *m.doomed
	if m = next.(model); m.doomed != nil || cmd == nil {
		t.Fatal("the Delete button")
	}
	m = feed(m, deletedMsg{what: what})
	if m.lib.level != levelList || len(m.lib.lists[secPlaylists]) != 0 {
		t.Errorf("still there: level %d, %d playlists", m.lib.level, len(m.lib.lists[secPlaylists]))
	}
}

func TestOnlyWhatAppliesIsOffered(t *testing.T) {
	m := libModel(t, 100, 34)
	m.lib.showSection(secAlbums)
	m.lib.level = levelList
	m, _ = typeKeys(t, m, "m")
	id := m.menu.song.ID
	if m.menu.song.Kind != "album" {
		t.Fatalf("menu %+v", m.menu)
	}
	n := feed(m, listStatusMsg{id: id, status: engine.ListStatus{LibraryID: id, Deletable: true}})
	has(t, n, "Remove from Library")
	// a followed playlist is removed, not deleted
	p := inPlaylist(t)
	p.lib.inSel = -1
	p, _ = typeKeys(t, p, "m")
	p = feed(p, listStatusMsg{id: "p.1", status: engine.ListStatus{LibraryID: "p.1", Deletable: true}})
	has(t, p, "Remove from Library")
	n = feed(m, listStatusMsg{id: id})
	has(t, n, "Not in Library")
	if n, cmd := typeKeys(t, n, "enter"); cmd != nil || n.doomed != nil {
		t.Error("deleted what is not there")
	}
	// a song of someone else's playlist stays in it
	s := inPlaylist(t)
	s, _ = typeKeys(t, s, "m")
	s = feed(s, songStatusMsg{id: "i.b", status: engine.SongStatus{}})
	if v := screen(s); strings.Contains(v, "Remove from") {
		t.Error("offers removal")
	}
}
