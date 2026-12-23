package main

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestEachKindOfMistakeIsReported(t *testing.T) {
	for line, want := range map[string]string{
		"[theme]\nname = \"drakula\"":            "unknown theme, using apple",
		"[playback]\nautoplay = ture":            "not true or false, using false",
		"[visualizer]\npeak = false":             "unknown setting in [visualizer], ignored",
		"[visualiser]\npeaks = false":            "unknown setting in [visualiser], ignored",
		"# no section\npeaks = false":            "unknown setting, ignored",
		"[theme]\naccent = \"red\"  # a comment": "not a #RRGGBB color, using the theme's",
	} {
		got := configMistakes(strings.NewReader(line))
		if len(got) != 1 || got[0].problem != want || got[0].line != 2 {
			t.Errorf("%q: %+v", line, got)
		}
	}
}

func TestMistakesKeepTheirLineAndOrder(t *testing.T) {
	got := configMistakes(strings.NewReader("\n[theme]\n  name = \"x\"   # mine\n\n[browser]\nheadless = no way\n"))
	if len(got) != 2 || got[0].line != 3 || got[0].text != `name = "x"` || got[1].line != 6 {
		t.Fatalf("%+v", got)
	}
}

func TestACorrectConfigIsNotReported(t *testing.T) {
	example, err := os.ReadFile("docs/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	// as written, and with every setting it mentions switched on
	for _, src := range []string{string(example), strings.ReplaceAll(string(example), "\n# ", "\n")} {
		for _, m := range configMistakes(strings.NewReader(src)) {
			if !strings.Contains(strings.SplitN(m.text, "=", 2)[0], "# ") && !strings.Contains(strings.TrimSpace(strings.SplitN(m.text, "=", 2)[0]), " ") {
				t.Errorf("%+v", m)
			}
		}
	}
}

func TestABadColorIsNotUsed(t *testing.T) {
	got := themeFromConfig(map[string]string{"theme.accent": "red"})
	if got.accent != themes[0].accent {
		t.Errorf("accent = %v", got.accent)
	}
}

func dialogModel(n int) model {
	m := model{w: 100, h: 30, phase: phaseReady}
	for i := range n {
		m.mistakes = append(m.mistakes, configMistake{line: i + 1, text: "peak = true", problem: "unknown setting, ignored"})
	}
	return m
}

func TestTheDialogShowsTheMistakes(t *testing.T) {
	m := dialogModel(2)
	got := ansi.Strip(m.View())
	for _, want := range []string{"Config error", "config.toml", "line 1", "line 2", "peak = true", "unknown setting, ignored", "OK"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestTheDialogFitsTheScreen(t *testing.T) {
	m := dialogModel(20)
	m.w, m.h = 70, 22
	d := ansi.Strip(m.configDialog())
	if n := strings.Count(d, "\n") + 1; n > m.h {
		t.Errorf("%d rows", n)
	}
	if !strings.Contains(d, "more") {
		t.Errorf("the rest is not counted:\n%s", d)
	}
}

func TestTheDialogClosesWithEnterEscOrOK(t *testing.T) {
	for _, key := range []tea.KeyType{tea.KeyEnter, tea.KeyEsc} {
		next, _ := dialogModel(1).Update(tea.KeyMsg{Type: key})
		if len(next.(model).mistakes) != 0 {
			t.Errorf("%v did not close it", key)
		}
	}
	m := dialogModel(1)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if got := next.(model); len(got.mistakes) != 1 || got.quitOpen || cmd != nil {
		t.Error("another key got through")
	}
	x, y := -1, -1
	for row, line := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i := strings.Index(line, " OK "); i >= 0 {
			x, y = ansi.StringWidth(line[:i])+1, row
		}
	}
	next, _ = m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if len(next.(model).mistakes) != 0 {
		t.Errorf("clicking OK at %d,%d did not close it", x, y)
	}
}

func TestARetiredSettingIsNotAMistake(t *testing.T) {
	if got := configMistakes(strings.NewReader("[artwork]\nmin_lyrics_width = 30")); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}
