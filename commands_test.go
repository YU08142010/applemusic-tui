package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func matches(m model, q string) []string {
	m.palette = &palette{query: q}
	var out []string
	for _, a := range m.paletteMatches() {
		out = append(out, a.name)
	}
	return out
}

func runTyped(t *testing.T, m model, q string) model {
	t.Helper()
	m.eng = &engine.Engine{}
	m.palette = &palette{query: q}
	next, _ := m.runPalette(0)
	return next.(model)
}

func TestCommandsWithValues(t *testing.T) {
	m := everything(t)
	if got := runTyped(t, m, "volume 40"); got.st.Volume != 40 {
		t.Errorf("volume %d", got.st.Volume)
	}
	for q, want := range map[string]time.Duration{
		"seek 1:30": 90 * time.Second, "seek 2m": 2 * time.Minute, "seek 45": 45 * time.Second, "seek 1m5s": 65 * time.Second,
	} {
		if got := runTyped(t, m, q); got.st.Pos != want {
			t.Errorf("%q: %v", q, got.st.Pos)
		}
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return now }
	defer func() { timeNow = time.Now }()
	for q, want := range map[string]time.Duration{
		"sleep 20": 20 * time.Minute, "sleep 90s": 90 * time.Second, "sleep 1h": time.Hour, "SLEEP 1h30m": 90 * time.Minute,
		"sleep 20 min": 20 * time.Minute,
	} {
		if got := runTyped(t, m, q); got.sleepAt.Sub(now) != want {
			t.Errorf("%q: %v", q, got.sleepAt.Sub(now))
		}
	}
	for _, q := range []string{"volume 200", "volume 4x", "seek 9:99", "seek 1:00:00", "sleep 0", "sleep 5d", "sleep 99999999999999999999"} {
		got := runTyped(t, m, q)
		if got.st.Volume != m.st.Volume || got.st.Pos != m.st.Pos || !got.sleepAt.IsZero() {
			t.Errorf("%q did something", q)
		}
		if names := matches(m, q); len(names) != 1 || !strings.Contains(got.note, "takes") {
			t.Errorf("%q: %v %q", q, names, got.note)
		}
	}
	if names := matches(m, "volume up"); names[0] != "Volume up" {
		t.Errorf("%v", names)
	}
}

func TestTyposAndShortForms(t *testing.T) {
	m := everything(t)
	for q, want := range map[string]string{"shfl": "Shuffle", "shuflfe": "Shuffle", "equalzer": "Equalizer", "nxt": "Next song"} {
		if got := matches(m, q); len(got) == 0 || got[0] != want {
			t.Errorf("%q: %v", q, got)
		}
	}
	// what is spelt right is never outranked
	if got := matches(m, "mute"); got[0] != "Mute / unmute" {
		t.Errorf("%v", got)
	}
	if got := matches(m, "qqqq"); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestStateStandsBesideTheKey(t *testing.T) {
	m := everything(t)
	m.st.Shuffle, m.st.Volume = true, 35
	m.palette = &palette{query: "shuffle"}
	if got := ansi.Strip(m.paletteBox()); !strings.Contains(got, "on  s") {
		t.Errorf("%s", got)
	}
	m.palette.query = "volume up"
	if got := ansi.Strip(m.paletteBox()); !strings.Contains(got, "35%") {
		t.Errorf("%s", got)
	}
}

func TestWhatFitsTheMomentComesFirst(t *testing.T) {
	m := everything(t)
	m.selIdx = 2 // a song that is not playing
	if got := matches(m, ""); !strings.HasPrefix(got[0], "Selected: ") {
		t.Errorf("%v", got[:3])
	}
	m.selIdx = m.st.QueuePos
	if got := matches(m, ""); got[0] != "Play / pause" {
		t.Errorf("%v", got[:3])
	}
	m.st.Now.Kind = videoKind
	if got := matches(m, ""); got[0] != "Video size" {
		t.Errorf("%v", got[:3])
	}
}

func aliasModel(t *testing.T, toml string) model {
	m := everything(t)
	m.cfg = parseConfig(strings.NewReader("[ui.layout]\ncolumns=[\"queue\"]\n" + toml))
	return m.applySettings()
}

func TestAliases(t *testing.T) {
	m := aliasModel(t, "[commands]\nтихо = \"volume 10\"\n\"good night\" = [\"тихо\", \"sleep 1h\", \"shuffle\"]\nwipe = \"Clear queue\"\nboth = [\"wipe\", \"volume 90\"]\n")
	got := runTyped(t, m, "тихо")
	if got.st.Volume != 10 {
		t.Errorf("volume %d", got.st.Volume)
	}
	got = runTyped(t, m, "good night")
	if got.st.Volume != 10 || got.sleepAt.IsZero() || got.st.Shuffle == m.st.Shuffle {
		t.Errorf("%d %v %v", got.st.Volume, got.sleepAt, got.st.Shuffle)
	}
	// a destructive one asks, and nothing runs past the question
	got = runTyped(t, m, "both")
	if got.confirm == nil || got.st.Volume == 90 || len(got.st.Queue) == 0 {
		t.Errorf("confirm %v", got.confirm)
	}
}

func TestAliasMistakes(t *testing.T) {
	toml := "[commands]\na = \"b\"\nb = \"a\"\nc = \"fly\"\nd = \"volume 500\"\ne = \"theme: nord\"\nf = [\"next\", \"Play / pause\", \"e\"]\n"
	got := configMistakes(strings.NewReader(toml))
	var lines []int
	for _, c := range got {
		lines = append(lines, c.line)
	}
	if !slices.Equal(lines, []int{2, 3, 4, 5}) {
		t.Fatalf("%+v", got)
	}
	m := aliasModel(t, toml)
	names := matches(m, "")
	for name, want := range map[string]bool{"a": false, "c": false, "d": false, "e": true, "f": true} {
		if slices.Contains(names, name) != want {
			t.Errorf("%s offered: %v", name, !want)
		}
	}
}

func TestEveryEntryCanBeNamedByAnAlias(t *testing.T) {
	for _, m := range []model{everything(t), inLibrary(t)} {
		for _, a := range m.paletteActions() {
			if !knownCommand(m.cfg, a.name) {
				t.Errorf("an alias cannot name %q", a.name)
			}
		}
	}
}

func TestWrittenAliasExamplesAreRight(t *testing.T) {
	b, err := os.ReadFile("docs/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "# [commands]\n")
	if !ok {
		t.Fatal("no [commands]")
	}
	toml := "[commands]\n"
	for _, l := range strings.Split(section, "\n") {
		if !strings.HasPrefix(l, "# ") {
			break
		}
		toml += strings.TrimPrefix(l, "# ") + "\n"
	}
	if got := configMistakes(strings.NewReader(toml)); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func layoutsModel(t *testing.T) model {
	m := layoutModel(t, twoLayouts)
	if m.layoutName() != "standard" {
		t.Fatal(m.layoutName())
	}
	return m
}

func savedLayout() string {
	b, _ := os.ReadFile(layoutFile())
	return strings.TrimSpace(string(b))
}

func TestLayoutsAreChosenFromAList(t *testing.T) {
	m := hit(t, layoutsModel(t), "L")
	if m.layoutPick == nil || m.layoutName() != "standard" || !strings.Contains(ansi.Strip(m.View()), "LAYOUTS") {
		t.Fatal("no list")
	}
	// previewed behind the box, saved only when taken
	if m = hit(t, m, "down"); m.layoutName() != "work" || savedLayout() != "" {
		t.Fatalf("%s %q", m.layoutName(), savedLayout())
	}
	if back := hit(t, m, "esc"); back.layoutName() != "standard" || back.layoutPick != nil || savedLayout() != "" {
		t.Fatalf("esc: %s", back.layoutName())
	}
	if m = hit(t, m, "enter"); m.layoutName() != "work" || m.layoutPick != nil || savedLayout() != "work" {
		t.Fatalf("enter: %s %q", m.layoutName(), savedLayout())
	}
	m = hit(t, m, "L")
	for _, want := range []string{"big", "standard", "work"} {
		if m = hit(t, m, "L"); m.layoutName() != want {
			t.Fatalf("L: %s, want %s", m.layoutName(), want)
		}
	}
	if m = hit(t, m, "3"); m.layoutName() != "big" || m.layoutPick != nil || savedLayout() != "big" {
		t.Fatalf("3: %s", m.layoutName())
	}
}

func TestLayoutsByPointer(t *testing.T) {
	m := hit(t, layoutsModel(t), "L")
	wheel, _ := m.updateMouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m = wheel.(model); m.layoutName() != "work" || savedLayout() != "" {
		t.Fatal(m.layoutName())
	}
	x, y := find(t, m, "3 big")
	next, _ := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m = next.(model); m.layoutName() != "big" || savedLayout() != "big" {
		t.Fatal(m.layoutName())
	}
	m = hit(t, m, "L")
	m = hit(t, m, "down")
	next, _ = m.updateMouse(tea.MouseMsg{X: 0, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model); got.layoutPick != nil || savedLayout() != "big" || got.layoutName() != "big" {
		t.Fatal("a click outside keeps nothing new")
	}
}
