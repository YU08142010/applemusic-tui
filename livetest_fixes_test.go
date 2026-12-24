package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestLyricsSayNothingWithNothingPlaying(t *testing.T) {
	m := model{w: 120, h: 35, phase: phaseReady, st: engine.State{}}
	if got := m.lyricsText(60, 10); strings.Contains(got, "no lyrics") {
		t.Errorf("claims a track has no lyrics with no track:\n%s", got)
	}
	m.st = demoState()
	if got := m.lyricsText(60, 10); !strings.Contains(got, "no lyrics for this track") {
		t.Errorf("a playing track without lyrics says so:\n%s", got)
	}
}

func TestCtrlUClearsWhatWasTyped(t *testing.T) {
	ctrlU := tea.KeyMsg{Type: tea.KeyCtrlU}

	m := model{w: 120, h: 35, phase: phaseReady, st: demoState(), searchOpen: true, sQuery: "drake views", sSel: 3}
	next, _ := press(m, ctrlU)
	if next.sQuery != "" || !next.sInput || next.sSel != 0 || !next.searchOpen {
		t.Errorf("search: query %q, input %v, sel %d, open %v", next.sQuery, next.sInput, next.sSel, next.searchOpen)
	}

	m = model{w: 120, h: 35, phase: phaseReady, st: demoState(), palette: &palette{query: "theme", sel: 2}}
	next, _ = press(m, ctrlU)
	if next.palette == nil || next.palette.query != "" || next.palette.sel != 0 {
		t.Errorf("palette: %+v", next.palette)
	}
}

func TestCtrlUClearsTheFilterAndTheNewName(t *testing.T) {
	ctrlU := tea.KeyMsg{Type: tea.KeyCtrlU}

	m := model{w: 120, h: 35, phase: phaseReady, st: demoState(), menu: &popupMenu{kind: menuName, name: "mix"}}
	next, _ := press(m, ctrlU)
	if next.menu == nil || next.menu.name != "" {
		t.Errorf("new playlist name: %+v", next.menu)
	}

	m = model{focus: focusQueue}
	m.lib.open, m.lib.level = true, levelOpen
	m.lib.find().on, m.lib.typing = true, true
	m.lib.setQuery("abc")
	next, took := m.updateFilter(ctrlU)
	if !took || next.filtered() == nil || next.filtered().query() != "" {
		t.Errorf("filter: took %v", took)
	}
}
