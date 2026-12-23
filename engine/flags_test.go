package engine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Chrome heeds one --disable-features only, so the one amtui passes carries
// those of the user's flags file too.
func TestDisabledFeaturesKeepTheUsers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	const own = "--disable-features=A,B"
	if got := disableFeatures("/usr/bin/google-chrome-stable", "A", "B"); got != own {
		t.Fatalf("no file: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "chrome-flags.conf"), []byte(
		"# --disable-features=Comment\n"+
			"--enable-features=Enabled\n"+
			"--ozone-platform=wayland --disable-features=C,B\n"+
			"  # --disable-features=Indented\n"+
			"--disable-features=\"D,E\"  # --disable-features=Trailing\n"+
			"'--disable-features=F'\n"), 0o600)
	if got := disableFeatures("/usr/bin/google-chrome-stable", "A", "B"); got != own+",C,D,E,F" {
		t.Fatalf("chrome: %q", got)
	}
	// Chromium reads a file of its own
	if got := disableFeatures("/usr/bin/chromium", "A", "B"); got != own {
		t.Fatalf("chromium without a file: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "chromium-flags.conf"), []byte("--disable-features=G\n"), 0o600)
	if got := disableFeatures("/usr/bin/chromium", "A", "B"); got != own+",G" {
		t.Fatalf("chromium: %q", got)
	}
}

// amtui answers MPRIS itself: its browser does not show up as a second player.
func TestTheBrowserIsNoSecondPlayer(t *testing.T) {
	if !slices.Contains(browserFeaturesOff, "HardwareMediaKeyHandling") {
		t.Errorf("features off: %q", browserFeaturesOff)
	}
}
