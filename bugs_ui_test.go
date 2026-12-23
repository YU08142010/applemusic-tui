package main

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

func busySearch() model {
	return model{w: 120, h: 40, phase: phaseReady, marq: &marquee{}, viz: &vizState{}, cursor: &cursor{},
		searchOpen: true, sInput: true, sQuery: "new", sBusy: true, sSeq: 2,
		sRes: []engine.Track{{ID: "old", Kind: "song", Title: "Old"}}}
}

func TestNothingOfTheLastSearchPlaysWhileSearching(t *testing.T) {
	m := hit(t, hit(t, busySearch(), "down"), "enter")
	if m.loading != "" || len(m.curList()) != 0 {
		t.Errorf("loading %q, list %v", m.loading, m.curList())
	}
}

func TestASearchWithNothingFoundStaysInTheBox(t *testing.T) {
	next, _ := busySearch().Update(searchMsg{seq: 2})
	m := hit(t, next.(model), "m")
	if m.sQuery != "newm" {
		t.Errorf("query %q", m.sQuery)
	}
}

func TestFilteringKeepsMarksThatMakeAnotherLetter(t *testing.T) {
	for _, differ := range [][2]string{{"กิน", "กัน"}, {"мои", "мой"}, {"की", "कि"}} {
		if sortKey(differ[0]) == sortKey(differ[1]) {
			t.Errorf("%s matches %s", differ[0], differ[1])
		}
	}
	for _, same := range [][2]string{{"Beyoncé", "beyonce"}, {"Ελλάς", "ελλας"}, {"ёлка", "елка"}, {"مُحَمَّد", "محمد"}, {"أحمد", "احمد"}, {"שָׁלוֹם", "שלום"}} {
		if sortKey(same[0]) != sortKey(same[1]) {
			t.Errorf("%s does not match %s", same[0], same[1])
		}
	}
}

func libraryOpen(sec int) model {
	m := model{w: 120, h: 40, phase: phaseReady, marq: &marquee{}, viz: &vizState{}, cursor: &cursor{}}
	m.lib.open = true
	m.lib.showSection(sec)
	return m
}

func rows(ids ...string) []libEntry {
	var out []libEntry
	for _, id := range ids {
		out = append(out, libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: id, Kind: "song", Title: id}}})
	}
	return out
}

func TestRemovingASongLeavesApplesListsAlone(t *testing.T) {
	// nor do the made-for-you list and the charts, which are Apple's
	for sec, left := range map[int]int{secMade: 2, secCharts: 2, secSongs: 1} {
		m := libraryOpen(sec)
		m.lib.lists[sec] = rows("i.1", "i.2")
		m.lib.open = false
		next, _ := m.gotDeleted(deletedMsg{what: deletion{kind: "song", id: "i.1", name: "x"}})
		if got := len(next.(model).lib.lists[sec]); got != left {
			t.Errorf("section %d: %d rows, want %d", sec, got, left)
		}
	}
	for opened, left := range map[string]int{"123": 2, "pl.abc": 2, "l.abc": 1} {
		m := libraryOpen(secMade)
		m.lib.level, m.lib.opened = levelOpen, rows(opened)[0]
		m.lib.tracks = rows("i.1", "i.2")
		m.lib.open = false // nothing is read again
		next, _ := m.gotDeleted(deletedMsg{what: deletion{kind: "song", id: "i.1", name: "x"}})
		if got := len(next.(model).lib.tracks); got != left {
			t.Errorf("%s: %d rows, want %d", opened, got, left)
		}
	}
}

func TestAnAnswerFromBeforeADeletionIsDropped(t *testing.T) {
	m := libraryOpen(secSongs)
	m.lib.asked[secSongs] = true // on its way
	old := libraryListMsg{sec: secSongs, items: []engine.LibraryItem{rows("i.1")[0].LibraryItem}, turn: m.lib.turn}
	m.lib.open = false
	next, _ := m.gotDeleted(deletedMsg{what: deletion{kind: "song", id: "i.1", name: "x"}})
	m = next.(model)
	m.libraryList(old)
	if len(m.lib.lists[secSongs]) != 0 || m.lib.asked[secSongs] {
		t.Errorf("came back: %v, asked %v", m.lib.lists[secSongs], m.lib.asked[secSongs])
	}
}

func TestTheSongMenuOnAnotherKindOfRowIsNotThePlayingSongs(t *testing.T) {
	m := libraryOpen(secArtists)
	m.st.Now = engine.Track{ID: "9", Kind: "song", Title: "Playing"}
	m.lib.level = levelList
	m.lib.lists[secArtists] = []libEntry{{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: "r.1", Kind: "artist", Title: "A"}}}}
	if got, _ := m.selected(); got.ID != "" {
		t.Errorf("about %+v", got)
	}
}

func TestASongStatusForAnotherPlaylistIsDropped(t *testing.T) {
	m := libraryOpen(secSongs)
	m.menu = &popupMenu{kind: menuSong, song: engine.Track{ID: "i.1"}, playlist: "p.2"}
	m.gotSongStatus(songStatusMsg{id: "i.1", playlist: "p.1", own: true})
	if m.menu.own || m.menu.status != nil {
		t.Error("took the answer for the other playlist")
	}
}

func sleeping(pos time.Duration) model {
	m := model{phase: phaseReady, marq: &marquee{}, st: engine.State{Playing: true, Dur: 3 * time.Minute, Pos: pos,
		Now: engine.Track{ID: "1"}}, sleepSong: "1"}
	return m
}

func TestEndOfSongTimerFollowsASongChosenByHand(t *testing.T) {
	m := sleeping(30 * time.Second)
	m.checkSleep(time.Now())
	m.st.Now.ID, m.st.Pos = "2", 0 // "n", early in the song
	if cmd := m.checkSleep(time.Now()); cmd != nil || m.sleepSong != "2" || !m.st.Playing {
		t.Errorf("paused, or lost: %q", m.sleepSong)
	}
	// and a song that runs out still ends the listening
	m = sleeping(3*time.Minute - time.Second)
	m.checkSleep(time.Now())
	m.st.Now.ID, m.st.Pos = "2", 0
	if cmd := m.checkSleep(time.Now()); cmd == nil || m.st.Playing {
		t.Error("did not pause at the end")
	}
}

// longAlbum is an ALBUM panel of 40 songs with the 31st playing.
func longAlbum(t *testing.T) model {
	m, _ := panelModel(t, 200, 30, "queue", "album")
	m = fetched(t, m)
	s := m.pn.slot("album")
	s.items = nil
	for i := range 40 {
		s.items = append(s.items, libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: "s" + string(rune('A'+i)), Kind: "song", Title: "Track" + string(rune('A'+i))}}})
	}
	m.st.Now.ID = "s" + string(rune('A'+30))
	s.key = m.st.Now.ID
	s.sel, s.moved = 1, true // moved there before, then left
	return m
}

func TestClickingTheAlbumPanelPlaysTheRowClicked(t *testing.T) {
	m := longAlbum(t)
	r := m.layout().extra["album"]
	n := r.h - 3
	top := m.pn.slot("album").items[listStart(30, 40, n)].Title
	next, _ := m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model).loading; got != top {
		t.Errorf("plays %q, clicked %q", got, top)
	}
}

func TestTheWheelScrollsAnAlbumPanelWithoutTheKeys(t *testing.T) {
	m := longAlbum(t)
	r := m.layout().extra["album"]
	for range 5 {
		next, _ := m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + 3, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
		m = next.(model)
	}
	s := m.pn.slot("album")
	if got := m.panelRow("album", s); got != 25 || m.focus == focusPanel {
		t.Errorf("row %d, focus %d", got, m.focus)
	}
	m.st.Now.ID = "sB" // the next song is followed again
	if got := m.panelRow("album", s); got != 1 {
		t.Errorf("row %d after the song changed", got)
	}
}
