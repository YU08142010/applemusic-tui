package main

// The large player bar: the cover at the left, then the title, the artist, the
// key hints and the progress bar, with volume, shuffle and repeat at the right.

import (
	"strings"
	"time"
)

const (
	barCoverRows = 4
	barCoverCols = 2 * barCoverRows // cells are about twice as tall as wide
	// The large bar takes two rows more than the compact one, which a smaller
	// terminal cannot spare.
	largeBarMinW, largeBarMinH = 80, 28
)

// barRows is the height of the transport inside its border.
// The controls stand before the times on the progress row. compactLead is what
// else the compact bar's row takes: " ▄▄ ", the controls and two spaces.
const (
	controlsWidth = 9 // "⏮  ▶  ⏭  "
	compactLead   = 4 + controlsWidth + 2
	minSeekWidth  = 20
)

func (m model) barControls() string {
	icon := "⏸"
	if !m.st.Playing {
		icon = "▶"
	}
	return "⏮  " + icon + "  ⏭  "
}

// controlAt is the key of the control at column x of the screen, "" for none.
func (m model) controlAt(x int) string {
	start := 4 // " ▄▄ "
	if m.barRows() > 2 {
		start = m.barLead()
	}
	switch d := x - 1 - start; { // the border
	case d < 0 || d >= controlsWidth-1:
		return ""
	case d < 2:
		return "p"
	case d < 5:
		return " "
	default:
		return "n"
	}
}

// barStates are what is on, in the order shown.
func (m model) barStates() []string {
	var out []string
	song := m.st.Now.ID != "" && m.st.Now.Kind != videoKind
	if song && m.kar.effect != "" {
		out = append(out, m.kar.effect)
	}
	if gains := m.eqApplied(); song && !eqIsFlat(gains) {
		out = append(out, "EQ "+eqPresetName(gains))
	}
	switch {
	case m.sleepSong != "":
		out = append(out, "sleep: end of song")
	case !m.sleepAt.IsZero():
		out = append(out, "sleep "+fmtTime(max(0, m.sleepAt.Sub(timeNow())+time.Second-1)))
	}
	if song && m.showQuality && m.st.Quality != "" {
		out = append(out, m.st.Quality)
	}
	return out
}

// fitStates joins as many of the states, from the first, as room holds.
func fitStates(states []string, room int) string {
	for n := len(states); n > 0; n-- {
		if s := strings.Join(states[:n], " · "); width(s) <= room {
			return s
		}
	}
	return ""
}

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
	// the states share their row with the hints, which give way first
	status := fitStates(m.barStates(), room-1)
	gap := 0
	if status != "" {
		gap = width(status) + 3
	}
	hints := fitHints(m.keys.hint(m.barHints()), room-1-gap)
	if m.note != "" {
		hints = m.scrolled("note", "", m.note, max(0, room-2)) + " "
		if width(hints) > room-gap {
			status = ""
		}
	}
	switch {
	case status == "":
	case hints == "":
		hints = status + " "
	default:
		hints = status + "   " + hints
	}
	_, barW := m.progressGeometry(w)
	frac := 0.0
	if m.st.Dur > 0 {
		frac = min(float64(m.st.Pos)/float64(m.st.Dur), 1)
	}
	l4 := pink(m.barControls()) + dim(fmtTime(m.st.Pos)+" ") +
		m.progressBar(barW, frac*float64(barW)) + dim(" "+m.endTime())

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
