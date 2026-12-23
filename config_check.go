package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type configKind int

const (
	kindString configKind = iota
	kindTheme
	kindColor
	kindBool
	kindInt
	kindLanguage
	kindCountry
	kindTab
	kindSeconds
	kindChoice
	kindRange
	kindSections
)

// choices are the words a kindChoice setting can be, and ranges the lowest and
// highest a kindRange one can be.
var (
	choices = map[string][]string{
		"ui.border":       {"rounded", "square", "double", "none"},
		"ui.time":         {"total", "remaining"},
		"ui.scroll_speed": {"slow", "normal", "fast"},
	}
	ranges = map[string][2]int{"ui.queue_width": {25, 60}, "ui.volume_step": {1, 50}}
)

// configSetting is one setting amtui reads. def is what a wrong value of a
// switch or number gives way to.
type configSetting struct {
	kind configKind
	def  string
}

// configKeys is every setting amtui reads. Add new ones here and to
// docs/config.example.toml.
var configKeys = map[string]configSetting{
	"theme.name":   {kind: kindTheme},
	"theme.accent": {kind: kindColor}, "theme.accent_hi": {kind: kindColor}, "theme.accent_lo": {kind: kindColor},
	"theme.fg_bright": {kind: kindColor}, "theme.fg_dim": {kind: kindColor}, "theme.fg_faint": {kind: kindColor},
	"theme.border_dim": {kind: kindColor}, "theme.sel_bg": {kind: kindColor},
	"visualizer.peaks": {kindBool, "true"}, "visualizer.pulse": {kindBool, "true"},
	"apple.country":            {kindCountry, "auto"},
	"apple.language":           {kindLanguage, defaultLanguage},
	"browser.headless":         {kindBool, "true"},
	"browser.require_chrome":   {kindBool, "true"},
	"browser.terminal_sign_in": {kindBool, "true"},
	"playback.autoplay":        {kindBool, "false"},
	"playback.resume":          {kindBool, "true"},
	"playback.seek_seconds":    {kindSeconds, "5"},
	"ui.start_tab":             {kindTab, "player"},
	"ui.scroll_titles":         {kindBool, "true"}, "ui.confirm_quit": {kindBool, "true"},
	"ui.notify":     {kindBool, "true"},
	"ui.show_queue": {kindBool, "true"}, "ui.show_lyrics": {kindBool, "true"},
	"ui.show_hints": {kindBool, "true"}, "ui.nerd_icons": {kindBool, "true"}, "ui.mouse": {kindBool, "true"},
	"ui.queue_width": {kindRange, "42"}, "ui.volume_step": {kindRange, "5"},
	"ui.border": {kindChoice, "rounded"}, "ui.time": {kindChoice, "total"}, "ui.scroll_speed": {kindChoice, "normal"},
	"ui.library": {kind: kindSections}, "ui.start_section": {kind: kindSections},
	"visualizer.enabled": {kindBool, "true"},
	"artwork.enabled":    {kindBool, "true"}, "artwork.mosaic": {kindBool, "false"},
	"artwork.min_lyrics_width": {kindInt, "30"},
	"lastfm.api_key":           {kind: kindString}, "lastfm.api_secret": {kind: kindString},
}

const defaultLanguage = "en-US"

var languageTag = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,4})*$`)

// configLanguage is the language Apple Music is asked for names in.
func configLanguage(cfg map[string]string) string {
	if v := configString(cfg, "apple.language"); languageTag.MatchString(v) {
		return v
	}
	return defaultLanguage
}

var countryCode = regexp.MustCompile(`^[a-zA-Z]{2}$`)

// configCountry is the store chosen in place of the account's own, "" for
// "auto".
func configCountry(cfg map[string]string) string {
	if v := configString(cfg, "apple.country"); countryCode.MatchString(v) {
		return strings.ToLower(v)
	}
	return ""
}

var hexColorValue = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// configMistake is a line of the config that does not do what it says.
type configMistake struct {
	line    int
	text    string // the line without its comment
	problem string // what is wrong, and what happens instead
}

// configMistakes lists the mistakes in the config, in the file's order. Of a
// setting given twice only the last counts, as it does when read.
func configMistakes(r io.Reader) []configMistake {
	found := map[string]configMistake{}
	var out []configMistake
	type setting struct {
		value string
		line  int
		text  string
	}
	sections := map[string]setting{}
	scanConfig(r, func(key, value string, line int, text string) {
		if key == "" {
			problem := "not key = value, ignored"
			if strings.HasPrefix(text, "[") {
				problem = "no closing ], ignored"
			}
			out = append(out, configMistake{line, text, problem})
			return
		}
		delete(found, key)
		if key == "ui.library" || key == "ui.start_section" {
			sections[key] = setting{value, line, text}
		}
		if problem := configProblem(key, value); problem != "" {
			found[key] = configMistake{line, text, problem}
		}
	})
	// the two section settings have to agree
	if at, ok := sections["ui.start_section"]; ok && found["ui.start_section"].problem == "" {
		var listed []string
		for _, name := range sectionList(sections["ui.library"].value) {
			if _, ok := sectionNamed(name); ok {
				listed = append(listed, name)
			}
		}
		same := func(name string) bool { return strings.EqualFold(name, at.value) }
		if at.value != "" && len(listed) > 0 && !slices.ContainsFunc(listed, same) {
			found["ui.start_section"] = configMistake{at.line, at.text, strconv.Quote(at.value) + " is not in library, ignored"}
		}
	}
	for _, m := range found {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b configMistake) int { return a.line - b.line })
	return out
}

// loadConfigMistakes is configMistakes for the file loadConfig reads.
func loadConfigMistakes() []configMistake {
	d := configDir()
	if d == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(d, "config.toml"))
	if err != nil {
		return nil
	}
	defer f.Close()
	return configMistakes(f)
}

func configProblem(key, value string) string {
	// genres are not a fixed set, so these keys are not in configKeys
	if strings.HasPrefix(key, genreSection) {
		if presetNamed(value) == nil {
			return "unknown preset, using the built-in one"
		}
		return ""
	}
	setting, known := configKeys[key]
	if !known {
		if section, _, ok := strings.Cut(key, "."); ok {
			return "unknown setting in [" + section + "], ignored"
		}
		return "unknown setting, ignored"
	}
	switch setting.kind {
	case kindTheme:
		if value != "" && value != "system" && themeByName(value) == nil {
			return "unknown theme, using " + themes[0].name
		}
	case kindColor:
		if value != "" && !hexColorValue.MatchString(value) {
			return "not a #RRGGBB color, using the theme's"
		}
	case kindBool:
		if _, err := strconv.ParseBool(value); err != nil {
			return "not true or false, using " + setting.def
		}
	case kindLanguage:
		if value != "" && !languageTag.MatchString(value) {
			return "not a language tag like en-US or ja, using " + setting.def
		}
	case kindCountry:
		if value != "" && value != "auto" && !countryCode.MatchString(value) {
			return "not auto or a two-letter country like us, using " + setting.def
		}
	case kindTab:
		if value != "" && !strings.EqualFold(value, "player") && !strings.EqualFold(value, startLibrary) {
			return "not player or library, using " + setting.def
		}
	case kindSeconds:
		if n, err := strconv.Atoi(value); err != nil || n <= 0 {
			return "not a number of seconds above 0, using " + setting.def
		}
	case kindChoice:
		words := choices[key]
		if value != "" && !slices.Contains(words, strings.ToLower(value)) {
			return "not " + strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1] + ", using " + setting.def
		}
	case kindRange:
		if r := ranges[key]; rangeSetting(map[string]string{key: value}, key, r[0]-1, r[0], r[1]) < r[0] {
			return fmt.Sprintf("not a number from %d to %d, using %s", r[0], r[1], setting.def)
		}
	case kindSections:
		for _, name := range sectionList(value) {
			if _, ok := sectionNamed(name); !ok {
				return "unknown library section " + name + ", ignored"
			}
		}
	case kindInt:
		if _, err := strconv.Atoi(value); err != nil {
			return "not a number, using " + setting.def
		}
	}
	return ""
}
