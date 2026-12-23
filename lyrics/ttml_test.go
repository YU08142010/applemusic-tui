package lyrics

import (
	"slices"
	"testing"
	"time"
)

const ttmlHead = `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:itunes="http://music.apple.com/lyric-ttml-internal" xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><head><metadata><iTunesMetadata><translations><translation><text for="L1">not a lyric</text></translation></translations><songwriters><songwriter>Writer</songwriter></songwriters></iTunesMetadata></metadata></head><body dur="6:27.988">`

func TestParseTTMLReadsTimedLines(t *testing.T) {
	got := ParseTTML(ttmlHead + `<div><p begin="9.5" end="12">first &amp; line</p><p begin="1:00.549" end="1:03">second</p></div>` +
		// Word timing: spans, with the spaces between them; backing vocals nest.
		`<div><p begin="1:02:03.25" end="1:02:04"><span begin="1" end="2">word</span> <span begin="2" end="3">by</span> <span ttm:role="x-bg"><span>(word)</span></span></p></div></body></tt>`)
	want := []Line{
		{At: 9500 * time.Millisecond, Text: "first & line"},
		{At: 60549 * time.Millisecond, Text: "second"},
		{At: time.Hour + 2*time.Minute + 3250*time.Millisecond, Text: "word by (word)"},
	}
	if !got.Synced || !slices.Equal(got.Lines, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTTMLKeepsUntimedLyricsPlain(t *testing.T) {
	got := ParseTTML(ttmlHead + `<div><p>one</p><p>two</p></div></body></tt>`)
	if got.Synced || !slices.Equal(got.Lines, []Line{{At: -1, Text: "one"}, {At: -1, Text: "two"}}) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTTMLOfNothing(t *testing.T) {
	for _, src := range []string{"", "not xml", "<tt><body/></tt>"} {
		if got := ParseTTML(src); len(got.Lines) != 0 || got.Synced {
			t.Errorf("ParseTTML(%q) = %+v", src, got)
		}
	}
}

// A line break inside a line would break the panel layout; the ideographic
// space used in Japanese lyrics has to survive.
func TestParseTTMLKeepsEachLineOnOneRow(t *testing.T) {
	got := ParseTTML(ttmlHead + "<div><p begin=\"1\">\n\t<span>君の</span>\u3000<span>声</span>\r\n</p></div></body></tt>")
	if len(got.Lines) != 1 || got.Lines[0].Text != "君の\u3000声" {
		t.Fatalf("got %+v", got)
	}
}

// A backing vocal may be written before the words it is sung over.
func TestABackingVocalWrittenFirstDoesNotHoldTheHighlight(t *testing.T) {
	l := Lyrics{Words: [][]Word{{{At: 5 * time.Second, Till: 4}, {At: time.Second, Till: 10}, {At: 2 * time.Second, Till: 16}}}}
	if got := l.Sung(0, 3*time.Second); got != 16 {
		t.Errorf("sung %d", got)
	}
}
