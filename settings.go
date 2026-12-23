package main

// The settings of the config file that change how the interface behaves.

import (
	"strings"
	"time"
)

const (
	startLibrary    = "library"
	defaultSeekStep = 5 * time.Second
	genreSection    = "equalizer.genres."
)

// applySettings takes them from m.cfg.
func (m model) applySettings() model {
	if strings.EqualFold(configString(m.cfg, "ui.start_tab"), startLibrary) {
		m.lib.open, m.focus = true, focusQueue // read once the player is ready
	}
	m.stillTitles = !configBool(m.cfg, "ui.scroll_titles", true)
	m.quitAtOnce = !configBool(m.cfg, "ui.confirm_quit", true)
	m.notify = configBool(m.cfg, "ui.notify", true)
	m.resume = configBool(m.cfg, "playback.resume", true)
	if n := configInt(m.cfg, "playback.seek_seconds", 0); n > 0 {
		m.seekBy = time.Duration(n) * time.Second
	}
	m.genres = map[string]string{}
	for key, preset := range m.cfg {
		if genre, ok := strings.CutPrefix(key, genreSection); ok && presetNamed(preset) != nil {
			m.genres[strings.ToLower(genre)] = preset
		}
	}
	return m.applyUI()
}

func (m model) seekStep() time.Duration {
	if m.seekBy > 0 {
		return m.seekBy
	}
	return defaultSeekStep
}

// presetNamed is the preset of that name, in any case, or nil.
func presetNamed(name string) *eqPreset {
	for i := range eqPresets {
		if strings.EqualFold(eqPresets[i].name, name) {
			return &eqPresets[i]
		}
	}
	return nil
}
