package main

import (
	"strings"
	"testing"
)

const longNote = "not allowed: the server refused to add this song to the playlist because it is shared by someone else (status 403, ref END)"

// seen is every row of the bar over a minute, drawn four times a second.
func seen(m model, rows int) []string {
	m.marq = &marquee{}
	var out []string
	for at := 0.0; at < 60; at += 0.25 {
		m.t = at
		out = append(out, strings.Join(barLines(m, rows), "\n"))
	}
	return out
}

func anyHas(frames []string, s string) bool {
	for _, f := range frames {
		if strings.Contains(f, s) {
			return true
		}
	}
	return false
}

func TestCompactBarScrollsALongAlbum(t *testing.T) {
	ascii(t)
	m := largeModel(100, 40)
	m.largeBar = false
	m.st.Now.Title, m.st.Now.Artist = "Song", "Singer"
	m.st.Now.Album = strings.Repeat("A Very Long Album Name ", 5) + "THE END"
	frames := seen(m, 2)
	if !strings.Contains(frames[0], "Song — Singer · A Very Long Album") {
		t.Errorf("at first: %q", frames[0])
	}
	if !anyHas(frames, "THE END") {
		t.Error("the end of the album never shows")
	}
	m.stillTitles = true
	if l := barLines(m, 2); !strings.Contains(l[0], "…") {
		t.Errorf("kept still: %q", l[0])
	}
}

func TestALongNoteScrollsToItsEnd(t *testing.T) {
	ascii(t)
	for _, large := range []bool{true, false} {
		m := largeModel(100, 40)
		m.largeBar, m.note = large, longNote
		rows := 2
		if large {
			rows = 4
		}
		frames := seen(m, rows)
		if !anyHas(frames, "not allowed") || !anyHas(frames, "ref END)") {
			t.Errorf("large %v: the note is not shown whole", large)
		}
	}
}

func TestALongNoteStaysUntilItHasBeenRead(t *testing.T) {
	for _, large := range []bool{true, false} {
		m := largeModel(100, 40)
		m.largeBar = large
		m.note = longNote
		// one pass: the wait at the start, the way to the end, the wait there
		pass := 2*marqueePause + float64(width(longNote)-m.noteRoom())*marqueeStep
		if m.noteLife() < pass {
			t.Errorf("large %v: kept %.1fs, one pass is %.1fs", large, m.noteLife(), pass)
		}
		m.note = "added to queue"
		if m.noteLife() != noteSeconds {
			t.Errorf("large %v: a short note is kept %.1fs", large, m.noteLife())
		}
	}
}
