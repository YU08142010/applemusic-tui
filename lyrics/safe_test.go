package lyrics

import (
	"strings"
	"testing"
)

func TestLyricsCarryNoControlCharacters(t *testing.T) {
	for name, l := range map[string]Lyrics{
		"lrc":   ParseLRC("[00:01.00] a\x1b]52;c;x\x07"),
		"plain": plain("a\x1b[2J"),
		"ttml":  ParseTTML("<tt><p begin=\"1s\">a\u009b2J</p></tt>"),
	} {
		if len(l.Lines) != 1 || strings.ContainsAny(l.Lines[0].Text, "\x1b\x07\u009b") {
			t.Errorf("%s: %q", name, l.Lines)
		}
	}
}
