package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestTheEqualizerStandsOverEitherTab(t *testing.T) {
	m := libModel(t, 160, 48)
	before := ansi.Strip(m.View())
	m, _ = typeKeys(t, m, "Q")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "EQUALIZER") || !strings.Contains(view, "PLAYLISTS") || strings.Contains(view, "LYRICS") {
		t.Fatalf("on the Library tab:\n%s", view)
	}
	if m, _ = typeKeys(t, m, "Q"); ansi.Strip(m.View()) != before {
		t.Error("closing it did not leave the screen as it was")
	}
	p := mouseModel(160, 48, 5)
	p.eqOpen = true
	view = ansi.Strip(p.View())
	for _, want := range []string{"EQUALIZER", "QUEUE", "VISUALIZER"} {
		if !strings.Contains(view, want) {
			t.Errorf("no %s behind or in the popup", want)
		}
	}
}

func TestTheEqualizerTakesTheKeysButNotPlayback(t *testing.T) {
	m := libModel(t, 160, 48)
	m.eng = &engine.Engine{}
	m, _ = typeKeys(t, m, "Q")
	got, cmd := typeKeys(t, m, "j", "right", "tab", "/", "g", "A")
	if !got.eqOpen || !got.lib.open || got.searchOpen || got.lib.sec != m.lib.sec || got.focus != m.focus || got.eqSel != 1 || cmd != nil {
		t.Errorf("eq=%v lib=%v search=%v sec=%d focus=%d band=%d", got.eqOpen, got.lib.open, got.searchOpen, got.lib.sec, got.focus, got.eqSel)
	}
	for _, k := range []string{" ", "n", "p", "s"} {
		if _, cmd := typeKeys(t, m, k); cmd == nil {
			t.Errorf("%q did nothing while the equalizer is open", k)
		}
	}
}

func TestAClickOutsideClosesTheEqualizer(t *testing.T) {
	m := eqModel(t)
	got := click(m, 2, m.h/2)
	if got.eqOpen || got.selIdx != m.selIdx || got.loading != "" {
		t.Errorf("open=%v loading=%q", got.eqOpen, got.loading)
	}
}

func TestTheEqualizerFitsTheSmallestTerminal(t *testing.T) {
	m := mouseModel(70, 22, 5)
	m.eqOpen = true
	left, top := dialogOrigin(m.w, m.h, m.eqBox())
	if left < 0 || top < 0 {
		t.Fatalf("origin %d,%d", left, top)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "16k") || len(strings.Split(view, "\n")) != 22 {
		t.Errorf("does not fit:\n%s", view)
	}
}
