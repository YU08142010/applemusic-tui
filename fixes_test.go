package main

import (
	"strings"
	"testing"
	"time"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lastfm"
	tea "github.com/charmbracelet/bubbletea"
)

func TestASlashCanBeSearchedFor(t *testing.T) {
	m := model{phase: phaseReady, w: 100, h: 30, searchOpen: true, sInput: true}
	for _, r := range "AC/DC" {
		next, _ := m.updateSearch(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(model)
	}
	if m.sQuery != "AC/DC" {
		t.Errorf("query = %q", m.sQuery)
	}
	// from the list it still goes back to the box, adding nothing
	m.sInput = false
	next, _ := m.updateSearch(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	if m = next.(model); !m.sInput || m.sQuery != "AC/DC" {
		t.Errorf("input %v, query %q", m.sInput, m.sQuery)
	}
}

// Searches run side by side, so an earlier one can answer last.
func TestALateSearchDoesNotReplaceNewerResults(t *testing.T) {
	m := model{phase: phaseReady, w: 100, h: 30, searchOpen: true, sInput: true, sQuery: "song"}
	next, _ := m.updateSearch(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	old := m.sSeq
	m.sQuery = "songs"
	m, _ = m.typed()
	next, _ = m.updateSearch(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)

	next, _ = m.Update(searchMsg{res: []engine.Track{{ID: "old"}}, seq: old})
	if m = next.(model); !m.sBusy || len(m.sRes) != 0 {
		t.Errorf("busy %v, results %v", m.sBusy, m.sRes)
	}
	next, _ = m.Update(searchMsg{res: []engine.Track{{ID: "found"}}, seq: m.sSeq})
	next, _ = next.(model).Update(searchMsg{res: []engine.Track{{ID: "old"}}, seq: old})
	m = next.(model)
	if list := m.curList(); len(list) != 1 || list[0].ID != "found" || m.sInput {
		t.Errorf("list %v, input %v", list, m.sInput)
	}
}

func TestATrackPlayedAgainIsScrobbledAgain(t *testing.T) {
	m := model{scrobbler: &lastfm.Client{}, st: engine.State{Playing: true, Dur: time.Minute,
		Now: engine.Track{Title: "T", Artist: "A", Duration: time.Minute}}}
	count := 0
	play := func() {
		for i := 0; i < 60; i++ {
			m.st.Pos = time.Duration(i) * time.Second
			done := m.scrDone
			m.advanceScrobble(time.Second)
			if m.scrDone && !done {
				count++
			}
		}
	}
	play()
	play()
	if count != 2 {
		t.Errorf("scrobbled %d times for two plays", count)
	}
	// going back to the start in the middle of a play is not another one
	m.st.Pos = 40 * time.Second
	m.advanceScrobble(time.Second)
	m.st.Pos = 0
	m.advanceScrobble(time.Second)
	if !m.scrDone {
		t.Error("seeking back started a new play")
	}
}

func TestScrobbleNoticesLeaveLoadingAlone(t *testing.T) {
	m := model{phase: phaseReady, loading: "Album"}
	m.beginAudioInitialization()
	next, _ := m.Update(scrobbleMsg("scrobbled · x"))
	got := next.(model)
	if got.loading != "Album" || !got.audioInitializing() || got.note != "scrobbled · x" {
		t.Errorf("loading %q, initializing %v, note %q", got.loading, got.audioInitializing(), got.note)
	}
}

func TestLinesThatSetNothingAreReported(t *testing.T) {
	got := configMistakes(strings.NewReader("[browser]\nheadless false\n[theme\n= 1\n# a comment\n\n"))
	var lines []int
	for _, c := range got {
		lines = append(lines, c.line)
	}
	if len(got) != 3 || lines[0] != 2 || lines[1] != 3 || lines[2] != 4 {
		t.Errorf("mistakes = %+v", got)
	}
}
