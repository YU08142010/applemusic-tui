package textsafe

import (
	"reflect"
	"testing"
)

func TestStringDropsWhatATerminalWouldObey(t *testing.T) {
	for in, want := range map[string]string{
		"a\x1b]52;c;ZXZpbA==\x07b": "a]52;c;ZXZpbA==b",
		"x\u009b31my\x7f":          "x31my",
		"one\ttwo\r\nthree":        "one two\nthree",
		"夢 👨‍👩‍👧 مرحبا":            "夢 👨‍👩‍👧 مرحبا",
	} {
		if got := String(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	if got := Line(" a\nb\x1b "); got != " a b " {
		t.Errorf("%q", got)
	}
}

func TestAllReachesEveryString(t *testing.T) {
	type in struct{ A string }
	v := struct {
		S    string
		L    []in
		P    *in
		M    map[string]string
		N    int
		priv string
	}{"a\x1b", []in{{"b\x07"}}, &in{"c\x00"}, map[string]string{"k": "d\x1b"}, 1, "e\x1b"}
	All(&v)
	if v.S != "a" || v.L[0].A != "b" || v.P.A != "c" || !reflect.DeepEqual(v.M, map[string]string{"k": "d"}) || v.priv != "e\x1b" {
		t.Errorf("%+v %q", v, v.P.A)
	}
}
