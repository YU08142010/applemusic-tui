package engine

import "os"

// browserPath returns an explicit browser binary to pass chromedp, or "" to
// leave chromedp's own lookup in charge.
func browserPath() string {
	return os.Getenv("AMTUI_CHROME")
}
