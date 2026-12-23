package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

func step(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	next, _ := m.Update(msg)
	return next.(model)
}

func TestPanelsAreReadAgainAfterAWrite(t *testing.T) {
	m, src := panelModel(t, 160, 30, "favorites", "recently_added")
	m = fetched(t, m)
	*src.calls = nil
	next, cmd := m.Update(wroteMsg{note: "added"})
	m = follow(t, next.(model), cmd)
	if m.note != "added" || len(*src.calls) == 0 {
		t.Errorf("note %q, asked %v", m.note, *src.calls)
	}
}

func TestAFailedPanelTriesAgain(t *testing.T) {
	m, src := panelModel(t, 160, 30, "info")
	src.err = errors.New("no network")
	m.src = src
	m = fetched(t, m)
	*src.calls = nil
	m = fetched(t, m)
	if len(*src.calls) != 0 {
		t.Errorf("asked again at once: %v", *src.calls)
	}
	m.t += retryAfter + 1
	src.err = nil
	m.src = src
	m = fetched(t, m)
	expect(t, body(m, "info", 60, 12), "2020-08-05")
}

func TestARepeatedSongCountsEachTime(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "most_played")
	for range 3 {
		m.st.Dur = time.Minute
		for s := range 60 {
			m.st.Pos = time.Duration(s) * time.Second
			m.listen(time.Second)
		}
	}
	if got := m.pn.stats.Played["1"].Count; got != 3 {
		t.Errorf("counted %d", got)
	}
}

func TestTimeAdvancesByTheClockNotTheTick(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "stats")
	at := timeNow()
	m = step(t, m, tickMsg(at))
	before, heard := m.t, m.pn.stats.Seconds
	m = step(t, m, tickMsg(at.Add(200*time.Millisecond)))
	if d := m.t - before; d < 0.19 || d > 0.21 {
		t.Errorf("time moved %v", d)
	}
	if d := m.pn.stats.Seconds - heard; d < 0.19 || d > 0.21 {
		t.Errorf("heard %v", d)
	}
}

func TestTheVisualizerIsTriedAgainAfterAFailure(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "queue", "visualizer")
	m.failVisualizer()
	at := timeNow()
	m = step(t, m, tickMsg(at))
	if m.vizOpening {
		t.Fatal("at once")
	}
	m.t += retryAfter + 1
	m = step(t, m, tickMsg(at.Add(time.Second/30)))
	if !m.vizOpening {
		t.Error("never again")
	}
}

func TestALayoutWithoutAVisualizerStopsListening(t *testing.T) {
	m := layoutModel(t, "[ui.layout]\ncolumns = [[\"queue\"], [\"visualizer\"]]\n[ui.layouts.b]\ncolumns = [[\"queue\"]]\n")
	m.vizLive, m.vizOpening = true, true
	m = nextLayout(t, m)
	if m.vizLive || m.vizOpening {
		t.Error("still capturing")
	}
}

func TestMutingPastFullVolumeGivesItBack(t *testing.T) {
	m := model{sysOK: true, sysLevel: 130, sys: newSystemVolume(nil)}
	m.applyVolume()
	m, _ = m.toggleMute()
	m.sysLevel, m.sysMuted = 0, false // as the system then reports it
	m.applyVolume()
	m, _ = m.toggleMute()
	if m.sysLevel != 130 {
		t.Errorf("%d%%", m.sysLevel)
	}
}

func TestASmallSeekIsNotUndoneByAnOlderAnswer(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "queue")
	m.st.Pos = 61 * time.Second
	m, _ = m.seek(62 * time.Second)
	old := engine.State{Authed: true, Playing: true, Pos: 61 * time.Second, Dur: m.st.Dur, Now: m.st.Now, Fine: true}
	m = step(t, m, stateMsg{st: old})
	if !m.seeking {
		t.Error("took the position from before for the one asked for")
	}
}

func TestNoMonthOfTheHeatmapGoesUnnamed(t *testing.T) {
	old := timeNow
	defer func() { timeNow = old }()
	m, _ := panelModel(t, 200, 40, "heatmap")
	for n := range 366 {
		now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local).AddDate(0, 0, n)
		timeNow = func() time.Time { return now }
		head := strings.Split(body(m, "heatmap", 33, 10), "\n")[0] // 14 weeks
		for back := range 3 {
			month := time.Date(now.Year(), now.Month()-time.Month(back), 1, 12, 0, 0, 0, time.Local).Month().String()[:3]
			// a month begun in the last column has no room yet
			if back == 0 && now.Day() <= 14 {
				continue
			}
			if !strings.Contains(head, month) {
				t.Fatalf("%s: no %s in %q", now.Format(time.DateOnly), month, head)
			}
		}
	}
}
