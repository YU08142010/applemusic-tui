package main

import (
	"slices"
	"testing"
	"time"
)

// drawing makes the next draws take these positions of what they draw from.
func drawing(t *testing.T, at ...int) {
	old, pick := randomIndex, randomPick
	randomPick = ""
	randomIndex = func(n int) int {
		if len(at) == 0 {
			t.Error("a theme was drawn again")
			return 0
		}
		i := at[0]
		at = at[1:]
		return i % n
	}
	t.Cleanup(func() { randomIndex, randomPick = old, pick; applyTheme(themes[0]) })
}

func TestRandomThemeIsDrawnOnceFromThePresets(t *testing.T) {
	drawing(t, 3)
	cfg := map[string]string{"theme.name": "random", "theme.sel_bg": "#111111"}
	got := themeFromConfig(cfg)
	if got.name != themes[3].name || got.accent != themes[3].accent || got.selBg != "#111111" {
		t.Fatalf("theme = %+v", got)
	}
	if again := themeFromConfig(cfg); again.name != got.name {
		t.Fatalf("then %q, want %q", again.name, got.name)
	}
}

func TestRandomThemePool(t *testing.T) {
	pool := randomThemes("")
	want := []string{"apple", "catppuccin", "gruvbox", "nord", "mono", "tokyonight",
		"rose-pine", "everforest", "kanagawa", "dracula"}
	if !slices.Equal(pool, want) {
		t.Fatalf("pool = %v", pool)
	}
}

func TestRandomThemeCanBeSetForTheDayOrNight(t *testing.T) {
	drawing(t, 3)
	cfg := map[string]string{"theme.name": "mono", "theme.day": "random"}
	noon := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	if got := themeAt(cfg, noon).name; got != "nord" {
		t.Fatalf("at noon %q", got)
	}
	if got := themeAt(cfg, noon.Add(11*time.Hour)).name; got != "mono" {
		t.Fatalf("at night %q", got)
	}
}

func TestChoosingRandomThemeDrawsAnother(t *testing.T) {
	drawing(t, 0, 0)
	var m model
	m.cfg = map[string]string{}
	m = m.wearTheme("random")
	first := m.themeName
	m = m.wearTheme("random")
	if first != "apple" || m.themeName != "catppuccin" || m.note != "theme: catppuccin" {
		t.Fatalf("first %q then %q, note %q", first, m.themeName, m.note)
	}
}

func TestReloadKeepsTheRandomThemeWhileItIsAsked(t *testing.T) {
	m := appModel(t)
	drawing(t, 3, 4)
	writeConfig(t, "[theme]\nname = \"random\"\n")
	m.cfg = loadConfig()
	m.themeName = themeAt(m.cfg, timeNow()).name
	m, _ = m.reloadSettings()
	if m.themeName != "nord" {
		t.Fatalf("after reload %q", m.themeName)
	}
	writeConfig(t, "[theme]\nname = \"gruvbox\"\n")
	m, _ = m.reloadSettings()
	writeConfig(t, "[theme]\nname = \"random\"\n")
	m, _ = m.reloadSettings()
	if m.themeName != "mono" {
		t.Fatalf("asked for again %q", m.themeName)
	}
}

func TestRandomThemeIsOfferedAndAccepted(t *testing.T) {
	m := appModel(t)
	writeConfig(t, "[theme]\nname = \"random\"\nnight = \"random\"\n")
	if wrong := loadConfigMistakes(); len(wrong) != 0 {
		t.Fatal(wrong)
	}
	for _, want := range []string{"Theme: random", "Theme: system"} {
		if !slices.ContainsFunc(m.paletteActions(), func(a paletteAction) bool { return a.name == want }) {
			t.Errorf("no %q in the palette", want)
		}
	}
}

func TestRandomThemeCommand(t *testing.T) {
	m := appModel(t)
	drawing(t, 2)
	m = runNamed(t, m, "Theme: random")
	if m.themeName != "gruvbox" {
		t.Fatalf("theme %q", m.themeName)
	}
	if !knownCommand(nil, "theme: random") {
		t.Error(":theme random is not known")
	}
}
