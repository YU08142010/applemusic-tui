package main

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

func skipModel() model {
	q := []engine.Track{{ID: "a", Title: "A", Duration: time.Minute}, {ID: "b", Title: "B", Duration: 2 * time.Minute}, {ID: "c", Title: "C", Duration: 3 * time.Minute}}
	return model{phase: phaseReady, w: 100, h: 30, st: engine.State{Queue: q, Now: q[0], Pos: 30 * time.Second, Dur: time.Minute}}
}

func TestSkippingShowsTheTrackAtOnce(t *testing.T) {
	m, _ := skipModel().skip(1, nil)
	m, _ = m.skip(1, nil)
	if m.st.Now.ID != "c" || m.st.QueuePos != 2 || m.st.Pos != 0 || m.st.Dur != 3*time.Minute {
		t.Fatalf("%+v", m.st)
	}
	// a poll made before the player heard of it does not take it back
	old := skipModel().st
	next, _ := m.Update(stateMsg{st: old})
	if got := next.(model).st; got.Now.ID != "c" || got.QueuePos != 2 {
		t.Errorf("went back to %s", got.Now.ID)
	}
}

func TestSkippingPastTheEndLeavesTheScreenToThePlayer(t *testing.T) {
	m, _ := skipModel().skip(-1, nil)
	if m.st.Now.ID != "a" || m.skipping {
		t.Errorf("%+v", m.st.Now)
	}
	m = skipModel()
	m.st.Repeat = 2
	if m, _ = m.skip(-1, nil); m.st.Now.ID != "c" {
		t.Errorf("repeat all went to %s", m.st.Now.ID)
	}
}

// Each new track reports initializing for a moment while it loads. Presses in
// that moment count too.
func TestSkippingWhileATrackLoads(t *testing.T) {
	m := skipModel()
	for _, key := range []string{"n", "n"} {
		next, cmd := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		if m = next.(model); cmd == nil {
			t.Fatalf("%s was dropped", key)
		}
		m.st.Initializing = true
	}
	if m.st.Now.ID != "c" {
		t.Errorf("the cursor stayed on %s", m.st.Now.ID)
	}
}
