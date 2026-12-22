package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
	tea "github.com/charmbracelet/bubbletea"
)

func longQueue(pos int) engine.State {
	q := make([]engine.Track, 80)
	for i := range q {
		q[i] = engine.Track{ID: fmt.Sprint(i), Title: fmt.Sprintf("Track%02d", i)}
	}
	return engine.State{Authed: true, Queue: q, QueuePos: pos, Now: q[pos]}
}

func shows(t *testing.T, m model, title string) {
	t.Helper()
	if !strings.Contains(m.queuePanel(60, 31), "▶ "+title) {
		t.Errorf("%s is playing but out of sight", title)
	}
}

// The list moves along as the playing track goes down it.
func TestTheQueueFollowsThePlayingTrack(t *testing.T) {
	m := model{phase: phaseReady, w: 208, h: 54, st: longQueue(0)}
	for i := 1; i < 80; i++ {
		next, _ := m.Update(stateMsg{st: longQueue(i)}) // the player moved on
		m = next.(model)
		shows(t, m, fmt.Sprintf("Track%02d", i))
	}
}

func TestTheQueueFollowsSkipping(t *testing.T) {
	m := model{phase: phaseReady, w: 208, h: 54, st: longQueue(28)}
	for _, want := range []string{"Track29", "Track30", "Track31"} {
		next, _ := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
		m = next.(model)
		shows(t, m, want)
	}
}

// Looking further down the list is not undone by the next poll.
func TestBrowsingTheQueueStaysPut(t *testing.T) {
	m := model{phase: phaseReady, w: 208, h: 54, st: longQueue(3), selIdx: 60}
	next, _ := m.Update(stateMsg{st: longQueue(3)})
	if got := next.(model).selIdx; got != 60 {
		t.Errorf("the selection moved to %d", got)
	}
}
