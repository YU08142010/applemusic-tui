package main

import (
	"strings"
	"testing"
	"time"
)

func TestTheShuffleButtonShowsThePlayersShuffle(t *testing.T) {
	m := onAlbum(t)
	if strings.Contains(rightText(m), "●") {
		t.Fatal("marked while shuffle is off")
	}
	m, _ = typeKeys(t, m, "s")
	if !m.st.Shuffle || !strings.Contains(rightText(m), "⇄ Shuffle ● ]") {
		t.Fatalf("s: shuffle %v\n%s", m.st.Shuffle, rightText(m))
	}
}

func TestOnlyTheButtonsChangeShuffle(t *testing.T) {
	for _, c := range []struct {
		name  string
		keys  []string
		was   bool
		after bool
	}{
		{"a song keeps it on", []string{"j", "enter"}, true, true},
		{"a song keeps it off", []string{"j", "enter"}, false, false},
		{"Play turns it off", []string{"enter"}, true, false},
		{"Shuffle turns it on", []string{"right", "enter"}, false, true},
	} {
		m := onAlbum(t)
		m.st.Shuffle = c.was
		m, cmd := typeKeys(t, m, c.keys...)
		if cmd == nil || m.st.Shuffle != c.after {
			t.Errorf("%s: cmd %v, shuffle %v", c.name, cmd != nil, m.st.Shuffle)
		}
	}
}

func TestPreviousRestartsThenGoesBack(t *testing.T) {
	m := skipModel()
	m.st.QueuePos, m.st.Now, m.st.Pos = 1, m.st.Queue[1], 30*time.Second
	m, cmd := typeKeys(t, m, "p")
	if cmd == nil || m.st.Now.ID != "b" || m.st.Pos != 0 || !m.seeking {
		t.Fatalf("first p: %s at %v", m.st.Now.ID, m.st.Pos)
	}
	m, _ = typeKeys(t, m, "p")
	if m.st.Now.ID != "a" || m.st.QueuePos != 0 {
		t.Fatalf("second p: %s", m.st.Now.ID)
	}
	m = skipModel()
	m.st.QueuePos, m.st.Now, m.st.Pos = 1, m.st.Queue[1], 2*time.Second
	if m, _ = typeKeys(t, m, "p"); m.st.Now.ID != "a" {
		t.Errorf("p at the start of a song: %s", m.st.Now.ID)
	}
}
