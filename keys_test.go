package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func boundModel(t *testing.T, toml string) model {
	t.Helper()
	m, _ := panelModel(t, 200, 40, "queue")
	m.cfg = parseConfig(strings.NewReader("[ui.layout]\ncolumns=[\"queue\"]\n" + toml))
	m = m.applySettings()
	m.st.Queue = append(m.st.Queue, engine.Track{ID: "6", Title: "Third"})
	m.st.QueuePos = 0
	return m
}

func TestKeysFromTheConfig(t *testing.T) {
	m := boundModel(t, "[keys]\ntab_switch = \"w\"\nshuffle = [\"z\", \"ж\"]\ndown = \"n\"\nnext = \"j\"\n")
	if m = hit(t, m, "g"); m.lib.open {
		t.Error("the old key still works")
	}
	if m = hit(t, m, "w"); !m.lib.open {
		t.Fatal("the new key does not")
	}
	m = hit(t, m, "w")
	for _, k := range []string{"z", "ж"} {
		was := m.st.Shuffle
		if m = hit(t, m, k); m.st.Shuffle == was {
			t.Errorf("%s does not shuffle", k)
		}
	}
	// swapped keys, and the arrow that always works
	if m = hit(t, m, "n"); m.selIdx != 1 {
		t.Errorf("n moves down: %d", m.selIdx)
	}
	if m = hit(t, m, "down"); m.selIdx != 2 {
		t.Errorf("arrow: %d", m.selIdx)
	}
	m.helpOpen = true
	help := ansi.Strip(m.View())
	for _, want := range []string{`w +player / library`, `j p +next / back`, `z +shuffle`} {
		if !regexp.MustCompile(want).MatchString(help) {
			t.Errorf("help lacks %s:\n%s", want, help)
		}
	}
	m.helpOpen = false
	m.palette = &palette{query: "shuffle"}
	if got := ansi.Strip(m.paletteBox()); !strings.Contains(got, " z ") {
		t.Errorf("%s", got)
	}
	was := m.st.Shuffle
	next, _ := m.runPalette(0)
	if m = next.(model); m.st.Shuffle == was || m.keys == nil {
		t.Error("the palette does not run a rebound action")
	}
}

func TestKeysDoNotReachTyping(t *testing.T) {
	m := boundModel(t, "[keys]\nsong_menu = \"e\"\nsearch = \";\"\n")
	m = hit(t, m, ";")
	if !m.searchOpen {
		t.Fatal("no search")
	}
	m = typeText(t, m, "e;lm")
	if m.sQuery != "e;lm" || m.menu != nil {
		t.Errorf("%q", m.sQuery)
	}
}

func TestHintsShowTheKeys(t *testing.T) {
	m := boundModel(t, "[keys]\nsong_menu = \"e\"\nsearch = []\nplay_pause = \"w\"\n")
	got := m.keys.hint(transportHints(focusQueue))
	if got != "↑↓ select · ↵ play · e menu · w pause · ? keys " {
		t.Errorf("%q", got)
	}
	if got := m.keys.hint(libraryHints); !strings.Contains(got, "g player") || !strings.Contains(got, "e menu") {
		t.Errorf("%q", got)
	}
}

func TestMistakesInKeysAreSaidAndFallBack(t *testing.T) {
	toml := "[keys]\nfly = \"z\"\nnext = \"esc\"\nprevious = \"s\"\nrepeat = \"hyper+x\"\nmute = \"b\"\n"
	got := configMistakes(strings.NewReader(toml))
	var lines []int
	for _, c := range got {
		lines = append(lines, c.line)
	}
	if len(got) != 4 || lines[0] != 2 || lines[1] != 3 || lines[2] != 4 || lines[3] != 5 {
		t.Fatalf("%+v", got)
	}
	km := newKeymap(parseConfig(strings.NewReader(toml)))
	for action, want := range map[string]string{"next": "n", "previous": "p", "shuffle": "s", "repeat": "r", "mute": "b"} {
		if got := km.of(action); len(got) != 1 || got[0] != want {
			t.Errorf("%s = %v", action, got)
		}
	}
}

func TestTheWrittenDefaultsAreTheDefaults(t *testing.T) {
	b, err := os.ReadFile("docs/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "# [keys]\n")
	if !ok {
		t.Fatal("no [keys]")
	}
	var lines []string
	for _, l := range strings.Split(section, "\n") {
		if !strings.HasPrefix(l, "# ") {
			break
		}
		lines = append(lines, strings.TrimPrefix(l, "# "))
	}
	toml := "[keys]\n" + strings.Join(lines, "\n")
	if got := configMistakes(strings.NewReader(toml)); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	cfg := parseConfig(strings.NewReader(toml))
	if len(cfg) != len(keyActions) {
		t.Errorf("%d written, %d actions", len(cfg), len(keyActions))
	}
	km := newKeymap(cfg)
	for _, a := range keyActions {
		if got := km.of(a.name); !slices.Equal(got, a.defaults()) {
			t.Errorf("%s = %v, want %q", a.name, got, a.defaults())
		}
	}
}
