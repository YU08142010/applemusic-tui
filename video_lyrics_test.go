package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// videoLyModel plays a video whose lyrics came with the song's timing.
func videoLyModel(t *testing.T) model {
	m := lyModel(t, true)
	m.st.Now.Kind = videoKind
	m.st.Dur, m.st.Pos = 240*time.Second, 200*time.Second
	return m
}

func TestAVideoLyricsDoNotFollow(t *testing.T) {
	m := videoLyModel(t)
	if m.lyCurrent() != -1 {
		t.Fatalf("a line is taken as sung: %d", m.lyCurrent())
	}
	later := m
	later.st.Pos = 20 * time.Second
	if a, b := m.lyricsText(60, 10), later.lyricsText(60, 10); a != b || !strings.Contains(a, "lineAa") {
		t.Fatalf("the lyrics moved with the video:\n%s\n%s", a, b)
	}
}

func TestAVideoLyricsDoNotSeek(t *testing.T) {
	m := videoLyModel(t)
	m, _ = typeKeys(t, m, "tab", "down", "down")
	m, cmd := typeKeys(t, m, "enter")
	if cmd != nil || m.st.Pos != 200*time.Second {
		t.Fatalf("enter sought to %v", m.st.Pos)
	}
	at := m.layout().lyr
	next, cmd := m.Update(tea.MouseMsg{X: at.x + 3, Y: at.y + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if cmd != nil || next.(model).st.Pos != 200*time.Second {
		t.Fatalf("a click sought to %v", next.(model).st.Pos)
	}
}

func TestAVideoLyricsStayWhereScrolled(t *testing.T) {
	m := videoLyModel(t)
	m, _ = typeKeys(t, m, "tab")
	for range 80 {
		m, _ = typeKeys(t, m, "down")
	}
	m.t += 10 * lyIdle
	if got := screen(m); !strings.Contains(got, "lineHc") || strings.Contains(got, "▸lineHc") {
		t.Fatalf("the last line should stay shown, without the cursor:\n%s", got)
	}
	m, _ = typeKeys(t, m, "up")
	if m.lyCursor != 58 {
		t.Fatalf("scrolling goes on from where it was, got %d", m.lyCursor)
	}
}

func TestAVideoLyricsScrollByWheel(t *testing.T) {
	m := videoLyModel(t)
	m.st.Pos = 0
	at := m.layout().lyr
	for range 80 {
		next, _ := m.Update(tea.MouseMsg{X: at.x + 3, Y: at.y + 3, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
		m = next.(model)
		m.t += 10 * lyIdle
	}
	if got := screen(m); !strings.Contains(got, "lineHc") {
		t.Fatalf("the wheel did not reach the end:\n%s", got)
	}
}

func TestAVideoHasNoBigLyricNorJump(t *testing.T) {
	m := videoLyModel(t)
	if got := m.bigLyricBody(60, 10); !strings.Contains(got, "no timing") {
		t.Fatalf("big lyric: %q", got)
	}
	for _, c := range m.paletteActions() {
		if strings.HasPrefix(c.name, "Lyrics: ") && strings.Contains(c.name, "line") {
			t.Fatalf("offered %q", c.name)
		}
	}
}

func TestASongAfterAVideoFollowsAgain(t *testing.T) {
	m := videoLyModel(t)
	m.st.Now.Kind, m.st.Pos = "", 9*time.Second
	if m.lyCurrent() != 2 {
		t.Fatalf("line %d", m.lyCurrent())
	}
}

func TestTheNextSongsLyricsStartAtTheTop(t *testing.T) {
	m := videoLyModel(t)
	m.lyCursor = 30
	st := m.st
	st.Now.ID = "2"
	m = step(t, m, stateMsg{st: st})
	if m.lyCursor != 0 {
		t.Fatalf("cursor left on line %d", m.lyCursor)
	}
}
