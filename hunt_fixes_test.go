package main

import (
	"strings"
	"testing"
)

func TestWrappedBreaksAWordWiderThanTheRoom(t *testing.T) {
	for _, c := range []struct {
		text string
		w    int
	}{{"作詞家の名前Songwriter", 12}, {"長い名前ABC", 8}, {"by Supercalifragilistic", 6}} {
		lines := wrapped(c.text, c.w, 100)
		for _, l := range lines {
			if l == "" || width(l) > c.w {
				t.Errorf("%q at %d: %q", c.text, c.w, lines)
				break
			}
		}
		if got, want := strings.ReplaceAll(strings.Join(lines, ""), " ", ""), strings.ReplaceAll(c.text, " ", ""); got != want {
			t.Errorf("%q at %d lost text: %q", c.text, c.w, got)
		}
	}
	if got := wrapped("one\n\ntwo", 20, 100); len(got) != 3 || got[1] != "" {
		t.Errorf("paragraph break: %q", got)
	}
}

func TestNarrowCompactBarKeepsTheVolume(t *testing.T) {
	ascii(t)
	for w := 70; w <= 130; w++ {
		for _, state := range []string{"", "instrumental", "vocal cut", "downloading voice model", "loading voice model"} {
			m := largeModel(w, 40)
			m.largeBar = false
			m.kar.effect, m.st.Volume = state, 100
			m.st.Pos, m.st.Dur = 3700e9, 4000e9
			line := barLines(m, 2)[1]
			x, barW := m.progressGeometry(w - 2)
			if !strings.Contains(line, "100%") || width(line) != w || barW < 10 || x+barW > w-2 {
				t.Errorf("%d %q: %q", w, state, line)
				return
			}
		}
	}
	m := largeModel(208, 40)
	m.largeBar, m.kar.effect = false, "vocal cut"
	if line := barLines(m, 2)[1]; !strings.Contains(line, "⇄ off") || !strings.Contains(line, "vocal cut") {
		t.Errorf("wide: %q", line)
	}
}

func TestShortHintsKeepTheEqualizerKeys(t *testing.T) {
	ascii(t)
	m := largeModel(208, 40)
	m.shortHints = true
	m.eqOpen = true
	if got := m.barHints(); got != eqHints {
		t.Errorf("hints: %q", got)
	}
}
