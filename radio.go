package main

// A live station has no lyrics: its cover and name stand where they would be.

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const liveMark = "● LIVE"

func (m model) livePanel(w, h int) string {
	rows := h - 1
	var lines []string
	center := func(s string, n int) { lines = append(lines, strings.Repeat(" ", max(0, (w-n)/2))+s) }
	cover := func(art int) []string {
		if m.art != nil && configBool(m.cfg, "artwork.enabled", true) {
			return m.cover(m.art, art*2, art)
		}
		return placeholderTile(art*2, art)
	}
	title := func(room int) (string, string) {
		name := ansi.Truncate(m.st.Now.Title, max(1, room), "…")
		return colored(fgBright, true, name), colored(accentHi, false, liveMark)
	}
	// The cover stands over the name, or beside it in a panel too short for that.
	if art := min(rows-3, w/2); art >= 4 {
		for _, line := range cover(art) {
			center(line, art*2)
		}
		name, live := title(w)
		lines = append(lines, "")
		center(name, width(name))
		center(live, width(live))
	} else if art := min(rows, w/4); art >= 2 {
		name, live := title(w - art*2 - 3)
		block := max(width(name), width(live))
		left := max(0, (w-art*2-3-block)/2)
		for r, line := range cover(art) {
			text := ""
			switch r {
			case (art - 2) / 2:
				text = name
			case (art-2)/2 + 1:
				text = live
			}
			lines = append(lines, strings.Repeat(" ", left)+line+"   "+text)
		}
	} else {
		name, live := title(w)
		center(name, width(name))
		center(live, width(live))
	}

	out := make([]string, rows)
	top := max(0, (rows-len(lines))/2)
	for r := range out {
		line := ""
		if i := r - top; i >= 0 && i < len(lines) {
			line = lines[i]
		}
		out[r] = pad(line, w)
	}
	return strings.Join(out, "\n")
}
