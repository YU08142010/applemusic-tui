package main

// A theme for the day and one for the night, by the clock: [theme] day and
// night, from day_starts and night_starts.

import "time"

const (
	defaultDayStarts   = "07:00"
	defaultNightStarts = "19:00"
)

// clockMinutes reads a time of day such as 7:00 or 19:30.
func clockMinutes(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// byTheClock is whether the config changes the theme with the time.
func byTheClock(cfg map[string]string) bool {
	return configString(cfg, "theme.day") != "" || configString(cfg, "theme.night") != ""
}

// themeNameAt is the theme the config names for that time.
func themeNameAt(cfg map[string]string, now time.Time) string {
	name := cfg["theme.name"]
	if !byTheClock(cfg) {
		return name
	}
	starts := func(key, def string) int {
		if n, ok := clockMinutes(configString(cfg, key)); ok {
			return n
		}
		n, _ := clockMinutes(def)
		return n
	}
	day := starts("theme.day_starts", defaultDayStarts)
	night := starts("theme.night_starts", defaultNightStarts)
	at := now.Hour()*60 + now.Minute()
	isDay := at >= day && at < night
	if day >= night { // the day runs over midnight
		isDay = at >= day || at < night || day == night
	}
	key := "theme.night"
	if isDay {
		key = "theme.day"
	}
	if chosen := configString(cfg, key); chosen == "system" || themeByName(chosen) != nil {
		return chosen
	}
	return name
}

// themeAt is the whole theme for that time, the config's colors on top.
func themeAt(cfg map[string]string, now time.Time) theme {
	with := make(map[string]string, len(cfg))
	for k, v := range cfg {
		with[k] = v
	}
	with["theme.name"] = themeNameAt(cfg, now)
	return themeFromConfig(with)
}

// followClock changes the theme when its time has come.
func (m *model) followClock() {
	if !byTheClock(m.cfg) {
		return
	}
	name := themeNameAt(m.cfg, timeNow())
	if name == m.themeFor {
		return
	}
	m.themeFor = name
	t := themeAt(m.cfg, timeNow())
	m.themeName = t.name
	applyTheme(t)
	m.applyAutoTheme()
}
