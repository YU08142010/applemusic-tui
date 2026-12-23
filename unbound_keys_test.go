package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestKeysLeftToTheCommands(t *testing.T) {
	m := boundModel(t, "")
	for _, k := range []string{"u", "O", "Q", "R", "T", "V", "[", "]"} {
		if got := m.keys.pressed(k); got != "" {
			t.Errorf("%s still does %q", k, got)
		}
	}
	for _, name := range []string{"account", "output", "equalizer", "reload", "translation", "video_size", "lyrics_earlier", "lyrics_later"} {
		if got := m.keys.of(name); len(got) != 0 {
			t.Errorf("%s is bound to %q", name, got)
		}
	}
	if m = hit(t, m, "Q"); m.eqOpen {
		t.Error("Q opens the equalizer")
	}
	if m = runNamed(t, m, "Equalizer"); !m.eqOpen {
		t.Error("the palette does not")
	}
	if m = hit(t, m, "esc"); m.eqOpen {
		t.Error("esc does not close it")
	}
	m.helpOpen = true
	help := ansi.Strip(m.helpView())
	for _, gone := range []string{"output", "account", "reload", "timing", "equalizer"} {
		if strings.Contains(help, gone) {
			t.Errorf("help still lists %s", gone)
		}
	}
}

func TestLeftOutKeysCanBeBound(t *testing.T) {
	m := boundModel(t, "[keys]\nequalizer = \"Q\"\nreload = \"R\"\n")
	if m = hit(t, m, "Q"); !m.eqOpen {
		t.Fatal("Q bound again does not open it")
	}
	if m = hit(t, m, "Q"); m.eqOpen {
		t.Error("nor close it")
	}
	if !slices.Equal(m.keys.of("reload"), []string{"R"}) {
		t.Errorf("reload: %q", m.keys.of("reload"))
	}
}

func TestTabSwitchAndArrowsByLetter(t *testing.T) {
	m := boundModel(t, "")
	if m = hit(t, m, "g"); !m.lib.open {
		t.Fatal("g opens the library")
	}
	if m = hit(t, m, "g"); m.lib.open {
		t.Fatal("g goes back to the player")
	}
	for _, k := range []string{"1", "2", "l", "h"} {
		if m = hit(t, m, k); m.lib.open {
			t.Fatalf("%s switches", k)
		}
	}
	m.focus = focusPlayer
	before := m.st.Pos
	if m = hit(t, m, "h"); m.st.Pos >= before {
		t.Error("h does not seek back")
	}
	back := m.st.Pos
	if m = hit(t, m, "l"); m.st.Pos <= back {
		t.Error("l does not seek forward")
	}
	m.focus = focusQueue
	m.eqOpen = true
	if m = hit(t, m, "l"); m.eqSel != 1 {
		t.Error("l does not move the band")
	}
	if m = hit(t, m, "h"); m.eqSel != 0 {
		t.Error("h does not move it back")
	}
	m.eqOpen = false
	m.quitOpen, m.quitSel = true, quitYes
	if m = hit(t, m, "l"); m.quitSel == quitYes {
		t.Error("l does not move in a dialog")
	}
	if m = hit(t, m, "h"); m.quitSel != quitYes {
		t.Error("h does not move back")
	}
}

// allBound is a keymap with every action on a key, the ones left to ":" too.
func allBound() *keymap {
	cfg := map[string]string{}
	for _, a := range keyActions {
		if a.unbound {
			cfg[keySection+a.name] = a.key
		}
	}
	return newKeymap(cfg)
}
