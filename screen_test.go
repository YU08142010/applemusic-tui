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

func TestInfoCutsALongValueWithAnEllipsis(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "info")
	s := &panelSlot{loaded: true}
	s.info.Composer = strings.Repeat("Composer Name, ", 8)
	for _, l := range strings.Split(ansi.Strip(m.infoBody(s, 30, 10)), "\n") {
		if strings.Contains(l, "composer") && !strings.HasSuffix(strings.TrimRight(l, " "), "…") {
			t.Errorf("%q", l)
		}
	}
}
