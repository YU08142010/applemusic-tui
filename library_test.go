package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/engine"
)

func libItems(kind string, titles ...string) []engine.LibraryItem {
	out := make([]engine.LibraryItem, len(titles))
	for i, t := range titles {
		out[i] = engine.LibraryItem{
			Track: engine.Track{ID: kind + "-" + t, Kind: kind, Title: t},
		}
	}
	return out
}

func typeKeys(t *testing.T, m model, keys ...string) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		}
		var next tea.Model
		next, cmd = m.updateKeys(msg)
		m = next.(model)
	}
	return m, cmd
}

func feed(m model, msg tea.Msg) model {
	next, _ := m.Update(msg)
	return next.(model)
}

// libModel has the Library tab open with all four lists loaded.
func libModel(t *testing.T, w, h int) model {
	m := mouseModel(w, h, 5)
	m.eng = &engine.Engine{}
	m, cmd := typeKeys(t, m, "2")
	if !m.lib.open || cmd == nil {
		t.Fatal("2 should open the Library tab and load it")
	}
	songs := libItems("song", "Zebra", "apple", "The Ringer", "1979", "りんご", "Bad Guy", "Éclair")
	songs[5].Artists = []string{"artist-Billie Eilish"}
	songs[1].Artists = []string{"artist-Billie Eilish"}
	for sec, items := range [][]engine.LibraryItem{
		libItems("playlist", "Zeta Mix", "Alpha Mix"),
		libItems("artist", "Queen", "Billie Eilish"),
		libItems("album", "Nevermind", "Abbey Road"),
		songs,
	} {
		m = feed(m, libraryListMsg{sec: sec, items: items})
	}
	return m
}

func titles(entries []libEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Title)
	}
	return out
}

func TestLibrarySectionsAreSortedUnderTheirHeaders(t *testing.T) {
	m := libModel(t, 100, 34)
	want := []string{"apple", "Bad Guy", "Éclair", "The Ringer", "Zebra", "1979", "りんご"}
	if got := titles(m.lib.lists[secSongs]); !slices.Equal(got, want) {
		t.Errorf("songs = %q, want %q", got, want)
	}
	if got := titles(m.lib.lists[secPlaylists]); !slices.Equal(got, []string{"Zeta Mix", "Alpha Mix"}) {
		t.Errorf("playlists must keep the library order, got %q", got)
	}
	var heads []string
	for _, e := range m.lib.lists[secSongs] {
		heads = append(heads, e.head)
	}
	if want := []string{"A", "B", "E", "T", "Z", "#", "日本語"}; !slices.Equal(heads, want) {
		t.Errorf("heads = %q, want %q", heads, want)
	}
	for name, want := range map[string]string{"漢字": "日本語", "カナ": "日本語", "ｱｲ": "日本語", "(Intro)": "#", "Ａｂｃ": "A", "": "#"} {
		if got := sectionOf(name); got != want {
			t.Errorf("sectionOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestLibraryMenuAndListNavigation(t *testing.T) {
	ascii(t)
	m := libModel(t, 100, 34)
	view := m.View()
	for _, want := range []string{"LIBRARY", "Playlists", "Artists", "Albums", "Songs", "PLAYLISTS · 2", "Zeta Mix"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q is not on screen:\n%s", want, view)
		}
	}
	for _, gone := range []string{"QUEUE", "LYRICS", "RECENTLY"} {
		if strings.Contains(view, gone) {
			t.Errorf("%q must not be on the Library tab", gone)
		}
	}

	m, _ = typeKeys(t, m, "down")
	if view := m.View(); !strings.Contains(view, "ARTISTS · 2") || !strings.Contains(view, "B ───") {
		t.Errorf("moving to Artists should show them under headers:\n%s", view)
	}
	m, _ = typeKeys(t, m, "enter", "down", "down", "down")
	if m.lib.level != levelList || m.lib.sel != 1 {
		t.Fatalf("level %d sel %d, want the list with the cursor on the last entry", m.lib.level, m.lib.sel)
	}

	m, _ = typeKeys(t, m, "up", "enter")
	view = m.View()
	if !strings.Contains(view, "‹ Billie Eilish · 2 songs") || !strings.Contains(view, "apple") || strings.Contains(view, "Zebra") {
		t.Errorf("opening an artist should show only their songs:\n%s", view)
	}
	m, _ = typeKeys(t, m, "esc")
	if m.lib.level != levelList || m.lib.sel != 0 {
		t.Fatalf("esc: level %d sel %d", m.lib.level, m.lib.sel)
	}
	m, _ = typeKeys(t, m, "esc")
	if m.lib.level != levelMenu {
		t.Fatalf("second esc: level %d", m.lib.level)
	}
	m, _ = typeKeys(t, m, "1")
	if m.lib.open || !strings.Contains(m.View(), "QUEUE") {
		t.Fatal("1 should return to the Player tab")
	}
}

func TestLibraryOpensAnAlbumAndPlaysFromTheChosenSong(t *testing.T) {
	ascii(t)
	m := libModel(t, 100, 34)
	m, cmd := typeKeys(t, m, "down", "down", "enter", "enter")
	if cmd == nil || m.lib.level != levelOpen || !m.lib.busy {
		t.Fatalf("enter on an album: cmd %v level %d busy %v", cmd, m.lib.level, m.lib.busy)
	}
	m = feed(m, libraryTracksMsg{id: "other", items: libItems("song", "Wrong")})
	if !m.lib.busy {
		t.Fatal("a reply for another album must be ignored")
	}
	m = feed(m, libraryTracksMsg{id: "album-Abbey Road", items: libItems("song", "Come Together", "Something")})
	if view := m.View(); !strings.Contains(view, "‹ Abbey Road · 2 songs") {
		t.Errorf("no album title:\n%s", view)
	}
	m, cmd = typeKeys(t, m, "down", "down", "enter")
	if cmd == nil || m.loading != "Something" || !m.loadHideQueue || !m.audioInitializing() {
		t.Fatalf("enter on a song: cmd %v loading %q", cmd, m.loading)
	}
	if ids := songIDs(m.lib.entries()); !slices.Equal(ids, []string{"song-Come Together", "song-Something"}) {
		t.Errorf("queue = %q", ids)
	}
	// Browsing still works while the audio is loading, playing does not.
	m, _ = typeKeys(t, m, "esc", "esc", "enter")
	if m.lib.level != levelList {
		t.Errorf("could not open a list while loading: level %d", m.lib.level)
	}
}

func TestLibraryCursorStaysVisibleInALongList(t *testing.T) {
	ascii(t)
	m := libModel(t, 100, 22)
	var names []string
	for i := range 80 {
		names = append(names, fmt.Sprintf("%c song%02d", 'A'+i/10, i))
	}
	m = feed(m, libraryListMsg{sec: secSongs, items: libItems("song", names...)})
	m, _ = typeKeys(t, m, "down", "down", "down", "enter", "down") // past the buttons
	for i := range 80 {
		if view := m.View(); !strings.Contains(view, names[i]) {
			t.Fatalf("cursor on %q but it is not on screen:\n%s", names[i], view)
		}
		m, _ = typeKeys(t, m, "down")
	}
}

func TestLibraryReloadKeepsTheSelectedEntry(t *testing.T) {
	m := libModel(t, 100, 34)
	m, _ = typeKeys(t, m, "down", "down", "down", "enter", "down", "down")
	m = feed(m, libraryListMsg{sec: secSongs, items: libItems("song", "Aaa", "apple", "Bad Guy")})
	if got := m.lib.entries()[m.lib.sel].Title; got != "Bad Guy" {
		t.Errorf("cursor moved to %q", got)
	}
}

func TestTabTogglesBetweenContentAndTransport(t *testing.T) {
	for _, open := range []bool{false, true} {
		m := mouseModel(100, 34, 5)
		m.lib.open = open
		m, _ = typeKeys(t, m, "tab")
		if !open { // the lyrics stand between them
			if m.focus != focusLyrics {
				t.Fatalf("lyrics: focus %d", m.focus)
			}
			m, _ = typeKeys(t, m, "tab")
		}
		if m.focus != focusPlayer {
			t.Fatalf("open=%v: focus %d", open, m.focus)
		}
		m, _ = typeKeys(t, m, "tab")
		if m.focus != focusQueue {
			t.Fatalf("open=%v: focus %d after two tabs", open, m.focus)
		}
	}
}

func TestMouseDrivesTheLibraryTab(t *testing.T) {
	ascii(t)
	m := mouseModel(100, 34, 5)
	m.eng = &engine.Engine{}
	x, y := find(t, m, "Library")
	m = click(m, x, y)
	if !m.lib.open {
		t.Fatal("clicking the Library box should open it")
	}
	m = feed(m, libraryListMsg{sec: secPlaylists, items: libItems("playlist", "Zeta Mix")})
	m = feed(m, libraryListMsg{sec: secArtists, items: libItems("artist", "Queen")})
	x, y = find(t, m, "  Artists")
	m = click(m, x, y)
	if m.lib.sec != secArtists {
		t.Fatalf("clicked Artists, section %d", m.lib.sec)
	}
	x, y = find(t, m, "Queen")
	m = click(m, x, y)
	if m.lib.level != levelOpen {
		t.Fatalf("clicked an artist, level %d", m.lib.level)
	}
	x, y = find(t, m, "‹ Queen")
	m = click(m, x, y)
	if m.lib.level != levelList {
		t.Fatalf("clicked the back title, level %d", m.lib.level)
	}
	x, y = find(t, m, "Player")
	if click(m, x, y).lib.open {
		t.Fatal("clicking Player should leave the library")
	}
}

func TestLibraryFitsEveryTerminalSize(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {100, 34}, {200, 60}} {
		m := libModel(t, size[0], size[1])
		m, _ = typeKeys(t, m, "down", "down", "down", "enter")
		long := libItems("song", strings.Repeat("とても長い曲名 ", 20))
		long[0].Duration = 3 * time.Minute
		m = feed(m, libraryListMsg{sec: secSongs, items: long})
		rows := strings.Split(m.View(), "\n")
		if len(rows) != size[1] {
			t.Errorf("%v: %d rows", size, len(rows))
		}
		for _, row := range rows {
			if lipgloss.Width(row) > size[0] {
				t.Errorf("%v: row is %d wide", size, lipgloss.Width(row))
			}
		}
		if !strings.Contains(m.View(), "3:00") {
			t.Errorf("%v: a long title pushed the duration off", size)
		}
	}
}
