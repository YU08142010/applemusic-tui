package main

import (
	"strings"
	"testing"
)

func mistakes(config string) []configMistake { return configMistakes(strings.NewReader(config)) }

func TestAColorWorksWithoutQuotes(t *testing.T) {
	cfg := parseConfig(strings.NewReader("[theme]\naccent = #FA233B\nfg_dim = #abc # grey\nname = nord # comment\n"))
	for key, want := range map[string]string{"theme.accent": "#FA233B", "theme.fg_dim": "#abc", "theme.name": "nord"} {
		if cfg[key] != want {
			t.Errorf("%s = %q, want %q", key, cfg[key], want)
		}
	}
}

func TestALayoutWithAQuotedNameIsThere(t *testing.T) {
	cfg := parseConfig(strings.NewReader("[ui.layouts.\"my work\"]\ncolumns = [[\"queue\"]]\n"))
	got := configLayouts(cfg)
	if len(got) != 2 || got[1].name != "my work" {
		t.Errorf("%+v", got)
	}
}

func TestSettingsThatDoNothingAreSaid(t *testing.T) {
	for _, config := range []string{
		"[ui.layouts.standard]\ncolumns = [[\"queue\"]]\n",
		"[ui]\nlibrary = [\"Music Videos\"]\n",
	} {
		if got := mistakes(config); len(got) != 1 {
			t.Errorf("%q: %+v", config, got)
		}
	}
	for _, config := range []string{
		"[ui]\nvideo = true\nlibrary = [\"Music Videos\"]\n",
		"[ui]\nlyrics_translation = \"off\"\n",
	} {
		if got := mistakes(config); len(got) != 0 {
			t.Errorf("%q: %+v", config, got)
		}
	}
}

func TestTranslationOffAsksNothing(t *testing.T) {
	m := model{cfg: map[string]string{"ui.lyrics_translation": "off"}, lyFor: "1"}
	m.ly.Lines = lyricLines("a")
	m.ly.Lines[0].Key = "L1"
	if m.askTranslation() != nil {
		t.Error("asked for a language called off")
	}
}

func TestUnknownArgumentsDoNotStartThePlayer(t *testing.T) {
	for arg, code := range map[string]int{"--help": 0, "-h": 0, "help": 0, "--hepl": 2, "start": 2} {
		text, got, done := argument(arg)
		if !done || got != code || !strings.Contains(text, "lastfm-auth") {
			t.Errorf("%s: %d %v %q", arg, got, done, text)
		}
	}
	if text, _, done := argument("--version"); !done || !strings.Contains(text, "amtui ") {
		t.Errorf("version: %q", text)
	}
}
