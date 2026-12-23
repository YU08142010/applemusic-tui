package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func startedWith(t *testing.T, config, remembered string) int {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AMTUI_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "vizmode"), []byte(remembered+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return startVizMode(parseConfig(strings.NewReader(config)))
}

func TestVisualizerStyleSetsWhatEachStartShows(t *testing.T) {
	for name, want := range map[string]int{"bars": vizBars, "torus": vizTorus, "Sphere": vizSphere} {
		if got := startedWith(t, "[ui.layout]\nvisualizer_style = \""+name+"\"\n", "torus"); got != want {
			t.Errorf("%s: started with %s", name, vizModeName(got))
		}
	}
}

func TestWithoutAVisualizerStyleTheRememberedOneStands(t *testing.T) {
	for _, config := range []string{"", "[ui.layout]\nvisualizer_style = \"cube\"\n"} {
		if got := startedWith(t, config, "sphere"); got != vizSphere {
			t.Errorf("%q: started with %s", config, vizModeName(got))
		}
	}
}

func TestVisualizerStyleAloneIsNoLayout(t *testing.T) {
	config := "[ui]\nshow_lyrics = false\n[ui.layout]\nvisualizer_style = \"torus\"\n"
	if got := configMistakes(strings.NewReader(config)); len(got) != 0 {
		t.Errorf("reported %v", got)
	}
	m := model{cfg: parseConfig(strings.NewReader(config))}.applyUI()
	t.Cleanup(func() { model{}.applySettings() })
	if m.tile != nil || !m.noLyrics {
		t.Errorf("tile = %v, noLyrics = %v: the standard layout's settings should stand", m.tile, m.noLyrics)
	}
}

func TestVisualizerStyleGoesWithALayout(t *testing.T) {
	config := "[ui.layout]\ncolumns = [[\"visualizer\"], [\"queue\"]]\nvisualizer_style = \"sphere\"\n"
	if got := configMistakes(strings.NewReader(config)); len(got) != 0 {
		t.Errorf("reported %v", got)
	}
}

func TestUnknownVisualizerStyleIsReported(t *testing.T) {
	got := configMistakes(strings.NewReader("[ui.layout]\nvisualizer_style = \"cube\"\n"))
	if len(got) != 1 || !strings.Contains(got[0].problem, "torus") {
		t.Errorf("reported %v", got)
	}
}
