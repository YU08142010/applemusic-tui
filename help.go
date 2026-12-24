package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The transport hint line ran to 96 cells against a 70-column minimum terminal,
// so its tail was simply cut off — and every key added to the app made that
// worse. The inline hints now carry only what gets a beginner moving, and this
// overlay carries the full set.
//
// Entries are terse on purpose: three columns have to fit in the 70×22 minimum
// terminal. A key reference is scanned, not read.

// shortHints is the last thing dropped: whatever else does not fit, the user
// still needs to be told where the full list is.
const shortHints = "? keys "

// transportHints is the one-line reminder in the corner of the transport bar.
func transportHints(focus int) string {
	switch focus {
	case focusPlayer:
		return "←→ seek · ↑↓ volume · n/p track · v viz · ? keys "
	case focusLyrics:
		return "↑↓ line · ↵ seek · tab next · ? keys "
	case focusPanel:
		return "↑↓ select · ↵ play · m menu · tab next · ? keys "
	}
	return "↑↓ select · ↵ play · m menu · / search · space pause · ? keys "
}

// panelHints are the panels whose keys are not those of a list.
var panelHints = map[string]string{
	"equalizer":    "←→ band · ↑↓ level · P presets · tab next · ? keys ",
	"artist":       "↑↓ scroll · tab next · ? keys ",
	"credits":      "↑↓ scroll · tab next · ? keys ",
	"editorial":    "↑↓ scroll · tab next · ? keys ",
	"shuffle_pick": "↑↓ another · ↵ play · m menu · tab next · ? keys ",
}

// hints is the reminder for where the keys are.
func (m model) hints() string {
	if h, ok := panelHints[m.panelAt]; ok && m.focus == focusPanel {
		return h
	}
	return transportHints(m.focus)
}

// libraryHints are for the panels of the Library tab.
const libraryHints = "↑↓ select · ↵ open · m menu · f filter · A next · esc back · g player · ? keys "

// fitHints picks the longest form that fits whole in the space left beside the
// track title. Truncating instead would cut mid-word and, worse, silently.
func fitHints(hints string, room int) string {
	if lipgloss.Width(hints) <= room {
		return hints
	}
	if lipgloss.Width(shortHints) <= room {
		return shortHints
	}
	return ""
}

type helpEntry struct{ keys, action string }

type helpSection struct {
	title   string
	entries []helpEntry
}

var helpSections = []helpSection{
	{"PLAYBACK", []helpEntry{
		{"space", "play / pause"},
		{"n p", "next / back"},
		{"← →", "seek 5 s"},
		{"↑ ↓", "volume"},
		{"M", "mute"},
		{"s", "shuffle"},
		{"r", "repeat"},
		{"t", "sleep timer"},
	}},
	{"BROWSING", []helpEntry{
		{"/", "search"},
		{"Tab", "switch focus"},
		{"j k", "move"},
		{"Enter", "play / open"},
		{"Esc", "back / close"},
		{"←→", "menu / list"},
		{"g", "player / library"},
		{"f", "filter"},
	}},
	{"SONG", []helpEntry{
		{"m", "song menu"},
		{"A", "play next"},
		{"a", "play last"},
		{"x", "remove"},
		{"Shift ↑↓", "reorder"},
	}},
	{"LOOK", []helpEntry{
		{"v", "visualizer"},
		{"L", "layouts"},
		{"Q", "equalizer"},
		{"[ ]", "timing"},
		{"K", "karaoke"},
	}},
	{"APP", []helpEntry{
		{":", "commands"},
		{"O", "output"},
		{"u", "account"},
		{"R", "reload"},
		{"?", "this help"},
		{"q", "quit (asks)"},
	}},
}

// helpColumns is which sections stand in which column.
var helpColumns = [3][]int{{0, 3}, {1}, {2, 4}}

// helpFor is helpSections with what the config changes.
func (m model) helpFor() []helpSection {
	step := int(m.seekStep().Seconds())
	out := make([]helpSection, len(helpSections))
	for i, s := range helpSections {
		out[i] = helpSection{s.title, slices.Clone(s.entries)}
		for j, e := range out[i].entries {
			switch {
			case e.keys == "← →":
				out[i].entries[j].action = fmt.Sprintf("seek %d s", step)
			case e.keys == "q" && m.quitAtOnce:
				out[i].entries[j].action = "quit"
			}
		}
		if s.title == "LOOK" && configString(m.cfg, "ui.lyrics_translation") != "" {
			out[i].entries = append(out[i].entries, helpEntry{"T", "translation"})
		}
		if s.title == "LOOK" && m.videos {
			out[i].entries = append(out[i].entries, helpEntry{"V", "video size"})
		}
	}
	// what has no key is not listed: ":" has it by name
	for i := range out {
		for j := range out[i].entries {
			out[i].entries[j].keys = m.keys.helpKeys(out[i].entries[j].keys)
		}
		out[i].entries = slices.DeleteFunc(out[i].entries, func(e helpEntry) bool { return e.keys == "" })
	}
	return out
}

// renderHelpColumn draws the sections under one another, each as wide as the
// column's widest line. airy leaves a line under each heading.
func renderHelpColumn(sections []helpSection, airy bool) []string {
	pink := lipgloss.NewStyle().Foreground(accentHi).Bold(true)
	dim := lipgloss.NewStyle().Foreground(fgDim)

	keys, action := 0, 0
	for _, s := range sections {
		for _, e := range s.entries {
			keys = max(keys, width(e.keys))
			action = max(action, width(e.action))
		}
	}
	w := keys + 2 + action
	var lines []string
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, pad("", w))
		}
		rule := strings.Repeat("─", max(0, w-width(s.title)-1))
		lines = append(lines, pad(pink.Render(s.title)+" "+colored(borderDim, false, rule), w))
		if airy {
			lines = append(lines, pad("", w))
		}
		for _, e := range s.entries {
			lines = append(lines, pad(pink.Render(pad(e.keys, keys))+"  "+dim.Render(e.action), w))
		}
	}
	return lines
}

func (m model) helpView() string {
	all := m.helpFor()
	draw := func(airy bool) (cols [3][]string, w, h int) {
		for i, pick := range helpColumns {
			var sections []helpSection
			for _, s := range pick {
				sections = append(sections, all[s])
			}
			cols[i] = renderHelpColumn(sections, airy)
			w += width(cols[i][0])
			h = max(h, len(cols[i]))
		}
		return cols, w, h
	}
	cols, w, h := draw(true)
	if h+4 > m.h { // the border and a blank line above and below
		cols, w, h = draw(false)
	}
	// The space between and around the columns grows with the screen, to a point.
	gap := max(1, min(6, (m.w-w-2)/4))
	side := max(0, min(gap, (m.w-w-2-2*gap)/2))
	top := max(0, min(2, (m.h-h-2)/2))
	inner := w + 2*gap + 2*side

	blank := strings.Repeat(" ", inner)
	var body []string
	for range top {
		body = append(body, blank)
	}
	for i := range h {
		var parts [3]string
		for c, col := range cols {
			parts[c] = pad("", width(col[0]))
			if i < len(col) {
				parts[c] = col[i]
			}
		}
		margin := strings.Repeat(" ", side)
		body = append(body, margin+strings.Join(parts[:], strings.Repeat(" ", gap))+margin)
	}
	for range top {
		body = append(body, blank)
	}

	edge := func(s string) string { return colored(accent, false, s) }
	title := " KEYS "
	lines := []string{edge(borderStyle.TopLeft+borderStyle.Top) + colored(accentHi, true, title) +
		edge(strings.Repeat(borderStyle.Top, max(0, inner-1-width(title)))+borderStyle.TopRight)}
	for _, l := range body {
		lines = append(lines, edge(borderStyle.Left)+l+edge(borderStyle.Right))
	}
	lines = append(lines, edge(borderStyle.BottomLeft+strings.Repeat(borderStyle.Bottom, inner)+borderStyle.BottomRight))
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}
