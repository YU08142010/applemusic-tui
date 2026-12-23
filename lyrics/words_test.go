package lyrics

import (
	"testing"
	"time"
)

func sung(l Lyrics, i int, at time.Duration) string { return l.Lines[i].Text[:l.Sung(i, at)] }

func TestWordsAreTimedInAnyScript(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	l := ParseTTML(`<tt><body><div>` +
		`<p begin="1" end="3"> <span begin="1" end="1.5">You</span> <span begin="1.5" end="3">used</span></p>` +
		`<p begin="4" end="6"><span begin="4" end="5">塞</span><span begin="5" end="6">納</span></p>` +
		`<p begin="7" end="9"><span begin="7" end="8">تملّي</span> <span begin="8" end="9">معاك</span></p>` +
		`<p begin="10">no words</p></div></body></tt>`)
	for _, c := range []struct {
		line int
		at   time.Duration
		want string
	}{
		{0, ms(900), ""}, {0, ms(1000), "You"}, {0, ms(1600), "You used"},
		{1, ms(4500), "塞"}, {1, ms(5000), "塞納"},
		{2, ms(7000), "تملّي"}, {2, ms(8000), "تملّي معاك"},
	} {
		if got := sung(l, c.line, c.at); got != c.want {
			t.Errorf("line %d at %v: sung %q, want %q", c.line, c.at, got, c.want)
		}
	}
	if !l.HasWords(0) || l.HasWords(3) {
		t.Errorf("words: %v %v", l.HasWords(0), l.HasWords(3))
	}
	if ParseLRC("[00:01.00] a b").HasWords(0) {
		t.Error("LRC lines have no words")
	}
}

func TestBackingVocalsStandApart(t *testing.T) {
	l := ParseTTML(`<tt xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><body><p begin="1" end="4"><span begin="1" end="2">call</span><span ttm:role="x-bg"><span begin="2" end="3">(on</span> <span begin="3" end="4">me)</span></span></p></body></tt>`)
	if l.Lines[0].Text != "call (on me)" {
		t.Fatalf("%q", l.Lines[0].Text)
	}
	if got := sung(l, 0, 2*time.Second); got != "call (on" {
		t.Errorf("sung %q", got)
	}
}
