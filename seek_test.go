package main

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

// A state poll taken before the player has moved must not drag the bar back.
func TestOldPositionDoesNotUndoASeek(t *testing.T) {
	m := tabModel(100, 34)
	m.focus = focusPlayer
	song := engine.State{Authed: true, Now: engine.Track{ID: "1"}, Pos: 86 * time.Second, Dur: 364 * time.Second}
	m.st = song
	left := tea.KeyMsg{Type: tea.KeyLeft}

	m, _ = update(m, left)
	m, _ = update(m, stateMsg{st: song})
	if m.st.Pos != 81*time.Second {
		t.Fatalf("after one stale poll pos = %v, want 81s", m.st.Pos)
	}
	m, _ = update(m, left)
	m, _ = update(m, stateMsg{st: song})
	if m.st.Pos != 76*time.Second {
		t.Fatalf("a second press gave %v, want 76s", m.st.Pos)
	}

	// Once the player is there, its clock is followed again.
	there := song
	there.Pos = 76 * time.Second
	m, _ = update(m, stateMsg{st: there})
	later := song
	later.Pos = 120 * time.Second
	if got, _ := update(m, stateMsg{st: later}); got.st.Pos != 120*time.Second {
		t.Fatalf("pos = %v, want the player's 120s", got.st.Pos)
	}
}

func TestASeekThatNeverHappensIsGivenUp(t *testing.T) {
	m := tabModel(100, 34)
	m.focus = focusPlayer
	song := engine.State{Authed: true, Now: engine.Track{ID: "1"}, Pos: 86 * time.Second, Dur: 364 * time.Second}
	m.st = song
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyLeft})
	m.t += 11
	if got, _ := update(m, stateMsg{st: song}); got.st.Pos != 86*time.Second {
		t.Fatalf("pos = %v, want the player's 86s", got.st.Pos)
	}
}

func TestSeekDoesNothingWhileTheSongBeforeIsStillHeard(t *testing.T) {
	m := model{st: engine.State{Pos: 179 * time.Second, Dur: 180 * time.Second, Trailing: true}}
	got, cmd := m.seek(174 * time.Second)
	if cmd != nil || got.seeking || got.st.Pos != m.st.Pos {
		t.Errorf("seeking %v at %v, command %v", got.seeking, got.st.Pos, cmd != nil)
	}
}
