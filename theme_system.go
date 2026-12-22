package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"
)

// askTerminal is replaced in tests.
var askTerminal = ttyQuery

// systemTheme takes the colors already in use around amtui: Omarchy's theme if
// there is one, else the terminal's own. ok is false when neither can be read.
func systemTheme() (theme, bool) {
	if t, ok := omarchyTheme(); ok {
		return t, true
	}
	return terminalTheme()
}

func omarchyTheme() (theme, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return theme{}, false
	}
	f, err := os.Open(filepath.Join(home, ".local", "state", "omarchy", "current", "theme", "colors.toml"))
	if err != nil {
		return theme{}, false
	}
	defer f.Close()
	values := parseConfig(f)
	c := map[string]colorful.Color{}
	for _, key := range []string{"accent", "background", "selection", "muted",
		"foreground", "dark_foreground", "bright_foreground"} {
		v, err := colorful.Hex(values[key])
		if err != nil {
			return theme{}, false
		}
		c[key] = v
	}
	t := paletteFrom(c["accent"], c["bright_foreground"], c["background"])
	t.fgDim, t.fgFaint = hexColor(c["foreground"]), hexColor(c["dark_foreground"])
	t.borderDim, t.selBg = hexColor(c["muted"]), hexColor(c["selection"])
	return t, true
}

// colorReply matches an answer to OSC 10, 11 or 4: which color, then its
// red, green and blue in one to four hex digits each.
var colorReply = regexp.MustCompile(`\x1b\](10|11|4;4);rgb:([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})`)

// terminalTheme asks for the text, background and blue colors. A terminal has
// no notion of an accent, so blue stands in for it.
func terminalTheme() (theme, bool) {
	reply := askTerminal("\x1b]10;?\x1b\\\x1b]11;?\x1b\\\x1b]4;4;?\x1b\\")
	c := map[string]colorful.Color{}
	for _, m := range colorReply.FindAllStringSubmatch(reply, -1) {
		var rgb [3]float64
		for i, digits := range m[2:] {
			n, err := strconv.ParseUint(digits, 16, 16)
			if err != nil {
				return theme{}, false
			}
			rgb[i] = float64(n) / float64(uint64(1)<<(4*len(digits))-1)
		}
		c[m[1]] = colorful.Color{R: rgb[0], G: rgb[1], B: rgb[2]}
	}
	if len(c) != 3 {
		return theme{}, false
	}
	fg, bg := c["10"], c["11"]
	t := paletteFrom(c["4;4"], fg, bg)
	// Steps from the text toward the background, so light terminals work too.
	t.fgDim, t.fgFaint = hexColor(fg.BlendRgb(bg, 0.2)), hexColor(fg.BlendRgb(bg, 0.5))
	t.borderDim, t.selBg = hexColor(fg.BlendRgb(bg, 0.7)), hexColor(fg.BlendRgb(bg, 0.82))
	return t, true
}

// paletteFrom fills the accent steps. They are blended rather than shifted in
// hue or saturation, so grey and light themes stay what they are.
func paletteFrom(accent, bright, background colorful.Color) theme {
	return theme{
		name:     "system",
		accent:   hexColor(accent),
		accentHi: hexColor(accent.BlendRgb(bright, 0.25)),
		accentLo: hexColor(accent.BlendRgb(background, 0.5)),
		fgBright: hexColor(bright),
	}
}

func hexColor(c colorful.Color) lipgloss.Color { return lipgloss.Color(c.Clamped().Hex()) }
