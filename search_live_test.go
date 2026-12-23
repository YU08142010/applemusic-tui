package main

import (
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func liveSearch(t *testing.T) model {
	t.Helper()
	m := featModel(t)
	m.searchOpen, m.sInput = true, true
	return m
}

var hothouse = []engine.Track{{ID: "9", Kind: "artist", Title: "Hothouse"}}

func TestResultsComeWhileTyping(t *testing.T) {
	m, cmd := keys(t, liveSearch(t), "h", "o")
	if cmd == nil || !m.sBusy || len(m.curList()) != 0 {
		t.Fatal("no wait started")
	}
	early := m.sSeq
	m, _ = keys(t, m, "t")
	// only the pause after the last letter asks
	if _, c := m.Update(searchTickMsg{early}); c != nil {
		t.Error("asked in the middle of typing")
	}
	next, c := m.Update(searchTickMsg{m.sSeq})
	if m = next.(model); c == nil {
		t.Fatal("did not ask")
	}
	m = feed(m, searchMsg{seq: early, res: hothouse})
	if len(m.curList()) != 0 {
		t.Error("a stale answer was shown")
	}
	m = feed(m, searchMsg{seq: m.sSeq, res: hothouse})
	if len(m.curList()) != 1 || !m.sInput {
		t.Fatalf("results %d, typing %v", len(m.curList()), m.sInput)
	}
	// typing on: what is there belongs to other words
	m, _ = keys(t, m, "x")
	if len(m.curList()) != 0 {
		t.Error("old results can still be chosen")
	}
}

func TestScriptsAndSpacesSearchAlike(t *testing.T) {
	for _, q := range []string{"Кино", "米津玄師", "a b"} {
		var letters []string
		for _, r := range q {
			letters = append(letters, string(r))
		}
		m, cmd := keys(t, liveSearch(t), letters...)
		if m.sQuery != q || cmd == nil || !m.sBusy {
			t.Errorf("%q: %q", q, m.sQuery)
		}
	}
}

func TestEnterAndDownGoIntoTheResults(t *testing.T) {
	m, _ := keys(t, liveSearch(t), "h")
	// enter does not wait for the pause, and moves over when they are here
	m, cmd := keys(t, m, "enter")
	if cmd == nil || !m.sInput {
		t.Fatal("enter did not ask at once")
	}
	if _, c := m.Update(searchTickMsg{m.sSeq}); c != nil {
		t.Error("asked twice")
	}
	m = feed(m, searchMsg{seq: m.sSeq, res: hothouse})
	if m.sInput || m.sSel != 0 {
		t.Fatal("not in the results")
	}
	m, _ = keys(t, liveSearch(t), "h")
	m = feed(m, searchMsg{seq: m.sSeq, res: hothouse})
	for _, k := range []string{"enter", "down"} {
		if got, _ := keys(t, m, k); got.sInput || got.sSel != 0 || !got.searchOpen {
			t.Errorf("%s: input %v", k, got.sInput)
		}
	}
}

func TestAnEmptiedBoxDropsTheAnswer(t *testing.T) {
	m, _ := keys(t, liveSearch(t), "h")
	seq := m.sSeq
	m, _ = keys(t, m, "backspace")
	if m.sBusy {
		t.Error("still searching for nothing")
	}
	if _, c := m.Update(searchTickMsg{seq}); c != nil {
		t.Error("asked for nothing")
	}
}
