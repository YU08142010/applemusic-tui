package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/YU08142010/applemusic-tui/engine"
)

func preset(t *testing.T, name string) [10]int {
	t.Helper()
	for _, p := range eqPresets {
		if p.name == name {
			return p.gains
		}
	}
	t.Fatalf("no preset %q", name)
	return [10]int{}
}

func TestEQPresetNameMatchesExactlyOrCustom(t *testing.T) {
	if got := eqPresetName([10]int{}); got != "Flat" {
		t.Fatalf("flat gains named %q, want Flat", got)
	}
	seen := map[[10]int]string{}
	for _, p := range eqPresets {
		if other := seen[p.gains]; other != "" {
			t.Errorf("%s and %s are the same", p.name, other)
		}
		seen[p.gains] = p.name
	}
	for _, name := range []string{"Acoustic", "Bass Reducer", "Classical", "Electronic", "Hip-Hop", "Jazz", "Pop"} {
		if got := eqPresetName(preset(t, name)); got != name {
			t.Errorf("%s named %q", name, got)
		}
	}
	custom := preset(t, "Bass Boost")
	custom[9]++ // one band off from a known preset
	if got := eqPresetName(custom); got != "Custom" {
		t.Fatalf("tweaked preset named %q, want Custom", got)
	}
}

func TestClampEQGainStaysInRange(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 0}, {12, 12}, {13, 12}, {-12, -12}, {-13, -12}, {1000, 12}, {-1000, -12},
	}
	for _, c := range cases {
		if got := clampEQGain(c.in); got != c.want {
			t.Errorf("clampEQGain(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestEQFileRoundTrips(t *testing.T) {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	if got := loadEQ(); got != (eqSaved{}) {
		t.Fatalf("fresh config dir gave %v, want flat", got)
	}
	want := eqSaved{gains: [10]int{6, 5, 4}, custom: [10]int{0, 0, 0, 0, 0, 0, 0, 0, 0, -3}, off: true}
	saveEQ(want)
	if got := loadEQ(); got != want {
		t.Fatalf("saved %v, loaded %v", want, got)
	}
}

// Files written before there was a custom slot hold the gains alone.
func TestEQFileFromBeforeKeepsAHandMadeMixAsCustom(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AMTUI_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "eq"), []byte("1 2 3 0 0 0 0 0 0 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := [10]int{1, 2, 3}
	if got := loadEQ(); got.gains != want || got.custom != want || got.off {
		t.Fatalf("loaded %v", got)
	}
}

func eqModel(t *testing.T) model {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	m := mouseModel(160, 48, 5)
	m.eng = &engine.Engine{}
	m, _ = typeKeys(t, m, "Q")
	return m
}

func pick(t *testing.T, m model, name string) (model, tea.Cmd) {
	t.Helper()
	m, _ = typeKeys(t, m, "P")
	if m.eqPick == nil {
		t.Fatal("P did not open the list")
	}
	for range len(m.eqChoices()) {
		m, _ = typeKeys(t, m, "up")
	}
	for i := 0; m.eqChoices()[i].name != name; i++ {
		m, _ = typeKeys(t, m, "down")
	}
	return typeKeys(t, m, "enter")
}

func TestPOpensAListAndCustomIsKept(t *testing.T) {
	m := eqModel(t)
	m, _ = typeKeys(t, m, "up", "up") // a mix of one's own
	mine := m.eqGains
	m, cmd := pick(t, m, "Rock")
	if cmd == nil || m.eqPick != nil || m.eqGains != preset(t, "Rock") {
		t.Fatalf("cmd=%v gains=%v", cmd != nil, m.eqGains)
	}
	if m, _ = pick(t, m, "Custom"); m.eqGains != mine {
		t.Fatalf("custom came back as %v, want %v", m.eqGains, mine)
	}
	if got := loadEQ(); got.custom != mine {
		t.Errorf("saved custom %v", got.custom)
	}
	before := m.eqGains
	m, _ = typeKeys(t, m, "P", "down")
	if m, cmd = typeKeys(t, m, "esc"); m.eqPick != nil || cmd != nil || m.eqGains != before || !m.eqOpen {
		t.Error("esc should close the list and change nothing")
	}
	m, _ = typeKeys(t, m, "P")
	view := ansi.Strip(m.View())
	for _, p := range eqPresets {
		if !strings.Contains(view, p.name) {
			t.Errorf("%s is not listed", p.name)
		}
	}
}

func TestBSwitchesTheEqualizerOffAndOn(t *testing.T) {
	m := eqModel(t)
	m, _ = pick(t, m, "Rock")
	m, cmd := typeKeys(t, m, "b")
	if cmd == nil || !m.eqOff || m.eqApplied() != [10]int{} || m.eqGains != preset(t, "Rock") {
		t.Fatalf("off=%v applied=%v gains=%v", m.eqOff, m.eqApplied(), m.eqGains)
	}
	if !strings.Contains(m.View(), "OFF") || !loadEQ().off {
		t.Error("off is not shown or not saved")
	}
	m, _ = typeKeys(t, m, "b")
	if m.eqOff || m.eqApplied() != preset(t, "Rock") {
		t.Error("did not come back on")
	}
	m, _ = typeKeys(t, m, "b", "up")
	if m.eqOff {
		t.Error("changing a band should switch it on")
	}
}

func TestEQClicksChooseABandAndItsGain(t *testing.T) {
	m := eqModel(t)
	frame := strings.Split(ansi.Strip(m.View()), "\n")
	row := slices.IndexFunc(frame, func(l string) bool { return strings.Contains(l, "16k") })
	column := len([]rune(frame[row][:strings.Index(frame[row], "16k")]))
	left, boxTop := dialogOrigin(m.w, m.h, m.eqBox())
	if column <= left {
		t.Fatalf("16k at column %d, the box starts at %d", column, left)
	}
	top := click(m, column, boxTop+2)
	if top.eqSel != 9 || top.eqGains[9] != 12 {
		t.Fatalf("top of 16k: band %d gain %d", top.eqSel, top.eqGains[9])
	}
	if label := click(m, column, row); label.eqSel != 9 || label.eqGains[9] != 0 {
		t.Errorf("label: band %d gain %d", label.eqSel, label.eqGains[9])
	}
	next, _ := m.updateMouse(tea.MouseMsg{X: column, Y: row, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if got := next.(model); got.eqGains[9] != -1 {
		t.Errorf("wheel: %d", got.eqGains[9])
	}
	if got := frame[row+1]; !strings.Contains(got, " 0 ") {
		t.Errorf("no gains under the labels: %q", got)
	}
}

func TestEQPanelFillsExactlyTheGivenBox(t *testing.T) {
	for _, size := range [][2]int{{52, 12}, {30, 8}, {90, 20}} {
		w, h := size[0], size[1]
		lines := strings.Split(eqPanel(w, h, preset(t, "Bass Boost"), 1), "\n")
		if len(lines) != h-1 {
			t.Fatalf("eqPanel(%d,%d) drew %d rows, want %d", w, h, len(lines), h-1)
		}
		for i, line := range lines {
			if got := lipgloss.Width(line); got != w {
				t.Errorf("eqPanel(%d,%d) row %d is %d wide, want %d", w, h, i, got, w)
			}
		}
	}
}

func TestEQPanelLabelRowBracketsTheSelectedBand(t *testing.T) {
	lastRow := func(w, sel int) string {
		lines := strings.Split(eqPanel(w, 12, eqPresets[0].gains, sel), "\n")
		for _, l := range lines {
			if strings.Contains(l, "1k") || strings.Contains(l, "▲") {
				return l
			}
		}
		return ""
	}
	if last := lastRow(52, 1); !strings.Contains(last, "[64]") {
		t.Fatalf("label row %q does not bracket the selected band", last)
	}
	// "[250]" would overflow a 4-wide column and shift every label after it.
	if last := lastRow(52, 3); strings.Contains(last, "[") || !strings.Contains(last, " 250 ") {
		t.Fatalf("label row %q brackets a label wider than its column", last)
	}
	if last := lastRow(30, 1); !strings.Contains(last, "▲") || strings.ContainsAny(last, "0123456789") {
		t.Fatalf("narrow label row %q should only point at the selected band", last)
	}
}

// Flat gains put every band at the same height, so every column's cell (plus
// its trailing gap) must render byte-identical on every bar row.
func TestEQBarRowFlatGainsGiveEveryColumnTheSameCell(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.Ascii)

	const colW, barRows = 4, 6
	z := barRows / 2
	var heights [10]float64
	for i := range heights {
		heights[i] = eqBarHeight(0, z, barRows) // Flat: every gain 0
	}
	for r := 0; r < barRows; r++ {
		level := float64(barRows - r)
		row := eqBarRow(100, colW, heights, level, barRows, r == barRows-z-1)
		body := []rune(strings.TrimPrefix(row, " "))
		cell := func(i int) string { return string(body[i*(colW+1) : (i+1)*(colW+1)]) }
		want := cell(0)
		for i := 1; i < 10; i++ {
			if got := cell(i); got != want {
				t.Fatalf("row %d: column %d = %q, column 0 = %q, want identical under flat gains",
					r, i, got, want)
			}
		}
	}
}
