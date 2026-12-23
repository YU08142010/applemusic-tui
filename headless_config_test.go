package main

import (
	"errors"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestConnectPassesTheHeadlessSetting(t *testing.T) {
	var got []bool
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	engineConnect = func(_, headless bool, _, _ string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
		got = append(got, headless)
		return nil, errors.New("stub")
	}
	for _, cfg := range []map[string]string{{}, {"browser.headless": "false"}} {
		m := model{cfg: cfg, statusCh: make(chan string, 1)}
		m.connectCmd()()
	}
	if len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("headless = %v, want [true false]", got)
	}
}
