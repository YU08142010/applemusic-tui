package main

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/x/ansi"
)

// The KEY & TEMPO panel: the tempo in large figures, four beats lit in turn and
// the key under them.

// figures are the digits, three cells wide and three rows high.
var figures = [10][3]string{
	{"█▀█", "█ █", "▀▀▀"},
	{"▀█ ", " █ ", "▄█▄"},
	{"▀▀█", "█▀▀", "▀▀▀"},
	{"▀▀█", " ▀█", "▀▀▀"},
	{"█ █", "▀▀█", "  ▀"},
	{"█▀▀", "▀▀█", "▀▀▀"},
	{"█▀▀", "█▀█", "▀▀▀"},
	{"▀▀█", "  █", "  ▀"},
	{"█▀█", "█▀█", "▀▀▀"},
	{"█▀█", "▀▀█", "▀▀▀"},
}

// largeTempo is the number in figures with BPM beside its middle row.
func largeTempo(bpm int) []string {
	rows := make([]string, 3)
	for i, d := range fmt.Sprint(bpm) {
		for r := range rows {
			if i > 0 {
				rows[r] += " "
			}
			rows[r] += figures[d-'0'][r]
		}
	}
	rows[0] += "    "
	rows[1] += " BPM"
	rows[2] += "    "
	return rows
}

// stale is how long after the last known beat one is still lit, in milliseconds.
const stale = 2000

// beatInBar is which of four beats is being played at ms, -1 for none. It goes
// by Apple's bars, so a bar starts on the first one; a longer bar goes round.
func beatInBar(a engine.Analysis, ms int) int {
	// Apple's two lists can differ by a little for the same moment
	const slack = 50
	beats := func(until int) int { n, _ := slices.BinarySearch(a.Beats, until+1); return n }
	n := beats(ms)
	if n == 0 || ms-a.Beats[len(a.Beats)-1] > stale {
		return -1
	}
	start := a.Beats[0]
	if len(a.Bars) > 0 {
		bar, _ := slices.BinarySearch(a.Bars, ms+1)
		start = a.Bars[max(0, bar-1)]
	}
	return ((n-1-beats(start-slack))%4 + 4) % 4
}

// beatDots are the four beats of a bar with the one being played lit. It is read
// off the position in the song, so it stands still while that does.
func (m model) beatDots(a engine.Analysis, w int) string {
	lit := beatInBar(a, int(m.lyPos().Milliseconds()))
	dots := make([]string, 4)
	for i := range dots {
		dots[i] = colored(fgFaint, false, "○")
		if i == lit {
			dots[i] = colored(accentHi, true, "●")
		}
	}
	return strings.Join(dots, strings.Repeat(" ", max(1, min(4, (w-4)/3))))
}

func (m model) tuneBody(s *panelSlot, w, rows int) string {
	if m.panelWants("key_tempo") == "" || !s.loaded || s.err != "" {
		return says(w, rows, m.waiting(s, "key_tempo"))
	}
	found := s.analysis
	if found.BPM == 0 && found.Key == "" {
		return says(w, rows, "no tempo data")
	}
	key := found.Key
	if key == "" {
		key = "—"
	}
	dots, under := m.beatDots(found, w), colored(fgBright, true, key)

	bpm := int(math.Round(found.BPM))
	// in the lowest panel that takes the figures, the beats share the key's line
	beside := colored(accentHi, false, strings.ReplaceAll(ansi.Strip(dots), strings.Repeat(" ", max(1, min(4, (w-4)/3))), " ")) + " " + under
	if bpm > 0 && rows >= 4 {
		if large := largeTempo(bpm); width(large[1]) <= w && (rows > 4 || width(beside) <= w) {
			var lines []string
			for _, l := range large {
				lines = append(lines, colored(accentHi, false, l))
			}
			if rows == 4 {
				return middle(append(lines, beside), w, rows)
			}
			if rows >= 6 {
				lines = append(lines, "")
			}
			return middle(append(lines, dots, under), w, rows)
		}
	}
	small := "— BPM"
	if bpm > 0 {
		small = fmt.Sprintf("%d BPM", bpm)
	}
	if rows < 3 {
		both := colored(fgBright, true, small) + "  " + under
		if width(both) > w {
			both = colored(fgBright, true, small) + " " + under
		}
		return middle([]string{both, dots}, w, rows)
	}
	return middle([]string{colored(fgBright, true, small), dots, under}, w, rows)
}
