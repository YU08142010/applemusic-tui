package main

import (
	"strings"
	"testing"
	"time"
)

// tunePanel is the panel with song "1" loaded: 128 BPM in F♯ minor, a beat each
// half second from 1 s, bars of four from 2 s.
func tunePanel(t *testing.T, song string) model {
	t.Helper()
	m, _ := panelModel(t, 200, 40, "key_tempo")
	m.st.Now.ID = song
	return fetched(t, m)
}

func TestKeyAndTempoFromApple(t *testing.T) {
	m := tunePanel(t, "1")
	// "128" in large digits, with BPM beside the middle row, and no "≈"
	got := body(m, "key_tempo", 30, 8)
	expect(t, got, "▀█  ▀▀█ █▀█", " █  █▀▀ █▀█ BPM", "▄█▄ ▀▀▀ ▀▀▀", "F♯ minor")
	if strings.Contains(got, "≈") {
		t.Errorf("marked as a guess:\n%s", got)
	}
	// the next song is not shown the last one's, and may have none
	m.st.Now.ID = "2"
	m.panelFetch()
	expect(t, body(m, "key_tempo", 30, 8), "loading")
	expect(t, body(tunePanel(t, "2"), "key_tempo", 30, 8), "no tempo data")
	m.st.Now.ID = ""
	expect(t, body(m, "key_tempo", 30, 8), "nothing playing")
}

func TestBeatDotsFollowTheSongsBeats(t *testing.T) {
	m := tunePanel(t, "1")
	const none, first, second, third, fourth = "○    ○    ○    ○", "●    ○    ○    ○", "○    ●    ○    ○", "○    ○    ●    ○", "○    ○    ○    ●"
	for at, want := range map[time.Duration]string{
		500:  none,                // before the first beat
		1100: third, 1600: fourth, // the pickup into the first bar
		2000: first, 2600: second, 3100: third, 3999: fourth,
		4000:  first, // the next bar
		2100:  first, // and back again after a seek
		90000: none,  // long after the last beat
	} {
		m.st.Pos = at * time.Millisecond
		if got := body(m, "key_tempo", 30, 8); !strings.Contains(got, want) {
			t.Errorf("at %v ms, no %s in:\n%s", int(at), want, got)
		}
	}
	// paused, the position and so the dot stay, however long the screen ticks
	m.st.Pos, m.st.Playing = 2600*time.Millisecond, false
	before := body(m, "key_tempo", 30, 8)
	m.t += 7
	if after := body(m, "key_tempo", 30, 8); after != before {
		t.Errorf("moved while paused:\n%s\n%s", before, after)
	}
}

func TestKeyAndTempoInASmallPanel(t *testing.T) {
	m := tunePanel(t, "1")
	m.st.Pos = 2100 * time.Millisecond
	for _, size := range [][2]int{{16, 3}, {18, 4}, {30, 3}, {10, 5}} {
		got := body(m, "key_tempo", size[0], size[1])
		expect(t, got, "128 BPM", "●", "F♯ minor")
		for _, l := range strings.Split(got, "\n") {
			if width(l) > size[0] {
				t.Errorf("%v: %q is too wide", size, l)
			}
		}
	}
	// a panel of height h has h-1 rows under its title
	expect(t, body(m, "key_tempo", 16, 5), "BPM", "▄█▄", "●", "F♯ minor")
	expect(t, body(m, "key_tempo", 18, 6), "BPM", "▄█▄", "●", "F♯ minor")
}
