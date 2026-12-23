package main

// What was chosen from search results, shown while the search box is empty.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/YU08142010/applemusic-tui/engine"
)

const historyMax = 30

func historyFile() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "history")
}

// loadHistory returns the chosen results, newest first. A missing or broken
// file is an empty history.
func loadHistory() []engine.Track {
	b, err := os.ReadFile(historyFile())
	if err != nil {
		return nil
	}
	var list []engine.Track
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	return list
}

// remember puts t at the top of the history.
func remember(t engine.Track) {
	p := historyFile()
	if p == "" {
		return
	}
	list := slices.DeleteFunc(loadHistory(), func(o engine.Track) bool { return o.ID == t.ID && o.Kind == t.Kind })
	list = append([]engine.Track{t}, list...)
	b, err := json.Marshal(list[:min(len(list), historyMax)])
	if err != nil || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	_ = os.WriteFile(p, b, 0o600)
}
