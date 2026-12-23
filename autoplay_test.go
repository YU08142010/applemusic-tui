package main

import (
	"errors"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

// Both the first connect and a reconnect have to carry the configured value.
func TestConnectPassesTheAutoplaySetting(t *testing.T) {
	var got []bool
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	engineConnect = func(autoplay, _ bool, _, _ string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
		got = append(got, autoplay)
		return nil, errors.New("stub")
	}

	for _, cfg := range []map[string]string{
		{},
		{"playback.autoplay": "true"},
	} {
		m := model{cfg: cfg, statusCh: make(chan string, 1)}
		m.connectCmd()()
		m.reconnectCmd(nil)()
	}

	want := []bool{false, false, true, true}
	if len(got) != len(want) {
		t.Fatalf("connects = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("connects = %v, want %v", got, want)
		}
	}
}
