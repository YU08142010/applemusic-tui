package engine

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// chromedp's usual headless option also mutes the browser, which would make a
// music player silent.
func TestHeadlessLaunchIsNotMutedAndHasNoWindowPosition(t *testing.T) {
	ctx, cancels := launch(t.TempDir(), modeHeadless)
	defer func() { _ = quitBrowser(ctx, cancels) }()
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Skipf("no browser: %v", err)
	}
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(browserPID(ctx)) + "/cmdline")
	if err != nil {
		t.Fatal(err)
	}
	args := strings.FieldsFunc(string(raw), func(r rune) bool { return r == 0 || r == ' ' })
	if !slices.Contains(args, "--headless=new") {
		t.Errorf("not headless: %q", args)
	}
	for _, a := range args {
		if a == "--mute-audio" || strings.HasPrefix(a, "--window-position") {
			t.Errorf("unwanted flag %s", a)
		}
	}
}

// Nobody can type into a headless browser, so signing in needs a window; the
// window must then close cleanly for the session to reach the profile.
func TestSignInHeadlessOpensAWindowOnlyToLogIn(t *testing.T) {
	for _, test := range []struct {
		name     string
		signedIn []bool // what each successive browser reports
		want     []string
	}{
		{"session present", []bool{true}, []string{"open headless"}},
		{"login needed", []bool{false, true, true},
			[]string{"open headless", "close", "open visible", "quit", "open headless"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var log []string
			oldOpen, oldQuit := openBrowser, quitBrowser
			t.Cleanup(func() { openBrowser, quitBrowser = oldOpen, oldQuit })
			n := 0
			openBrowser = func(_ string, mode browserMode) (context.Context, []context.CancelFunc, error) {
				log = append(log, "open "+map[browserMode]string{modeHeadless: "headless", modeVisible: "visible", modeParked: "parked"}[mode])
				ctx := testPage(t)
				eval(t, ctx, fmt.Sprintf(`(() => { const mk = { isAuthorized: %t };
				  window.MusicKit = { getInstance: () => mk }; })()`, test.signedIn[n]), nil)
				n++
				return ctx, []context.CancelFunc{func() { log = append(log, "close") }}, nil
			}
			quitBrowser = func(context.Context, []context.CancelFunc) error {
				log = append(log, "quit")
				return nil
			}

			if _, _, err := signIn("dir", modeHeadless, func(string) {}, nil); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(log, test.want) {
				t.Fatalf("browsers = %q, want %q", log, test.want)
			}
		})
	}
}
