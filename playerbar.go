package main

// The large player bar: the cover at the left, then the title, the artist, the
// key hints and the progress bar, with volume, shuffle and repeat at the right.

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	barCoverRows = 4
	barCoverCols = 2 * barCoverRows // cells are about twice as tall as wide
	// The large bar takes two rows more than the compact one, which a smaller
	// terminal cannot spare.
	largeBarMinW, largeBarMinH = 80, 28
)

// barRows is the height of the transport inside its border.
func (m model) barRows() int {
	if m.largeBar && m.w >= largeBarMinW && m.h >= largeBarMinH {
		return barCoverRows
	}
	return 2
}

// barLead is the column the large bar's text starts at: after the cover, where
// covers are wanted at all.
func (m model) barLead() int {
	if !configBool(m.cfg, "artwork.enabled", true) {
		return 1
	}
	return 1 + barCoverCols + 2
}

func (m model) barCover() []string {
	if c := m.cover(m.art, barCoverCols, barCoverRows); c != nil {
		return c
	}
	blank := make([]string, barCoverRows)
	for i := range blank {
		blank[i] = colored(fgFaint, false, strings.Repeat("░", barCoverCols))
	}
	return blank
}

func (m model) largeTransport(w int) string {
	faint := func(s string) string { return colored(fgFaint, false, s) }
	dim := func(s string) string { return colored(fgDim, false, s) }
	pink := func(s string) string { return colored(accentHi, false, s) }

	lead := m.barLead()
	room := w - lead
	title, artist := m.st.Now.Title, m.st.Now.Artist
	if title == "" {
		title, artist = "nothing playing", "press "+m.keys.show("/")+" to find music"
	}
	if album := m.st.Now.Album; album != "" {
		artist += " · " + album
	}

	before, bars, after := m.volumeStatus()
	volSt := faint
	if m.focus == focusPlayer {
		volSt = pink
	}
	vol := faint("vol ") + volSt(bars) + dim(after)
	modes := faint(strings.TrimRight(strings.TrimSuffix(before, "vol "), " ") + " ")

	name, mark, tail, end := m.rowName("transport", m.st.Now.ID, true,
		title, "", m.marks(m.st.Now.ID, m.st.Now.Explicit), room-width(vol)-1)
	l1 := colored(fgBright, true, name) + mark + faint(tail) + end
	by, _, byTail, _ := m.rowName("transport-by", m.st.Now.ID, true, artist, "", "", room-width(modes)-1)
	l2 := dim(by + byTail)
	if m.audioInitializing() {
		l1, l2 = m.audioInitializingLine(), ""
	} else if m.loading != "" {
		l1 = pink(m.spinner()+" ") + dim("loading ") + colored(fgBright, true, m.loading) + dim("…")
		l2 = ""
	}
	hints := fitHints(m.keys.hint(m.barHints()), room-1)
	if m.note != "" {
		hints = ansi.Truncate(m.note+" ", max(0, room-1), "…")
	}

	icon := "⏸"
	if !m.st.Playing {
		icon = "▶"
	}
	_, barW := m.progressGeometry(w)
	frac := 0.0
	if m.st.Dur > 0 {
		frac = min(float64(m.st.Pos)/float64(m.st.Dur), 1)
	}
	l4 := pink(icon+" ") + dim(fmtTime(m.st.Pos)+" ") +
		m.progressBar(barW, int(frac*float64(barW))) + dim(" "+m.endTime())

	left := []string{l1, l2, "", l4}
	right := []string{vol, modes, faint(hints), ""}
	var cover []string
	if lead > 1 {
		cover = m.barCover()
	}
	out := make([]string, barCoverRows)
	for i := range out {
		line := " "
		if cover != nil {
			line += cover[i] + "  "
		}
		gap := max(0, room-width(left[i])-width(right[i]))
		out[i] = line + pad(left[i]+strings.Repeat(" ", gap)+right[i], room)
	}
	return strings.Join(out, "\n")
}
