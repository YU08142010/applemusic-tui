package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// onPath is a PATH holding only these programs.
func onPath(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	old := chromeFiles
	chromeFiles = nil
	t.Cleanup(func() { chromeFiles = old })
	return dir
}

func TestGoogleChromeComesFirst(t *testing.T) {
	dir := onPath(t, "chromium", "google-chrome-stable")
	if got := browserPath(); got != filepath.Join(dir, "google-chrome-stable") {
		t.Fatalf("%q", got)
	}
}

func TestOtherBrowserOnlyWhenAllowed(t *testing.T) {
	dir := onPath(t, "brave")
	t.Cleanup(func() { RequireChrome = false })

	RequireChrome = true
	home := t.TempDir()
	t.Setenv("HOME", home)
	_, err := Connect(false, true, "", "", func(string) {}, nil)
	if err == nil || !strings.Contains(err.Error(), "Google Chrome is required") || !strings.Contains(err.Error(), "require_chrome") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
		t.Error("the profile was touched")
	}

	RequireChrome = false
	if err := browserMissing(); err != nil {
		t.Fatal(err)
	}
	if got := browserPath(); got != filepath.Join(dir, "brave") {
		t.Fatalf("%q", got)
	}
}
