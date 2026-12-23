package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func withConfig(m model, toml string) model {
	m.cfg = parseConfig(strings.NewReader(toml))
	return m.applySettings()
}

func TestStartTab(t *testing.T) {
	if m := withConfig(mouseModel(120, 30, 1), ""); m.lib.open {
		t.Error("the Player tab is the default")
	}
	m := withConfig(mouseModel(120, 30, 1), "[ui]\nstart_tab = \"Library\"\n")
	if !m.lib.open || m.focus != focusQueue {
		t.Fatalf("open=%v focus=%v", m.lib.open, m.focus)
	}
	m.phase = phaseBoot
	next, cmd := m.Update(readyMsg{eng: &engine.Engine{}})
	if cmd == nil || !next.(model).lib.asked[m.lib.sec] {
		t.Error("the library was not loaded once the player was ready")
	}
}

func TestTitlesCanStayStill(t *testing.T) {
	long := strings.Repeat("abcdefghij ", 30)
	for _, toml := range []string{"", "[ui]\nscroll_titles = false\n"} {
		m := withConfig(mouseModel(80, 24, 2), toml)
		m.marq = &marquee{}
		m.st.Now = engine.Track{ID: "1", Title: long, Artist: "A"}
		view := func(at float64) string {
			m.t = at
			return ansi.Strip(m.transportPanel(80))
		}
		first, later := view(0), view(4)
		if still := first == later && strings.Contains(first, "…"); still != (toml != "") {
			t.Errorf("%q: still=%v\n%s\n%s", toml, still, first, later)
		}
	}
}

func TestQuitWithoutAsking(t *testing.T) {
	m, cmd := typeKeys(t, withConfig(mouseModel(120, 30, 1), ""), "q")
	if !m.quitOpen || cmd != nil {
		t.Fatal("q asks by default")
	}
	m, cmd = typeKeys(t, withConfig(mouseModel(120, 30, 1), "[ui]\nconfirm_quit = false\n"), "q")
	if m.quitOpen || cmd == nil {
		t.Error("q should quit at once")
	}
}

func TestSeekStep(t *testing.T) {
	for toml, want := range map[string]time.Duration{
		"": 5 * time.Second, "[playback]\nseek_seconds = 15\n": 15 * time.Second,
		"[playback]\nseek_seconds = 0\n": 5 * time.Second, "[playback]\nseek_seconds = -3\n": 5 * time.Second,
	} {
		m := withConfig(mouseModel(120, 30, 1), toml)
		m.eng, m.focus = &engine.Engine{}, focusPlayer
		m.st.Pos, m.st.Dur = time.Minute, 3*time.Minute
		right, _ := typeKeys(t, m, "right")
		left, _ := typeKeys(t, m, "left")
		if right.seekPos != time.Minute+want || left.seekPos != time.Minute-want {
			t.Errorf("%q: %v %v", toml, left.seekPos, right.seekPos)
		}
	}
}

func TestGenresCanBeGivenPresets(t *testing.T) {
	m := withConfig(mouseModel(120, 30, 1), `[equalizer.genres]
"Anime" = "pop"
"Hip-Hop/Rap" = "Flat"
"R&B/Soul" = "Jazz"
"Film Score" = "Classical"
"Rock" = "Loud"
`)
	for genre, preset := range map[string]string{
		"Anime": "Pop", "Hip-Hop/Rap": "Flat", "R&B/Soul": "Jazz", "Film Score": "Classical",
		"Rock": "Rock", "Jazz": "Jazz", "Polka": "Flat",
	} {
		if got := m.genreGains([]string{genre, "Music"}); got != gainsOf(t, preset) {
			t.Errorf("%s: not %s", genre, preset)
		}
	}
	m.eqAuto, m.st.Now = true, engine.Track{ID: "1"}
	if got, _ := m.takeGenre(genreMsg{id: "1", genres: []string{"Anime"}}); got.eqGains != gainsOf(t, "Pop") {
		t.Error("Auto did not use the config")
	}
}

func TestSettingMistakesAreReported(t *testing.T) {
	got := configMistakes(strings.NewReader(`[ui]
start_tab = "home"
scroll_titles = "often"
confirm_quit = 2
[playback]
seek_seconds = 0
[equalizer.genres]
"Rock" = "Loud"
"Anime" = "Flat"
`))
	var lines []int
	for _, m := range got {
		lines = append(lines, m.line)
	}
	if len(got) != 5 || lines[0] != 2 || lines[4] != 8 {
		t.Errorf("%+v", got)
	}
}

func TestTheHelpFollowsTheSettings(t *testing.T) {
	help := func(toml string) string {
		return ansi.Strip(withConfig(mouseModel(120, 40, 1), toml).helpView())
	}
	if got := help(""); !strings.Contains(got, "seek −5 s / +5 s") || !strings.Contains(got, "quit (asks first)") {
		t.Errorf("defaults:\n%s", got)
	}
	got := help("[playback]\nseek_seconds = 15\n[ui]\nconfirm_quit = false\n")
	if !strings.Contains(got, "seek −15 s / +15 s") || strings.Contains(got, "asks first") {
		t.Errorf("changed:\n%s", got)
	}
}
