package main

// Faults seen on a real screen.

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
)

func TestAnEmptiedQueueKeepsNoLyricsOrCover(t *testing.T) {
	m := clearModel(t)
	id := m.st.Now.ID
	had := func(m model) model {
		m.lyFor, m.ly = id, lyrics.Lyrics{Lines: []lyrics.Line{{Text: "a line"}}}
		m.artFor, m.art = id, image.NewRGBA(image.Rect(0, 0, 4, 4))
		return m
	}
	check := func(how string, m model) {
		t.Helper()
		if len(m.ly.Lines) != 0 || m.art != nil || m.lyFor != "" || m.artFor != "" {
			t.Errorf("%s: lyrics %d, cover %v", how, len(m.ly.Lines), m.art != nil)
		}
	}
	next, _ := had(m).clearQueue()
	check("cleared", next.(model))

	next, _ = had(m).Update(stateMsg{st: engine.State{Authed: true, QueuePos: -1}})
	check("reported empty", next.(model))
}

func TestTheStarKeepsItsSpace(t *testing.T) {
	m := model{favs: map[string]bool{"1": true}}
	// a font may draw the star two cells wide, over the cell after it
	if got := ansi.Strip(m.marks("1", false)); !strings.HasSuffix(got, "★ ") {
		t.Errorf("%q", got)
	}
}

func TestInfoScrollsOnlyTheRowsThatDoNotFit(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "info")
	s := &panelSlot{loaded: true}
	s.info.Composer = "First Composer, 作曲者の名前, Κάποιος Συνθέτης, Last Composer"
	s.info.Genre = "Pop"
	row := func(label string) string {
		m.marq.next()
		for _, l := range strings.Split(ansi.Strip(m.infoBody(s, 30, 10)), "\n") {
			if strings.HasPrefix(l, " "+label) {
				if width(l) > 30 {
					t.Errorf("too wide: %q", l)
				}
				return l
			}
		}
		t.Fatalf("no %s row", label)
		return ""
	}
	first, genre := row("composer"), row("genre")
	if !strings.Contains(first, "First Composer") || strings.Contains(first, "…") {
		t.Errorf("start: %q", first)
	}
	seen := first
	for i := 0; i < 200; i++ {
		m.t += marqueeStep
		seen += "\n" + row("composer")
		if got := row("genre"); got != genre {
			t.Fatalf("a row that fits moved: %q", got)
		}
	}
	for _, want := range []string{"作曲者の名前", "Συνθέτης", "Last Composer"} {
		if !strings.Contains(seen, want) {
			t.Errorf("never shown: %q", want)
		}
	}

	m.stillTitles = true
	if got := strings.TrimRight(row("composer"), " "); !strings.HasSuffix(got, "…") {
		t.Errorf("still titles: %q", got)
	}
}

func TestInfoScrollsALongSongTitle(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "info")
	m.st.Now.ID, m.st.Now.Explicit = "1", true
	m.st.Now.Title = "A title far too long for a narrow panel, to the very end"
	title := func() string {
		m.marq.next()
		return strings.Split(ansi.Strip(m.infoBody(&panelSlot{loaded: true}, 30, 10)), "\n")[0]
	}
	seen := title()
	mark := ansi.Strip(explicit(true))
	for i := 0; i < 200; i++ {
		m.t += marqueeStep
		got := title()
		if width(got) > 30 || !strings.Contains(got, strings.TrimSpace(mark)) {
			t.Fatalf("%q", got)
		}
		seen += got
	}
	if !strings.Contains(seen, "the very end") {
		t.Error("the end of the title was never shown")
	}
}
