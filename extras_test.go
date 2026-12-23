package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/lyrics"
)

func lyricLines(texts ...string) []lyrics.Line {
	var out []lyrics.Line
	for _, s := range texts {
		out = append(out, lyrics.Line{Text: s})
	}
	return out
}

func tickAfter(t *testing.T, m model, seconds float64) model {
	t.Helper()
	m.t += seconds
	next, _ := m.Update(tickMsg(timeNow()))
	return next.(model)
}

func saverModel(t *testing.T, config string) model {
	m, _ := panelModel(t, 120, 30, "queue")
	for k, v := range parseConfig(strings.NewReader(config)) {
		m.cfg[k] = v
	}
	return m.applySettings()
}

func TestScreensaverComesAfterTheSetTimeAndAKeyOnlyWakes(t *testing.T) {
	m := saverModel(t, "[ui]\nscreensaver = true\nscreensaver_after = 2\n")
	m.ly.Lines = lyricLines("夢ならば")
	if m = tickAfter(t, m, 100); m.saver {
		t.Fatal("too soon")
	}
	if m = tickAfter(t, m, 30); !m.saver {
		t.Fatal("not after two minutes")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "夢ならば") || strings.Contains(view, "QUEUE") {
		t.Errorf("view:\n%s", view)
	}
	for _, l := range strings.Split(view, "\n") {
		if width(l) > m.w {
			t.Fatalf("a line is %d wide", width(l))
		}
	}
	playing := m.st.Playing
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	m = next.(model)
	if m.saver || cmd != nil || m.st.Playing != playing {
		t.Error("the key that wakes did something")
	}
	if m = tickAfter(t, m, 100); m.saver {
		t.Error("the time starts again")
	}
	m = tickAfter(t, m, 30)
	next, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if next.(model).saver {
		t.Error("the mouse does not wake")
	}
}

func TestScreensaverIsOffByDefaultAndNeverCoversAQuestion(t *testing.T) {
	if m := tickAfter(t, saverModel(t, ""), 3600); m.saver {
		t.Error("on without being asked for")
	}
	on := "[ui]\nscreensaver = true\n"
	m := saverModel(t, on)
	m.quitOpen = true
	if tickAfter(t, m, 3600).saver {
		t.Error("covers the quit question")
	}
	m = saverModel(t, on)
	m.phase = phaseBoot
	if tickAfter(t, m, 3600).saver {
		t.Error("covers signing in")
	}
	for value, key := range map[string]string{"0": "screensaver_after", "yes please": "screensaver"} {
		got := configMistakes(strings.NewReader("[ui]\n" + key + " = \"" + value + "\"\n"))
		if len(got) != 1 {
			t.Errorf("%s = %s: %v", key, value, got)
		}
	}
}

func TestThemeFollowsTheTimeOfDay(t *testing.T) {
	cfg := parseConfig(strings.NewReader("[theme]\nname = \"nord\"\nnight = \"dracula\"\nday_starts = \"06:30\"\nnight_starts = \"18:00\"\n"))
	at := func(cfg map[string]string, clock string) string {
		v, _ := time.ParseInLocation("15:04", clock, time.Local)
		return themeNameAt(cfg, v)
	}
	for clock, want := range map[string]string{"06:29": "dracula", "06:30": "nord", "17:59": "nord", "18:00": "dracula", "00:00": "dracula"} {
		if got := at(cfg, clock); got != want {
			t.Errorf("%s: %s, want %s", clock, got, want)
		}
	}
	// night that starts earlier in the day than day does
	cfg = parseConfig(strings.NewReader("[theme]\nday = \"mono\"\nnight = \"nord\"\nday_starts = \"20:00\"\nnight_starts = \"04:00\"\n"))
	for clock, want := range map[string]string{"23:00": "mono", "03:59": "mono", "04:00": "nord", "19:59": "nord"} {
		if got := at(cfg, clock); got != want {
			t.Errorf("%s: %s, want %s", clock, got, want)
		}
	}
	if got := at(map[string]string{"theme.name": "nord"}, "23:00"); got != "nord" {
		t.Errorf("without day or night: %s", got)
	}
}

func TestThemeSwitchesWhileRunning(t *testing.T) {
	defer applyTheme(themes[0])
	defer func(f func() time.Time) { timeNow = f }(timeNow)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	timeNow = func() time.Time { return now }
	m := saverModel(t, "[theme]\nday = \"nord\"\nnight = \"dracula\"\naccent_lo = \"#010203\"\n")
	m = tickAfter(t, m, 1)
	if accent != themeByName("nord").accent || string(accentLo) != "#010203" {
		t.Fatalf("day: %v %v", accent, accentLo)
	}
	now = now.Add(8 * time.Hour)
	m = tickAfter(t, m, 1)
	if accent != themeByName("dracula").accent || string(accentLo) != "#010203" {
		t.Fatalf("night: %v %v", accent, accentLo)
	}
}

func TestThemeTimeMistakesAreReported(t *testing.T) {
	for _, line := range []string{`day = "nope"`, `night = "nope"`, `day_starts = "25:00"`, `night_starts = "7pm"`} {
		if got := configMistakes(strings.NewReader("[theme]\n" + line + "\n")); len(got) != 1 {
			t.Errorf("%s: %v", line, got)
		}
	}
	if got := configMistakes(strings.NewReader("[theme]\nday = \"system\"\nnight = \"auto\"\nday_starts = \"7:00\"\n")); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

const twoLayouts = `[ui.layout]
columns = [["queue"], ["lyrics"]]
[ui.layouts.work]
columns = [["queue"], ["clock"]]
[ui.layouts.big]
rows = [["visualizer"], ["lyrics"]]
visualizer_style = "fire"
`

func layoutModel(t *testing.T, config string) model {
	m, _ := panelModel(t, 160, 40, "queue")
	m.cfg = parseConfig(strings.NewReader(config))
	m = m.applySettings()
	return m.startLayout()
}

// nextLayout takes the layout after this one from the list.
func nextLayout(t *testing.T, m model) model {
	t.Helper()
	return hit(t, hit(t, hit(t, m, "L"), "L"), "enter")
}

func TestLCyclesTheLayoutsAndRemembers(t *testing.T) {
	m := layoutModel(t, twoLayouts)
	var seen []string
	for range 4 {
		seen = append(seen, m.layoutName())
		m = nextLayout(t, m)
	}
	if got := strings.Join(seen, " "); got != "standard work big standard" {
		t.Errorf("L went %s", got)
	}
	if m.layoutName() != "work" || !strings.Contains(m.note, "layout: work") || !m.tile.has("clock") {
		t.Errorf("at %s, note %q", m.layoutName(), m.note)
	}
	m = nextLayout(t, m)
	if vizModeName(m.vizMode) != "fire" || m.noViz {
		t.Errorf("the layout's visualizer: %s", vizModeName(m.vizMode))
	}
	again := m.startLayout()
	if again.layoutName() != "big" {
		t.Errorf("next start: %s", again.layoutName())
	}
	// a name that is gone falls back
	m.cfg = parseConfig(strings.NewReader("[ui.layout]\ncolumns = [[\"queue\"]]\n"))
	if got := m.startLayout().layoutName(); got != "standard" {
		t.Errorf("removed name: %s", got)
	}
}

func TestFocusStaysSaneAfterALayoutSwitch(t *testing.T) {
	m := layoutModel(t, "[ui.layouts.one]\ncolumns = [[\"clock\"]]\n")
	m = nextLayout(t, m)
	if m.focus != focusPlayer {
		t.Errorf("focus is %d with no queue on the screen", m.focus)
	}
}

func TestLayoutMistakesAreReportedPerLayout(t *testing.T) {
	got := configMistakes(strings.NewReader("[ui.layouts.a]\ncolumns = [[\"nothing\"]]\n[ui.layouts.b]\ncolumns = [[\"queue\"]]\nwidths = [200]\n[ui.layouts.c]\ncolour = 1\n"))
	if len(got) != 3 {
		t.Fatalf("%v", got)
	}
	if len(configMistakes(strings.NewReader(twoLayouts))) != 0 {
		t.Error("a correct one is reported")
	}
}
