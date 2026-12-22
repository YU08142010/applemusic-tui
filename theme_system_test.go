package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestTheFixedThemesExist(t *testing.T) {
	for _, name := range []string{"rose-pine", "everforest", "kanagawa", "dracula"} {
		if got := themeFromConfig(map[string]string{"theme.name": name}); got.name != name {
			t.Errorf("theme %q gave %q", name, got.name)
		}
	}
}

func omarchyColors(t *testing.T, colors string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if colors == "" {
		return
	}
	dir := filepath.Join(home, ".local", "state", "omarchy", "current", "theme")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "colors.toml"), []byte(colors), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSystemThemeTakesTheOmarchyColors(t *testing.T) {
	omarchyColors(t, `mode = "dark"
accent = "#808080"
selection = "#292e42"
muted = "#414868"
background = "#000000"
foreground = "#a9b1d6"
dark_foreground = "#565f89"
bright_foreground = "#ffffff"
`)
	got := themeFromConfig(map[string]string{"theme.name": "system", "theme.sel_bg": "#111111"})
	want := theme{name: "system", accent: "#808080", accentHi: "#a0a0a0", accentLo: "#404040",
		fgBright: "#ffffff", fgDim: "#a9b1d6", fgFaint: "#565f89", borderDim: "#414868",
		selBg: lipgloss.Color("#111111")}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func terminalReplies(t *testing.T, reply string) {
	t.Helper()
	real := askTerminal
	askTerminal = func(string) string { return reply }
	t.Cleanup(func() { askTerminal = real })
}

// Without Omarchy the colors are the terminal's own: background, text and blue.
func TestSystemThemeFallsBackToTheTerminalColors(t *testing.T) {
	omarchyColors(t, "")
	terminalReplies(t, "\x1b]10;rgb:ffff/ffff/ffff\x1b\\\x1b]11;rgb:00/00/00\a"+
		"\x1b]4;4;rgb:8080/8080/8080\x1b\\\x1b[?62;4c")
	got := themeFromConfig(map[string]string{"theme.name": "system"})
	want := theme{name: "system", accent: "#808080", accentHi: "#a0a0a0", accentLo: "#404040",
		fgBright: "#ffffff", fgDim: "#cccccc", fgFaint: "#808080", borderDim: "#4d4d4d", selBg: "#2e2e2e"}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestSystemThemeWithNothingToGoByIsTheDefault(t *testing.T) {
	for name, c := range map[string]struct{ colors, reply string }{
		"nothing":              {},
		"a broken omarchy one": {colors: `accent = "blue"`},
		"no blue in the reply": {reply: "\x1b]10;rgb:ff/ff/ff\a\x1b]11;rgb:00/00/00\a\x1b[?62c"},
	} {
		omarchyColors(t, c.colors)
		terminalReplies(t, c.reply)
		if got := themeFromConfig(map[string]string{"theme.name": "system"}); got.name != themes[0].name {
			t.Errorf("%s: theme %q", name, got.name)
		}
	}
}
