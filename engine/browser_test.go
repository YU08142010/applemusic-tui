package engine

import "testing"

func TestBrowserPathPrefersAMTUIChromeOverride(t *testing.T) {
	t.Setenv("AMTUI_CHROME", "/opt/custom/chrome")
	if got := browserPath(); got != "/opt/custom/chrome" {
		t.Fatalf("browserPath() = %q, want AMTUI_CHROME override", got)
	}
}
