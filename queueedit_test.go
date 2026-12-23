package main

import (
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/x/ansi"
)

func onQueue() model {
	m := mouseModel(208, 54, 5)
	m.eng = &engine.Engine{}
	m.st.QueuePos = 1
	for i := range m.st.Queue {
		m.st.Queue[i].ID = m.st.Queue[i].Title
	}
	m.st.Now = m.st.Queue[1]
	return m
}

func TestXRemovesAnUpcomingSong(t *testing.T) {
	m := onQueue()
	for _, i := range []int{0, 1} {
		m.selIdx = i
		if got, cmd := typeKeys(t, m, "x"); cmd != nil || len(got.st.Queue) != 5 {
			t.Errorf("removed %d, which has played or is playing", i)
		}
	}
	m.selIdx = 3
	got, cmd := typeKeys(t, m, "x")
	if cmd == nil || len(got.st.Queue) != 4 || got.st.Queue[3].Title != "Track04" || got.note != "removed: Track03" {
		t.Fatalf("cmd=%v queue=%d note=%q", cmd != nil, len(got.st.Queue), got.note)
	}
	if len(m.st.Queue) != 5 || m.st.Queue[3].Title != "Track03" {
		t.Error("the earlier state was written over")
	}
}

func TestSongsAddedLastHaveTheirOwnRule(t *testing.T) {
	m := onQueue()
	m.source = "Abbey Road"
	m.st.Queue[4].Last = true
	got := ansi.Strip(m.queuePanel(70, 40))
	at := 0
	for _, want := range []string{"FROM Abbey Road", "Track03", "ADDED LAST", "Track04"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("no %q in order:\n%s", want, got)
		}
		at += i + len(want)
	}
	if !m.playingNext() {
		t.Error("replacing the queue would drop a song added last without asking")
	}
}

func TestAPlaysTheChosenThingLast(t *testing.T) {
	m := onAlbum(t)
	m, cmd := typeKeys(t, m, "a")
	if cmd == nil || m.note != "added to queue: Abbey Road" || m.acctOpen {
		t.Errorf("cmd=%v note=%q account=%v", cmd != nil, m.note, m.acctOpen)
	}
	if got, _ := typeKeys(t, m, "u"); !got.acctOpen {
		t.Error("u should open the account")
	}
}

func TestTheSongsListHasPlayAndShuffle(t *testing.T) {
	m := libModel(t, 208, 54)
	m, _ = typeKeys(t, m, "j", "j", "j", "enter") // Songs
	if m.lib.cursorAt() != -1 {
		t.Fatalf("cursor %d, want the buttons", m.lib.cursorAt())
	}
	if got := rightText(m); !strings.Contains(got, "▶ Play") || !strings.Contains(got, "⇄ Shuffle") {
		t.Fatalf("no buttons:\n%s", got)
	}
	m, _ = typeKeys(t, m, "right")
	if !m.lib.shuf {
		t.Error("→ should go to Shuffle")
	}
	m, cmd := typeKeys(t, m, "enter")
	if cmd == nil || m.source != "Songs" {
		t.Errorf("cmd=%v source=%q", cmd != nil, m.source)
	}
}

func TestAnArtistsSongsHavePlayAndShuffle(t *testing.T) {
	m := libModel(t, 208, 54)
	m, _ = typeKeys(t, m, "j", "enter", "enter") // the first artist
	if m.lib.cursorAt() != -1 || !strings.Contains(rightText(m), "▶ Play") {
		t.Fatalf("cursor %d:\n%s", m.lib.cursorAt(), rightText(m))
	}
	m, cmd := typeKeys(t, m, "enter")
	if cmd == nil || m.source != "Billie Eilish" {
		t.Errorf("cmd=%v source=%q", cmd != nil, m.source)
	}
}

func TestGGoesToTheAlbumOrArtistOfASong(t *testing.T) {
	m := onQueue()
	m.selIdx = 3
	m, _ = typeKeys(t, m, "g")
	if m.goMenu == nil || m.goMenu.song.Title != "Track03" {
		t.Fatal("no menu for the chosen song")
	}
	if got := ansi.Strip(m.View()); !strings.Contains(got, "Go to Album") || !strings.Contains(got, "Go to Artist") {
		t.Fatal("the menu is not on screen")
	}
	if got, cmd := typeKeys(t, m, "esc"); got.goMenu != nil || cmd != nil {
		t.Error("esc should close it")
	}
	links := engine.SongLinks{Album: engine.Track{ID: "70", Kind: "album", Title: "Album"}, ArtistID: "700"}
	for row, artist := range []bool{false, true} {
		x := m
		if row == 1 {
			x, _ = typeKeys(t, x, "j")
		}
		x, cmd := typeKeys(t, x, "enter")
		if x.goMenu != nil || cmd == nil {
			t.Fatalf("row %d: nothing asked", row)
		}
		x = feed(x, songLinksMsg{links: links, artist: artist})
		if artist && (x.artist == nil || x.artist.id != "700") {
			t.Error("no artist page")
		}
		if !artist && (!x.page.open || x.page.opened.ID != "70") {
			t.Error("no album page")
		}
	}
	// away from the queue it is the playing song
	m = onQueue()
	m.focus, m.selIdx = focusPlayer, 3
	if m, _ = typeKeys(t, m, "g"); m.goMenu == nil || m.goMenu.song.Title != "Track01" {
		t.Error("want the playing song")
	}
}
