package main

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

var allVizNames = []string{"bars", "torus", "sphere", "mirror", "wave", "wave_filled",
	"spectrogram", "radial", "ellipse", "lorenz", "particles", "starfield", "waterfall",
	"fire", "pulse", "vu"}

// vizAfter is the model after some ticks of the simulated animation.
func vizAfter(mode, ticks int, playing bool) model {
	m := model{vizMode: mode, viz: &vizState{}}
	m.st.Playing = playing
	for i := range ticks {
		m.t = float64(i) / 30
		m.vizBands = simulatedBands(m.t, playing)
		m.orbKickBase, m.orbKick = bassKick(m.orbKickBase, m.orbKick, bassLevel(m.vizBands))
		m.stepViz()
	}
	return m
}

func TestEveryVisualizerIsThere(t *testing.T) {
	if got := strings.Join(vizNames(), " "); got != strings.Join(allVizNames, " ") {
		t.Fatalf("kinds = %s", got)
	}
}

func TestEveryVisualizerFitsItsPanel(t *testing.T) {
	for mode, name := range vizNames() {
		m := vizAfter(mode, 90, true)
		for _, w := range []int{1, 3, 4, 7, 22, 45, 120, 206} {
			for _, h := range []int{1, 2, 3, 5, 12, 40} {
				out := m.vizPanel(w, h)
				lines := strings.Split(out, "\n")
				for _, l := range lines {
					if got := width(l); got > w {
						t.Fatalf("%s at %dx%d: a line is %d wide", name, w, h, got)
					}
				}
				if len(lines) > max(1, h-1) {
					t.Fatalf("%s at %dx%d: %d rows", name, w, h, len(lines))
				}
			}
		}
	}
}

// The simulated animation, for when nothing is captured, drives every kind.
func TestEveryVisualizerShowsTheSimulation(t *testing.T) {
	seen := map[string]string{}
	for mode, name := range vizNames() {
		out := ansi.Strip(vizAfter(mode, 90, true).vizPanel(80, 21))
		if strings.TrimSpace(out) == "" {
			t.Errorf("%s draws nothing", name)
		}
		if other, ok := seen[out]; ok {
			t.Errorf("%s looks like %s", name, other)
		}
		seen[out] = name
	}
}

func TestEveryVisualizerMovesWithTheMusic(t *testing.T) {
	for mode, name := range vizNames() {
		m := vizAfter(mode, 90, true)
		before := m.vizPanel(80, 21)
		for i := range 45 {
			m.t = 3 + float64(i)/30
			m.vizBands = simulatedBands(m.t, true)
			m.orbSpin, m.orbWobble = orbAdvance(m.orbSpin, m.orbWobble, m.orbKick)
			m.stepViz()
		}
		if m.vizPanel(80, 21) == before {
			t.Errorf("%s stands still while playing", name)
		}
	}
}

// Silence while paused leaves the picture still. The torus and sphere keep the
// slow turn they always had.
func TestPausedVisualizersAreStill(t *testing.T) {
	for mode, name := range vizNames() {
		if mode == vizTorus || mode == vizSphere {
			continue
		}
		m := vizAfter(mode, 90, true)
		m.st.Playing, m.vizLive = false, true
		m.vizBands, m.vizPeaks, m.orbKick = [32]float64{}, [32]float64{}, 0
		m.viz.wave, m.viz.levels = [vizWaveLen]float32{}, [2]float64{}
		for range 120 {
			m.stepViz()
		}
		before := m.vizPanel(80, 21)
		for range 30 {
			m.t += 1.0 / 30
			m.stepViz()
		}
		if m.vizPanel(80, 21) != before {
			t.Errorf("%s moves in silence while paused", name)
		}
	}
}

func TestSimulatedWaveAndLevelsFollowTheBands(t *testing.T) {
	m := vizAfter(vizWave, 30, true)
	peak := 0.0
	for _, v := range m.viz.wave {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if peak == 0 || m.viz.levels[0] == 0 || m.viz.levels[1] == 0 || m.viz.levels[0] == m.viz.levels[1] {
		t.Errorf("peak %v, levels %v", peak, m.viz.levels)
	}
}

func styled(config string) []string {
	var names []string
	for _, mode := range vizRotation(parseConfig(strings.NewReader(config))) {
		names = append(names, vizModeName(mode))
	}
	return names
}

func TestStylesChooseWhatVGoesThrough(t *testing.T) {
	got := styled("[visualizer]\nstyles = [\"fire\", \"Bars\", \"nothing\", \"fire\"]\n")
	if strings.Join(got, " ") != "fire bars" {
		t.Errorf("rotation = %v", got)
	}
	for _, config := range []string{"", "[visualizer]\nstyles = []\n", "[visualizer]\nstyles = [\"cube\"]\n"} {
		if got := styled(config); len(got) != len(allVizNames) {
			t.Errorf("%q: rotation = %v", config, got)
		}
	}
}

func TestVCyclesTheChosenStyles(t *testing.T) {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	m := model{cfg: parseConfig(strings.NewReader("[visualizer]\nstyles = [\"vu\", \"wave\"]\n"))}
	m.vizMode = startVizMode(m.cfg)
	var seen []string
	for range 3 {
		seen = append(seen, vizModeName(m.vizMode))
		m.vizMode = m.nextVizMode()
	}
	if strings.Join(seen, " ") != "vu wave vu" {
		t.Errorf("v went through %v", seen)
	}
}

func TestAStyleOutsideTheListStartsWithTheFirst(t *testing.T) {
	list := "[visualizer]\nstyles = [\"wave\", \"fire\"]\n"
	if got := startedWith(t, list, "torus"); vizModeName(got) != "wave" {
		t.Errorf("remembered torus: %s", vizModeName(got))
	}
	if got := startedWith(t, list, "fire"); vizModeName(got) != "fire" {
		t.Errorf("remembered fire: %s", vizModeName(got))
	}
	config := list + "[ui.layout]\nvisualizer_style = \"sphere\"\n"
	if got := startedWith(t, config, "fire"); vizModeName(got) != "wave" {
		t.Errorf("configured sphere: %s", vizModeName(got))
	}
	got := configMistakes(strings.NewReader(config))
	if len(got) != 1 || !strings.Contains(got[0].problem, "styles") || !strings.Contains(got[0].text, "sphere") {
		t.Errorf("reported %v", got)
	}
}

func TestStylesMistakesAreReported(t *testing.T) {
	for value, want := range map[string]string{`[]`: "empty", `["bars", "cube"]`: "cube"} {
		got := configMistakes(strings.NewReader("[visualizer]\nstyles = " + value + "\n"))
		if len(got) != 1 || !strings.Contains(got[0].problem, want) {
			t.Errorf("%s: reported %v", value, got)
		}
	}
	if got := configMistakes(strings.NewReader("[visualizer]\nstyles = [\n \"bars\",\n \"vu\",\n]\n")); len(got) != 0 {
		t.Errorf("reported %v", got)
	}
}

func BenchmarkVisualizers(b *testing.B) {
	for mode, name := range vizNames() {
		m := vizAfter(mode, 300, true)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				m.stepViz()
				m.vizPanel(200, 40)
			}
		})
	}
}
