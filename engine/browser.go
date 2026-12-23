package engine

import (
	"errors"
	"os/exec"
)

// RequireChrome refuses to start without Google Chrome: other builds of
// Chromium often lack Widevine, and then Apple plays only previews.
var RequireChrome bool

// Google Chrome by name, and where its packages put it.
var (
	chromeNames = []string{"google-chrome", "google-chrome-stable", "google-chrome-beta", "google-chrome-unstable"}
	chromeFiles = []string{"/opt/google/chrome/chrome"}
)

// Other browsers built on Chromium, used when Chrome is not required.
var otherBrowsers = []string{
	"chromium", "chromium-browser", "brave", "brave-browser",
	"microsoft-edge", "microsoft-edge-stable", "vivaldi", "vivaldi-stable", "/snap/bin/chromium",
}

func findBrowser(names []string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func chromePath() string {
	if p := findBrowser(chromeNames); p != "" {
		return p
	}
	return findBrowser(chromeFiles)
}

// browserMissing says why there is no browser to start.
func browserMissing() error {
	if RequireChrome && chromePath() == "" {
		return errors.New("Google Chrome is required, or set require_chrome = false under [browser]")
	}
	return nil
}

// browserPath returns the browser binary to pass chromedp, or "" to leave
// chromedp's own lookup in charge.
func browserPath() string {
	if p := chromePath(); p != "" {
		return p
	}
	return findBrowser(otherBrowsers)
}
