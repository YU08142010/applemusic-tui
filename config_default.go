package main

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed docs/config.example.toml
var defaultConfig []byte

// writeDefaultConfig puts the example config in place if there is none, so
// there is a file to edit. It is best-effort, and never overwrites.
func writeDefaultConfig() {
	d := configDir()
	if d == "" || os.MkdirAll(d, 0o755) != nil {
		return
	}
	// 0600: the Last.fm secret goes in this file.
	f, err := os.OpenFile(filepath.Join(d, "config.toml"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(defaultConfig)
}
