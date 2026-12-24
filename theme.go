package main

import (
	"bufio"
	"image"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"
)

// theme is a full palette. The zero-value name "" is never registered.
type theme struct {
	name      string
	accent    lipgloss.Color
	accentHi  lipgloss.Color
	accentLo  lipgloss.Color
	fgBright  lipgloss.Color
	fgDim     lipgloss.Color
	fgFaint   lipgloss.Color
	borderDim lipgloss.Color
	selBg     lipgloss.Color
}

// themes[0] is the default. "auto" carries the apple palette as its base and
// has its accent trio replaced per track by the artwork's dominant color.
var themes = []theme{
	{"apple", "#FA233B", "#FB5C74", "#8A1E30", "#F2F2F7", "#8E8E93", "#5A5A5E", "#3A3A3C", "#2C2C2E"},
	{"catppuccin", "#F38BA8", "#F5C2E7", "#7D3C50", "#CDD6F4", "#9399B2", "#6C7086", "#45475A", "#313244"},
	{"gruvbox", "#FB4934", "#FE8019", "#9D0006", "#EBDBB2", "#A89984", "#7C6F64", "#504945", "#3C3836"},
	{"nord", "#88C0D0", "#8FBCBB", "#5E81AC", "#ECEFF4", "#D8DEE9", "#7B88A1", "#434C5E", "#3B4252"},
	{"mono", "#E5E5E5", "#FFFFFF", "#7A7A7A", "#F5F5F5", "#9A9A9A", "#6A6A6A", "#3A3A3A", "#2A2A2A"},
	{"tokyonight", "#7AA2F7", "#BB9AF7", "#3D59A1", "#C0CAF5", "#A9B1D6", "#565F89", "#3B4261", "#292E42"},
	{"rose-pine", "#EB6F92", "#EBBCBA", "#7A3B50", "#E0DEF4", "#908CAA", "#6E6A86", "#403D52", "#26233A"},
	{"everforest", "#A7C080", "#C3D89B", "#5C6A44", "#D3C6AA", "#9DA9A0", "#7A8478", "#4F585E", "#3D484D"},
	{"kanagawa", "#7E9CD8", "#957FB8", "#2D4F67", "#DCD7BA", "#C8C093", "#727169", "#54546D", "#2A2A37"},
	{"dracula", "#BD93F9", "#FF79C6", "#5A3F87", "#F8F8F2", "#BFC0CB", "#6272A4", "#44475A", "#343746"},
	{"auto", "#FA233B", "#FB5C74", "#8A1E30", "#F2F2F7", "#8E8E93", "#5A5A5E", "#3A3A3C", "#2C2C2E"},
}

// "random" wears one of the presets, drawn once and kept for the run. "auto" is
// not among them: it takes its colors from the music.
const randomTheme = "random"

var (
	randomPick  string // the preset drawn, "" before
	randomIndex = rand.IntN
)

// randomThemes is what can be drawn, leaving out not.
func randomThemes(not string) []string {
	var names []string
	for _, t := range themes {
		if t.name != "auto" && t.name != not {
			names = append(names, t.name)
		}
	}
	return names
}

func drawTheme(not string) string {
	pool := randomThemes(not)
	randomPick = pool[randomIndex(len(pool))]
	return randomPick
}

// themeNames are what can be chosen as a theme.
func themeNames() []string {
	names := []string{"system", randomTheme}
	for _, t := range themes {
		names = append(names, t.name)
	}
	return names
}

func knownTheme(name string) bool { return slices.Contains(themeNames(), name) }

func applyTheme(t theme) {
	accent, accentHi, accentLo = t.accent, t.accentHi, t.accentLo
	fgBright, fgDim, fgFaint = t.fgBright, t.fgDim, t.fgFaint
	borderDim, selBg = t.borderDim, t.selBg
}

func themeByName(name string) *theme {
	for i := range themes {
		if themes[i].name == name {
			return &themes[i]
		}
	}
	return nil
}

// configDir matches the engine's convention (profileDir in engine/engine.go).
// AMTUI_CONFIG_DIR overrides it, which is also how the tests isolate state.
func configDir() string {
	if d := os.Getenv("AMTUI_CONFIG_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "amtui")
}

// stripComment removes a trailing `#` comment, ignoring `#` inside double
// quotes so hex colors like accent = "#FA233B" survive.
var bareColor = regexp.MustCompile(`^#([0-9a-fA-F]{6}|[0-9a-fA-F]{3})(\s|$)`)

func stripComment(line string) string {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case '#':
			// a color written without quotes is a value, not a comment
			if !inQuotes && !(strings.HasSuffix(strings.TrimSpace(line[:i]), "=") && bareColor.MatchString(line[i:])) {
				return strings.TrimSpace(line[:i])
			}
		}
	}
	return strings.TrimSpace(line)
}

// parseConfig reads a deliberately small TOML subset: `[section]` headers and
// `key = value` lines, `#` comments, optional quotes around values. Keys come
// back as "section.key". An array, on one line or several, comes back as it is
// written for whoever reads it.
// ponytail: no types, no inline tables — add a real TOML library only if the
// config actually grows to need them.
func parseConfig(r io.Reader) map[string]string {
	out := map[string]string{}
	scanConfig(r, func(key, value string, _ int, _ string) {
		if key == "" {
			return
		}
		// the named layouts are gone through in the file's order
		if name, _, ok := layoutNameOf(key); ok && !slices.Contains(sectionList(out[keyLayoutNames]), name) {
			out[keyLayoutNames] = strings.TrimPrefix(out[keyLayoutNames]+","+name, ",")
		}
		out[key] = value
	})
	return out
}

// scanConfig calls set for every setting, with its line number and the line
// without its comment. A line that is neither a setting nor a section header
// goes to set with no key.
func scanConfig(r io.Reader, set func(key, value string, line int, text string)) {
	section := ""
	var lines []string
	for sc := bufio.NewScanner(r); sc.Scan(); {
		lines = append(lines, stripComment(sc.Text()))
	}
	for i := 0; i < len(lines); i++ {
		line, n := lines[i], i+1
		switch {
		case line == "":
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.TrimSpace(line[1 : len(line)-1])
			if name, ok := strings.CutPrefix(section, layoutPrefix); ok {
				section = layoutPrefix + strings.Trim(name, `"' `)
			}
		default:
			k, v, ok := strings.Cut(line, "=")
			k = strings.Trim(strings.TrimSpace(k), `"`)
			if !ok || k == "" {
				set("", "", n, line)
				continue
			}
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, "[") {
				if whole, last, ok := wholeArray(v, lines, i); ok {
					v, i = whole, last
				}
			}
			v = strings.Trim(v, `"`)
			if section != "" {
				k = section + "." + k
			}
			set(k, v, n, line)
		}
	}
}

// openBrackets is how many of a line's [ are still to be closed, not counting
// those in quotes.
func openBrackets(s string) int {
	n, quoted := 0, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '[':
			n++
		case r == ']':
			n--
		}
	}
	return n
}

// hasSetting is whether a line has a "=" outside quotes.
func hasSetting(line string) bool {
	quoted := false
	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == '=' && !quoted:
			return true
		}
	}
	return false
}

// wholeArray joins an array written over several lines, from the value on line
// at, and says which line closes it. One never closed takes nothing with it: a
// setting or a section ends the search.
func wholeArray(v string, lines []string, at int) (string, int, bool) {
	for i := at; ; {
		if openBrackets(v) <= 0 {
			return v, i, true
		}
		i++
		if i >= len(lines) || hasSetting(lines[i]) ||
			(strings.HasPrefix(lines[i], "[") && strings.HasSuffix(lines[i], "]") && !strings.Contains(lines[i], `"`)) {
			return "", at, false
		}
		v += " " + lines[i]
	}
}

// loadConfig reads ~/.config/amtui/config.toml. A missing or unreadable file is
// not an error — the defaults simply stand.
func loadConfig() map[string]string {
	d := configDir()
	if d == "" {
		return map[string]string{}
	}
	f, err := os.Open(filepath.Join(d, "config.toml"))
	if err != nil {
		return map[string]string{}
	}
	defer f.Close()
	return parseConfig(f)
}

func configBool(cfg map[string]string, key string, def bool) bool {
	v, ok := cfg[key]
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func configString(cfg map[string]string, key string) string {
	return strings.TrimSpace(cfg[key])
}

func configInt(cfg map[string]string, key string, def int) int {
	v, ok := cfg[key]
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// Pixels below these thresholds are background, not identity: near-grey or
// near-black areas would otherwise dominate most covers.
const (
	dominantMinSat = 0.25
	dominantMinVal = 0.15
	dominantBins   = 24 // hue buckets
)

func colorfulRGB(r, g, b uint8) colorful.Color {
	return colorful.Color{
		R: float64(r) / 255, G: float64(g) / 255, B: float64(b) / 255,
	}
}

// dominantColor buckets the image's colorful pixels by hue and returns the
// weighted mean color of the heaviest bucket. ok is false when the image has no
// colorful pixels at all (greyscale covers), in which case the caller keeps the
// preset accent.
func dominantColor(img image.Image) (colorful.Color, bool) {
	if img == nil {
		return colorful.Color{}, false
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return colorful.Color{}, false
	}
	// Sample on a grid of at most ~64x64 points regardless of source size.
	stepX := max(1, b.Dx()/64)
	stepY := max(1, b.Dy()/64)

	var sumR, sumG, sumB, weight [dominantBins]float64
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x8000 {
				continue // transparent
			}
			c := colorfulRGB(uint8(r16>>8), uint8(g16>>8), uint8(b16>>8))
			h, s, v := c.Hsv()
			if s < dominantMinSat || v < dominantMinVal {
				continue
			}
			bin := int(h/360*dominantBins) % dominantBins
			w := s * v // vivid, bright pixels count more
			sumR[bin] += c.R * w
			sumG[bin] += c.G * w
			sumB[bin] += c.B * w
			weight[bin] += w
		}
	}
	best, bestW := -1, 0.0
	for i, w := range weight {
		if w > bestW {
			best, bestW = i, w
		}
	}
	if best < 0 || bestW == 0 {
		return colorful.Color{}, false
	}
	return colorful.Color{
		R: sumR[best] / bestW, G: sumG[best] / bestW, B: sumB[best] / bestW,
	}, true
}

// accentTrio turns one cover color into the accent/accentHi/accentLo set,
// clamping saturation and value so dark or washed-out covers stay readable.
func accentTrio(c colorful.Color) (lipgloss.Color, lipgloss.Color, lipgloss.Color) {
	h, s, v := c.Hsv()
	s = math.Max(s, 0.55)
	v = math.Min(math.Max(v, 0.62), 0.95)
	base := colorful.Hsv(h, s, v)
	hi := colorful.Hsv(h, math.Max(s-0.15, 0), math.Min(v+0.15, 1))
	lo := colorful.Hsv(h, math.Min(s+0.10, 1), v*0.42)
	return lipgloss.Color(base.Hex()),
		lipgloss.Color(hi.Hex()),
		lipgloss.Color(lo.Hex())
}

// pulseGain caps how far the bass can brighten the accent. Small on purpose:
// a big swing reads as flicker, not rhythm.
const pulseGain = 0.22

// pulse brightens c by amount (0..1). An unparsable color is returned as-is so
// a bad config value can never blank the UI.
func pulse(c lipgloss.Color, amount float64) lipgloss.Color {
	if amount <= 0 {
		return c
	}
	col, err := colorful.Hex(string(c))
	if err != nil {
		return c
	}
	h, s, v := col.Hsv()
	v = math.Min(v+amount*pulseGain, 1)
	return lipgloss.Color(colorful.Hsv(h, s, v).Hex())
}

// applyAutoTheme re-derives the accent trio from the current artwork. Only the
// accent moves — background and text stay neutral so no cover can make the UI
// unreadable. A no-op unless the "auto" theme is active.
func (m *model) applyAutoTheme() {
	if m.themeName != "auto" || m.art == nil {
		return
	}
	c, ok := dominantColor(m.art)
	if !ok {
		return // greyscale cover: keep whatever accent is already showing
	}
	accent, accentHi, accentLo = accentTrio(c)
}

// themeFromConfig picks the preset named by the config, else the default, and
// applies any per-color overrides on top.
func themeFromConfig(cfg map[string]string) theme {
	t := themes[0]
	name := cfg["theme.name"]
	if name == randomTheme {
		if randomPick == "" {
			drawTheme("")
		}
		name = randomPick
	}
	if found := themeByName(name); found != nil {
		t = *found
	}
	if cfg["theme.name"] == "system" {
		if sys, ok := systemTheme(); ok {
			t = sys
		}
	}
	set := func(key string, dst *lipgloss.Color) {
		if v := cfg["theme."+key]; hexColorValue.MatchString(v) {
			*dst = lipgloss.Color(v)
		}
	}
	set("accent", &t.accent)
	set("accent_hi", &t.accentHi)
	set("accent_lo", &t.accentLo)
	set("fg_bright", &t.fgBright)
	set("fg_dim", &t.fgDim)
	set("fg_faint", &t.fgFaint)
	set("border_dim", &t.borderDim)
	set("sel_bg", &t.selBg)
	return t
}
