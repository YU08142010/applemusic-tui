package main

import (
	"fmt"
	"io"
	"maps"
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
	kindLanguage
	kindCountry
	kindTab
	kindSeconds
	kindChoice
	kindRange
	kindSections
	kindStyles
	kindClock
)

// choices are the words a kindChoice setting can be, and ranges the lowest and
// highest a kindRange one can be.
var (
	choices = map[string][]string{
		"ui.border":       {"rounded", "square", "double", "none"},
		"ui.time":         {"total", "remaining"},
		"ui.player_bar":   {"large", "compact"},
		"ui.scroll_speed": {"slow", "normal", "fast"},
		keyClockStyle:     {clockDots, clockASCII, clockText},
		keyVizStyle:       vizNames(),
	}
	ranges = map[string][2]int{"ui.queue_width": {25, 60}, "ui.volume_step": {1, 50}, "ui.screensaver_after": {1, 240},
		"playback.vocal_cut": {1, 100}}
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
	"ui.video":                 {kindBool, "false"},
	"browser.require_chrome":   {kindBool, "true"},
	"browser.terminal_sign_in": {kindBool, "true"},
	"playback.autoplay":        {kindBool, "false"},
	"playback.resume":          {kindBool, "true"},
	"playback.seek_seconds":    {kindSeconds, "5"},
	"playback.vocal_cut":       {kindRange, "100"},
	"ui.start_tab":             {kindTab, "player"},
	"ui.scroll_titles":         {kindBool, "true"}, "ui.confirm_quit": {kindBool, "true"},
	"ui.notify":     {kindBool, "true"},
	"ui.show_queue": {kindBool, "true"}, "ui.show_lyrics": {kindBool, "true"},
	"ui.short_hints": {kindBool, "false"}, "ui.audio_quality": {kindBool, "false"},
	"ui.smooth_progress": {kindBool, "true"},
	"ui.show_hints":      {kindBool, "true"}, "ui.nerd_icons": {kindBool, "true"}, "ui.mouse": {kindBool, "true"},
	"ui.queue_width": {kindRange, "42"}, "ui.volume_step": {kindRange, "5"},
	"ui.player_bar": {kindChoice, "large"},
	"ui.border":     {kindChoice, "rounded"}, "ui.time": {kindChoice, "total"}, "ui.scroll_speed": {kindChoice, "normal"},
	"ui.library": {kind: kindSections}, "ui.start_section": {kind: kindSections},
	"visualizer.enabled":    {kindBool, "true"},
	keyVizStyles:            {kind: kindStyles},
	"ui.screensaver":        {kindBool, "false"},
	keyClockStyle:           {kindChoice, clockDots},
	"ui.lyrics_translation": {kindLanguage, "no translation"},
	"ui.screensaver_after":  {kindRange, "5"},
	"theme.day":             {kindTheme, ""},
	"theme.night":           {kindTheme, ""},
	"theme.day_starts":      {kindClock, defaultDayStarts},
	"theme.night_starts":    {kindClock, defaultNightStarts},
	"artwork.enabled":       {kindBool, "true"}, "artwork.mosaic": {kindBool, "false"},
	// no longer used, and no mistake in a config that still has it
	"artwork.min_lyrics_width": {kind: kindString},
	// checked together, by layoutSpec
	keyColumns: {kind: kindString}, keyRows: {kind: kindString},
	keyWidths: {kind: kindString}, keyHeights: {kind: kindString},
	keyVizStyle:      {kindChoice, "the last one chosen"},
	"lastfm.api_key": {kind: kindString}, "lastfm.api_secret": {kind: kindString},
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
	all, values := map[string]setting{}, map[string]string{}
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
		all[key], values[key] = setting{value, line, text}, value
		if key == "ui.library" || key == "ui.start_section" {
			sections[key] = setting{value, line, text}
		}
		if _, setting, ok := layoutNameOf(key); ok && slices.Contains(layoutKeys, setting) {
			return // checked together, below
		}
		if problem := configProblem(key, value); problem != "" {
			found[key] = configMistake{line, text, problem}
		}
	})
	_, keyProblems := resolveKeys(values)
	_, aliasProblems := resolveCommands(values)
	maps.Copy(keyProblems, aliasProblems)
	for key, problem := range keyProblems {
		at := all[key]
		found[key] = configMistake{at.line, at.text, problem}
	}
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
	// the videos' section is there only with videos on
	if at, ok := sections["ui.library"]; ok && found["ui.library"].problem == "" && !configBool(values, "ui.video", false) {
		for _, name := range sectionList(at.value) {
			if sec, ok := sectionNamed(name); ok && sec == secVideos {
				found["ui.library"] = configMistake{at.line, at.text, sectionNames[secVideos] + " needs video = true, ignored"}
			}
		}
	}
	// the visualizer to start with has to be one "v" goes through
	if at, ok := all[keyVizStyle]; ok && found[keyVizStyle].problem == "" {
		if mode, ok := vizNamed(at.value); ok && !slices.Contains(vizRotation(values), mode) {
			found[keyVizStyle] = configMistake{at.line, at.text,
				at.value + " is not in [visualizer] styles, using the first of those"}
		}
	}
	switch spec, key, problem := layoutSpec(values); {
	case problem != "":
		at := all[key]
		found[key] = configMistake{at.line, at.text, problem + ", using the standard layout"}
	case spec != nil:
		for _, key := range layoutOverrides {
			if at, ok := all[key]; ok && found[key].problem == "" {
				found[key] = configMistake{at.line, at.text, "[ui.layout] takes its place on the Player tab"}
			}
		}
	}
	// each named layout on its own
	var named []string
	for key := range values {
		if name, _, ok := layoutNameOf(key); ok && !slices.Contains(named, name) {
			named = append(named, name)
		}
	}
	for _, name := range named {
		with := asLayout(values, name)
		spec, key, problem := layoutSpec(with)
		where := func(setting string) string { return layoutPrefix + name + "." + setting }
		if problem == "" && spec == nil {
			for _, setting := range layoutKeys {
				if _, ok := with["ui.layout."+setting]; ok {
					key, problem = "ui.layout."+setting, "no columns or rows"
				}
			}
		}
		if problem == "" && name == standardLayout {
			for _, setting := range layoutKeys {
				if _, ok := with["ui.layout."+setting]; ok {
					key, problem = "ui.layout."+setting, "the standard layout is [ui.layout]"
				}
			}
		}
		if problem != "" {
			at := all[where(strings.TrimPrefix(key, "ui.layout."))]
			found[where("")] = configMistake{at.line, at.text, problem + ", this layout is left out"}
		} else if style, ok := all[where("visualizer_style")]; ok {
			if _, ok := vizNamed(style.value); !ok {
				found[where("style")] = configMistake{style.line, style.text, "unknown visualizer, ignored"}
			}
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
	if strings.HasPrefix(key, keySection) || strings.HasPrefix(key, commandSection) {
		return "" // checked together
	}
	// genres are not a fixed set, so these keys are not in configKeys
	if strings.HasPrefix(key, genreSection) {
		if presetNamed(value) == nil {
			return "unknown preset, using the built-in one"
		}
		return ""
	}
	setting, known := configKeys[key]
	if !known {
		if i := strings.LastIndexByte(key, '.'); i > 0 {
			return "unknown setting in [" + key[:i] + "], ignored"
		}
		return "unknown setting, ignored"
	}
	switch setting.kind {
	case kindTheme:
		if value != "" && !knownTheme(value) {
			return "unknown theme, using " + themes[0].name
		}
	case kindClock:
		if _, ok := clockMinutes(value); !ok {
			return "not a time like 07:00, using " + setting.def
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
	case kindStyles:
		names := sectionList(value)
		if len(names) == 0 {
			return "empty, using all visualizers"
		}
		for _, name := range names {
			if _, ok := vizNamed(name); !ok {
				return "unknown visualizer " + name + ", ignored"
			}
		}
	case kindSections:
		for _, name := range sectionList(value) {
			if _, ok := sectionNamed(name); !ok {
				return "unknown library section " + name + ", ignored"
			}
		}
	}
	return ""
}
