package main

// After a while with no key or mouse, the cover and the lyrics take the whole
// screen. Any key or click brings everything back, and does nothing else.

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const defaultSaverMinutes = 5

// saverDue is whether the screensaver is to be up.
func (m model) saverDue() bool {
	if !configBool(m.cfg, "ui.screensaver", false) || m.phase != phaseReady || m.tooSmall() {
		return false
	}
	// a question waits to be seen
	if m.form != nil || m.confirm != nil || m.doomed != nil || m.quitOpen || m.configDialogOpen() {
		return false
	}
	after := rangeSetting(m.cfg, "ui.screensaver_after", defaultSaverMinutes, 1, 240)
	return m.t-m.idleAt >= float64(after)*60
}

func (m model) saverView() string {
	h, rows := m.h, m.h-4
	artRows := max(1, min(rows-3, m.w/5))
	artW := artRows * 2
	var art []string
	if m.art != nil && m.st.Now.ID != "" && configBool(m.cfg, "artwork.enabled", true) {
		art = m.cover(m.art, artW, artRows)
	}
	if art == nil {
		art = placeholderTile(artW, artRows)
	}
	title, artist := m.st.Now.Title, m.st.Now.Artist
	if title == "" {
		title = "nothing playing"
	}
	left := append(art, "",
		colored(fgBright, true, ansi.Truncate(title, artW, "…")),
		colored(fgDim, false, ansi.Truncate(artist, artW, "…")))

	lw := max(1, min(70, m.w-artW-10))
	var right []string
	switch {
	case m.st.Live:
		right = []string{colored(accentHi, false, liveMark)}
	default:
		lyRows := max(1, min(rows, 15))
		right = strings.Split(m.lyricsText(lw, lyRows), "\n")
	}
	side := func(lines []string, w int) string {
		out := make([]string, rows)
		top := max(0, (rows-len(lines))/2)
		for i := range out {
			line := ""
			if n := i - top; n >= 0 && n < len(lines) {
				line = lines[n]
			}
			out[i] = pad(line, w)
		}
		return strings.Join(out, "\n")
	}
	body := beside(beside(side(left, artW), side(nil, 4)), side(right, lw))
	return lipgloss.Place(m.w, h, lipgloss.Center, lipgloss.Center, body)
}
