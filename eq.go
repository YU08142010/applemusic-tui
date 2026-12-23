package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// eqFreqs are the 10 band centers (Hz), lowest to highest. Band 0 is a
// low-shelf, band 9 a high-shelf, the rest peaking — see engine.SetEQ.
var eqFreqs = [10]int{32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

type eqPreset struct {
	name  string
	gains [10]int
}

// eqPresets are what P lists, in this order.
var eqPresets = []eqPreset{
	{"Flat", [10]int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	{"Acoustic", [10]int{4, 4, 3, 1, 1, 1, 3, 3, 3, 2}},
	{"Bass Boost", [10]int{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}},
	{"Bass Reducer", [10]int{-6, -5, -4, -2, 0, 0, 0, 0, 0, 0}},
	{"Classical", [10]int{4, 3, 2, 2, -1, -1, 0, 2, 3, 3}},
	{"Electronic", [10]int{4, 4, 1, 0, -2, 2, 1, 1, 4, 5}},
	{"Hip-Hop", [10]int{5, 4, 1, 3, -1, -1, 1, -1, 2, 3}},
	{"Jazz", [10]int{4, 3, 1, 2, -2, -2, 0, 1, 3, 4}},
	{"Loudness", [10]int{5, 4, 2, 0, -1, -1, 0, 2, 4, 5}},
	{"Pop", [10]int{-1, -1, 0, 2, 4, 4, 2, 0, -1, -1}},
	{"Rock", [10]int{4, 3, 2, 0, -1, -1, 1, 3, 4, 4}},
	{"Treble Boost", [10]int{0, 0, 0, 0, 0, 1, 2, 4, 5, 6}},
	{"Vocal", [10]int{-2, -2, -1, 1, 3, 4, 3, 1, 0, -1}},
}

// eqPresetName matches gains against the named presets; anything else is
// "Custom", which also covers every hand-tweaked single band.
func eqPresetName(gains [10]int) string {
	for _, p := range eqPresets {
		if p.gains == gains {
			return p.name
		}
	}
	return "Custom"
}

func eqIsFlat(gains [10]int) bool { return gains == eqPresets[0].gains }

func clampEQGain(v int) int { return min(max(v, -12), 12) }

// The EQ lives in its own small file, same reasoning as the visualizer mode:
// writing it back must never clobber config.toml.
func eqFile() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "eq")
}

// eqSaved is what the file holds: the gains in use, the mix last made by hand,
// and whether the equalizer is switched off.
type eqSaved struct {
	gains, custom [10]int
	off, auto     bool
}

// loadEQ reads the gains, then the custom ones, then "off". A file from before
// there was a custom slot has the gains alone.
func loadEQ() eqSaved {
	var s eqSaved
	p := eqFile()
	if p == "" {
		return s
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	fields := strings.Fields(string(b))
	read := func(into *[10]int) bool {
		if len(fields) < 10 {
			return false
		}
		for i := range into {
			v, err := strconv.Atoi(fields[i])
			if err != nil {
				return false
			}
			into[i] = clampEQGain(v)
		}
		fields = fields[10:]
		return true
	}
	if !read(&s.gains) {
		return eqSaved{} // corrupt/short file: flat is the safe fallback
	}
	if !read(&s.custom) && eqPresetName(s.gains) == "Custom" {
		s.custom = s.gains
	}
	s.off, s.auto = slices.Contains(fields, "off"), slices.Contains(fields, "auto")
	return s
}

// saveEQ is best-effort: a read-only config dir must not break the UI.
func saveEQ(s eqSaved) {
	p := eqFile()
	if p == "" || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	line := func(gains [10]int) string {
		return strings.Trim(fmt.Sprint(gains), "[]") + "\n"
	}
	out := line(s.gains) + line(s.custom)
	if s.off {
		out += "off\n"
	}
	if s.auto {
		out += "auto\n"
	}
	_ = os.WriteFile(p, []byte(out), 0o644)
}

// eqBandLabel is the short per-column label in the EQ panel's body: "32",
// "64", …, "1k", …, "16k".
func eqBandLabel(i int) string {
	f := eqFreqs[i]
	if f >= 1000 {
		return fmt.Sprintf("%dk", f/1000)
	}
	return fmt.Sprintf("%d", f)
}

// eqBandFreqLabel is the long form for the title: "32 HZ", …, "1 KHZ", ….
func eqBandFreqLabel(i int) string {
	f := eqFreqs[i]
	if f >= 1000 {
		return fmt.Sprintf("%d KHZ", f/1000)
	}
	return fmt.Sprintf("%d HZ", f)
}

func eqGainLabel(g int) string {
	switch {
	case g > 0:
		return fmt.Sprintf("+%d DB", g)
	case g < 0:
		return fmt.Sprintf("%d DB", g) // already carries its own minus sign
	default:
		return "0 DB"
	}
}

// eqMode names what sets the gains: a preset, Auto and the preset it chose, or
// the mix made by hand.
func eqMode(gains [10]int, auto bool) string {
	name := eqPresetName(gains)
	if auto {
		name = autoName + " · " + name
	}
	return strings.ToUpper(name)
}

// eqTitle matches the visualizer's "VISUALIZER · LIVE · PIPEWIRE" style.
func eqTitle(gains [10]int, sel int, off, auto bool) string {
	state := "ON"
	if off {
		state = "OFF"
	}
	return fmt.Sprintf("EQUALIZER · %s · %s · %s %s",
		eqMode(gains, auto), state, eqBandFreqLabel(sel), eqGainLabel(gains[sel]))
}

// eqHints replaces the transport bar's hint line while the EQ panel is shown.
const eqHints = "←→ band · ↑↓ gain · P presets · b on/off · 0 flat · esc close "

// eqBarHeight maps a ±12 dB gain onto the same row-height units vizPanel's
// bar logic expects: z is the row the 0 dB line sits on (half the bar area),
// barRows the total bar rows. A cut shrinks toward 0 at -12 dB, a boost grows
// toward barRows at +12 dB.
func eqBarHeight(gain, z, barRows int) float64 {
	if gain <= 0 {
		return float64(z) + float64(gain)/12*float64(z)
	}
	return float64(z) + float64(gain)/12*float64(barRows-z)
}

// centerInWidth pads s to w, centered; s itself is returned unpadded if it
// does not fit — the caller's final pad() to the panel width still clips it.
func centerInWidth(s string, w int) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return s
	}
	left := (w - sw) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-sw-left)
}

func eqLabelRow(w, colW, sel int) string {
	// Columns narrower than "125"/"16k" can't hold frequencies without
	// drifting off their bars; the title names the band, so just point at it.
	narrow := colW < 3
	var row strings.Builder
	for i := 0; i < len(eqFreqs); i++ {
		lbl := eqBandLabel(i)
		st := lipgloss.NewStyle().Foreground(fgDim)
		if i == sel {
			st = lipgloss.NewStyle().Foreground(accentHi).Bold(true)
			if len(lbl)+2 <= colW {
				lbl = "[" + lbl + "]"
			}
		}
		if narrow {
			lbl = ""
			if i == sel {
				lbl = "▲"
			}
		}
		row.WriteString(st.Render(centerInWidth(lbl, colW)))
		row.WriteString(" ")
	}
	return pad(" "+row.String(), w)
}

// eqBarRow draws one row of all 10 bands' bars, colored and partial-topped
// the same way vizPanel does (see barCellAt/barZoneColor). isRefLine draws
// the 0 dB dashed guide across any column that has no bar at this row.
func eqBarRow(w, colW int, heights [10]float64, level float64, barRows int, isRefLine bool) string {
	st := lipgloss.NewStyle().Foreground(barZoneColor(level, barRows))
	dashSt := lipgloss.NewStyle().Foreground(fgDim)
	gap := " "
	if isRefLine {
		gap = dashSt.Render("┄")
	}
	var row strings.Builder
	for i := 0; i < len(heights); i++ {
		switch kind, glyph := barCellAt(heights[i], level, 0, false); kind {
		case barCellFull:
			row.WriteString(st.Render(strings.Repeat("█", colW)))
		case barCellPartial:
			row.WriteString(st.Render(strings.Repeat(string(glyph), colW)))
		default:
			if isRefLine {
				row.WriteString(dashSt.Render(strings.Repeat("┄", colW)))
			} else {
				row.WriteString(strings.Repeat(" ", colW))
			}
		}
		row.WriteString(gap)
	}
	return pad(" "+row.String(), w)
}

// eqShape is how the panel is divided: the width of a column, the rows of bars,
// and whether there is room for the gains under the labels.
func eqShape(w, h int) (colW, barRows int, gains bool) {
	total := max(1, h-1)
	colW = max(2, (w-1)/10-1)
	gains = total >= 4 && colW >= 3
	barRows = total - 1
	if gains {
		barRows--
	}
	return colW, barRows, gains
}

func eqGainRow(w, colW int, gains [10]int, sel int) string {
	var row strings.Builder
	for i, g := range gains {
		s := strconv.Itoa(g)
		if g > 0 {
			s = "+" + s
		}
		ink := fgFaint
		if i == sel {
			ink = accentHi
		}
		row.WriteString(colored(ink, false, centerInWidth(s, colW)) + " ")
	}
	return pad(" "+row.String(), w)
}

// eqPanel fills the same w×(h-1) body the visualizer normally occupies: a
// grid of 10 bars, one per band, growing from a half-height 0 dB line, with the
// labels (selected band bracketed) and gains along the bottom.
func eqPanel(w, h int, gains [10]int, sel int) string {
	colW, barRows, showGains := eqShape(w, h)
	if barRows == 0 {
		return eqLabelRow(w, colW, sel)
	}
	z := barRows / 2
	refLine := barRows - z - 1
	var heights [10]float64
	for i, g := range gains {
		heights[i] = eqBarHeight(g, z, barRows)
	}

	var b strings.Builder
	for r := 0; r < barRows; r++ {
		level := float64(barRows - r)
		b.WriteString(eqBarRow(w, colW, heights, level, barRows, r == refLine))
		b.WriteString("\n")
	}
	b.WriteString(eqLabelRow(w, colW, sel))
	if showGains {
		b.WriteString("\n" + eqGainRow(w, colW, gains, sel))
	}
	return b.String()
}
