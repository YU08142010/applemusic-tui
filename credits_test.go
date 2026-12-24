package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestLongCreditsWrap(t *testing.T) {
	s := &panelSlot{credits: []engine.CreditGroup{{
		Title: "PRODUCTION AND ENGINEERING CREDITS",
		People: []engine.Credit{{
			Name:  "とても長い名前の演奏者とても長い名前の演奏者",
			Roles: []string{"Vocals", "Songwriter", "Producer", "Mixing Engineer", "Programming"},
		}},
	}}}
	const w = 22
	var all strings.Builder
	for _, l := range (model{}).textLines("credits", s, w) {
		plain := ansi.Strip(l)
		if ansi.StringWidth(plain) > w-1 {
			t.Errorf("too wide: %q", plain)
		}
		if strings.Contains(plain, "…") {
			t.Errorf("cut: %q", plain)
		}
		all.WriteString(strings.ReplaceAll(plain, " ", ""))
	}
	want := "PRODUCTIONANDENGINEERINGCREDITS" + "とても長い名前の演奏者とても長い名前の演奏者" +
		"Vocals,Songwriter,Producer,MixingEngineer,Programming"
	if all.String() != want {
		t.Errorf("got %q\nwant %q", all.String(), want)
	}
}
