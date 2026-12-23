package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestHelpIsOneBigPopupOfThreeColumns(t *testing.T) {
	ascii(t)
	for _, size := range [][2]int{{70, 22}, {100, 30}, {200, 60}} {
		out := ansi.Strip(model{w: size[0], h: size[1]}.helpView())
		rows := strings.Split(out, "\n")
		if len(rows) > size[1] {
			t.Errorf("%v: %d rows", size, len(rows))
		}
		var top, heads string
		wide := 0
		for _, r := range rows {
			wide = max(wide, width(strings.TrimSpace(r)))
			if strings.Contains(r, "KEYS") {
				top = r
			}
			if strings.Contains(r, "PLAYBACK") {
				heads = r
			}
		}
		if wide > size[0] || wide > 110 {
			t.Errorf("%v: %d wide", size, wide)
		}
		if !strings.Contains(top, "╭") || !strings.Contains(heads, "BROWSING ─") || !strings.Contains(heads, "SONG ─") {
			t.Errorf("%v:\n%s", size, out)
		}
		if strings.Contains(out, "any key") {
			t.Error("says how to close")
		}
		for _, want := range []string{"mute", "sleep timer", "song menu", "Shift ↑↓", "reorder", "play next", "play last", "quit"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: no %q", size, want)
			}
		}
	}
	big := len(strings.Split(strings.TrimSpace(model{w: 160, h: 50, keys: allBound()}.helpView()), "\n"))
	small := len(strings.Split(strings.TrimSpace(model{w: 70, h: 22, keys: allBound()}.helpView()), "\n"))
	if big <= small {
		t.Errorf("it does not grow: %d and %d rows", small, big)
	}
}
