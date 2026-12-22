package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfigIsWrittenOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "amtui")
	t.Setenv("AMTUI_CONFIG_DIR", dir)
	writeDefaultConfig()
	cfg := loadConfig()
	if len(cfg) == 0 {
		t.Fatal("no config was written")
	}
	// the default is the one in use until a name is written in
	if name, ok := cfg["theme.name"]; ok {
		t.Errorf("the written config fixes the theme to %q", name)
	}

	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[playback]\nautoplay = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeDefaultConfig()
	if !configBool(loadConfig(), "playback.autoplay", false) {
		t.Error("an existing config was overwritten")
	}
}
