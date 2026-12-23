package main

import (
	"strings"
	"testing"
	"time"
)

func TestClockStyles(t *testing.T) {
	old := timeNow
	t.Cleanup(func() { timeNow = old })
	timeNow = func() time.Time { return time.Date(2026, 12, 23, 14, 7, 0, 0, time.Local) }

	m, _ := panelModel(t, 200, 40, "clock")
	with := func(style string, w, h int) string {
		m.cfg = map[string]string{"ui.clock_style": style}
		return body(m, "clock", w, h)
	}
	// dots is what an unset or unknown style gives: "1" starts " ● " spread out
	for _, style := range []string{"", "dots", "Dots", "nonsense"} {
		expect(t, with(style, 40, 9), "  ●    ●   ●     ● ● ●  ● ● ●", "Wed 23 Dec")
	}
	expect(t, with("ascii", 40, 9), `/ || || |`, `|___  |`, "Wed 23 Dec")
	expect(t, with("text", 40, 9), "███", "Wed 23 Dec")
	// narrower, the dots close up; narrower still, today's clock
	expect(t, with("dots", 20, 9), "●●●")
	for _, style := range []string{"dots", "ascii"} {
		if got, want := with(style, 16, 9), with("text", 16, 9); got != want || !strings.Contains(got, "14:07") {
			t.Errorf("%s in a narrow panel:\n%s", style, got)
		}
		if got, want := with(style, 40, 4), with("text", 40, 4); got != want {
			t.Errorf("%s in a low panel:\n%s", style, got)
		}
		for _, size := range [][2]int{{14, 5}, {17, 6}, {29, 6}, {32, 6}, {60, 14}} {
			for _, l := range strings.Split(with(style, size[0], size[1]), "\n") {
				if width(l) > size[0] {
					t.Errorf("%s %v: %q is too wide", style, size, l)
				}
			}
		}
	}
	m.sleepSong = "1"
	for _, style := range []string{"dots", "ascii", "text"} {
		expect(t, with(style, 40, 9), "sleep after this song")
		expect(t, with(style, 40, 6), "sleep after this song", "14:07")
	}

	bad := configMistakes(strings.NewReader("[ui]\nclock_style = \"digital\"\n"))
	if len(bad) != 1 || !strings.Contains(bad[0].problem, "dots, ascii or text, using dots") {
		t.Errorf("%+v", bad)
	}
}
