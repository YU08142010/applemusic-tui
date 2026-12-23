package main

import (
	"image"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/x/ansi"
)

func albumItems() []engine.LibraryItem {
	track := func(id, title string, disc, n int) engine.LibraryItem {
		return engine.LibraryItem{Track: engine.Track{ID: id, Kind: "song", Title: title, Artist: "The Beatles"}, Disc: disc, Number: n, Year: 1968}
	}
	// deliberately out of order
	return []engine.LibraryItem{
		track("3", "Birthday", 2, 1), track("1", "Back in the USSR", 1, 1), track("2", "Dear Prudence", 1, 2),
	}
}

// onAlbum has a library album open with its songs.
func onAlbum(t *testing.T) model {
	m := libModel(t, 208, 54)
	m, _ = typeKeys(t, m, "j", "j", "enter", "enter") // Albums, the first one
	if m.lib.level != levelOpen {
		t.Fatal("no album open")
	}
	return feed(m, libraryTracksMsg{id: m.lib.opened.ID, items: albumItems()})
}

func rightText(m model) string {
	lay := m.layout()
	return ansi.Strip(m.listPanel(m.lib, true, lay.vw, lay.qh))
}

func TestAnAlbumShowsCoverButtonsAndNumberedDiscs(t *testing.T) {
	got := rightText(onAlbum(t))
	at := 0
	for _, want := range []string{"░░░░", "The Beatles · 1968", "▶ Play", "⇄ Shuffle", "Disc 1", "1  Back in the USSR", "2  Dear Prudence", "Disc 2", "1  Birthday"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("no %q after byte %d:\n%s", want, at, got)
		}
		at += i + len(want)
	}
}

func TestAnAlbumCoverIsDrawn(t *testing.T) {
	m := onAlbum(t)
	m = feed(m, listArtMsg{id: m.lib.opened.ID, img: image.NewRGBA(image.Rect(0, 0, 8, 8))})
	if strings.Contains(rightText(m), "░░░░") {
		t.Error("still the placeholder")
	}
}

func TestOneDiscHasNoDiscRule(t *testing.T) {
	m := onAlbum(t)
	m.lib.busy = true
	m = feed(m, libraryTracksMsg{id: m.lib.opened.ID, items: albumItems()[1:]})
	if strings.Contains(rightText(m), "Disc") {
		t.Error("a rule for the only disc")
	}
}

func TestPlayAndShuffleAreAboveTheSongs(t *testing.T) {
	m := onAlbum(t)
	if m.lib.cursorAt() != -1 || m.lib.shuf {
		t.Fatalf("opens on %d shuffle=%v, want Play", m.lib.cursorAt(), m.lib.shuf)
	}
	m, _ = typeKeys(t, m, "right")
	if !m.lib.shuf {
		t.Error("→ should go to Shuffle")
	}
	m, _ = typeKeys(t, m, "left")
	if m.lib.shuf {
		t.Error("← should go back to Play")
	}
	m, _ = typeKeys(t, m, "j")
	if m.lib.cursorAt() != 0 {
		t.Error("↓ should reach the first song")
	}
	m, _ = typeKeys(t, m, "k")
	if m.lib.cursorAt() != -1 {
		t.Error("↑ should reach the buttons")
	}
	m, cmd := typeKeys(t, m, "enter")
	if cmd == nil || m.source != m.lib.opened.Title {
		t.Errorf("Play: cmd=%v source=%q", cmd != nil, m.source)
	}
}

// withPlayNext has one song chosen to play next.
func withPlayNext(m model) model {
	m.st.QueuePos = 1
	m.st.Queue[3].Next = true
	return m
}

func TestReplacingTheQueueAsksWhenSongsArePlayingNext(t *testing.T) {
	m := withPlayNext(onAlbum(t))
	m, cmd := typeKeys(t, m, "enter")
	if m.confirm == nil || cmd != nil {
		t.Fatalf("no question: confirm=%v cmd=%v", m.confirm != nil, cmd != nil)
	}
	if got := ansi.Strip(m.View()); !strings.Contains(got, "Clear Playing Next?") {
		t.Fatal("the question is not on screen")
	}
	no, cmd := typeKeys(t, m, "esc")
	if no.confirm != nil || cmd != nil || no.source != "" {
		t.Errorf("cancel: confirm=%v cmd=%v source=%q", no.confirm != nil, cmd != nil, no.source)
	}
	yes, cmd := typeKeys(t, m, "enter")
	if yes.confirm != nil || cmd == nil || yes.source == "" {
		t.Errorf("clear: confirm=%v cmd=%v source=%q", yes.confirm != nil, cmd != nil, yes.source)
	}
}

func TestClickingTheQuestion(t *testing.T) {
	m := withPlayNext(onAlbum(t))
	m, _ = typeKeys(t, m, "enter")
	left, top := dialogOrigin(m.w, m.h, m.confirmDialog())
	labelAt := dialogButtonX(clearButtons)
	no := click(m, left+labelAt+len([]rune(clearButtons[0]))+dialogGap+1, top+dialogButtonRow)
	if no.confirm != nil || no.source != "" {
		t.Errorf("Cancel: confirm=%v source=%q", no.confirm != nil, no.source)
	}
	yes := click(m, left+labelAt+1, top+dialogButtonRow)
	if yes.confirm != nil || yes.source == "" {
		t.Errorf("Clear: confirm=%v source=%q", yes.confirm != nil, yes.source)
	}
}

// A song already gone by is not waiting to be played.
func TestAPlayedNextSongAsksNothing(t *testing.T) {
	m := onAlbum(t)
	m.st.QueuePos = 3
	m.st.Queue[2].Next, m.st.Queue[3].Next = true, true
	m, cmd := typeKeys(t, m, "enter")
	if m.confirm != nil || cmd == nil {
		t.Fatalf("confirm=%v cmd=%v", m.confirm != nil, cmd != nil)
	}
}

func TestAPlaysTheChosenThingNext(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []string
		note string
	}{
		{"a song", []string{"j"}, "playing next: Back in the USSR"},
		{"the open album", nil, "playing next: Abbey Road"},
		{"an album in the list", []string{"esc"}, "playing next: Abbey Road"},
	} {
		m := onAlbum(t)
		m, _ = typeKeys(t, m, c.keys...)
		m, cmd := typeKeys(t, m, "A")
		if cmd == nil || m.note != c.note || m.confirm != nil {
			t.Errorf("%s: cmd=%v note=%q", c.name, cmd != nil, m.note)
		}
	}
	m := libModel(t, 208, 54)
	_, cmd := typeKeys(t, m, "j", "enter", "A") // an artist
	if cmd != nil {
		t.Error("an artist cannot be played next")
	}
}

func TestTheQueueSaysWhatItIs(t *testing.T) {
	m := mouseModel(208, 54, 5)
	m.st.QueuePos, m.source = 1, "The Beatles"
	m.st.Queue[2].Next = true
	if got := m.queueTitle(); !strings.HasPrefix(got, "QUEUE · The Beatles · 2/5 · ") {
		t.Errorf("title = %q", got)
	}
	got := ansi.Strip(m.queuePanel(70, 40))
	at := 0
	for _, want := range []string{"Track00", "NOW PLAYING", "▶ Track01", "PLAYING NEXT", "Track02", "FROM The Beatles", "Track03"} {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("no %q in order:\n%s", want, got)
		}
		at += i + len(want)
	}
	m.source = ""
	if got := ansi.Strip(m.queuePanel(70, 40)); !strings.Contains(got, "UP NEXT") {
		t.Errorf("no UP NEXT:\n%s", got)
	}
}

func TestClickingAQueueRowUnderTheRules(t *testing.T) {
	m := mouseModel(208, 54, 5)
	m.st.QueuePos = 1
	m.eng = &engine.Engine{}
	lay := m.layout()
	lines := strings.Split(ansi.Strip(m.queuePanel(lay.qw, lay.qh)), "\n")
	for row, line := range lines {
		if strings.Contains(line, "Track03") {
			if got := click(m, 5, lay.queueTop()+row); got.selIdx != 3 {
				t.Errorf("clicked Track03, chose %d", got.selIdx)
			}
			return
		}
	}
	t.Fatal("Track03 not shown")
}
