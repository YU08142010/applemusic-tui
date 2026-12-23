package engine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	leakEmail    = "zzmail-7f3a91@example.test"
	leakPassword = "zzpass-9c1b44Qx!"
)

// filesHolding lists the files under dir with needle in them, as bytes or as
// the two-byte characters Chromium often stores.
func filesHolding(t *testing.T, dir, needle string) (found []string) {
	t.Helper()
	wide := new(bytes.Buffer)
	_ = binary.Write(wide, binary.LittleEndian, utf16.Encode([]rune(needle)))
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err == nil && (bytes.Contains(b, []byte(needle)) || bytes.Contains(b, wide.Bytes())) {
			rel, _ := filepath.Rel(dir, path)
			found = append(found, rel)
		}
		return nil
	})
	return found
}

// Whatever is typed into a sign-in form, by amtui or by hand in the window, the
// player's browser must not keep it: no saved password, no remembered field.
func TestBrowserKeepsNothingTypedIntoAForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.Method == http.MethodPost {
			fmt.Fprint(w, `<!DOCTYPE html><p>welcome</p>`)
			return
		}
		fmt.Fprint(w, `<!DOCTYPE html><form method="post" action="/in">
		  <input id="email" name="email" type="text" autocomplete="username">
		  <input id="password" name="password" type="password" autocomplete="current-password">
		  <button>Sign In</button></form>`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	// twice: Chromium writes some of what it remembers only on a later run
	for run := 0; run < 2; run++ {
		if err := keepNothing(dir); err != nil {
			t.Fatal(err)
		}
		ctx, cancels := launch(dir, modeHeadless)
		if err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
			t.Skipf("no browser: %v", err)
		}
		if err := chromedp.Run(ctx,
			chromedp.Click("#email"), chromedp.KeyEvent(leakEmail),
			chromedp.Click("#password"), chromedp.KeyEvent(leakPassword),
			chromedp.KeyEvent(kb.Enter),
			chromedp.WaitVisible("p"),
			chromedp.Sleep(3*time.Second),
			chromedp.Navigate("about:blank"),
		); err != nil {
			t.Fatal(err)
		}
		if err := quitBrowser(ctx, cancels); err != nil {
			t.Fatal(err)
		}
	}
	for name, needle := range map[string]string{"email": leakEmail, "password": leakPassword} {
		if found := filesHolding(t, dir, needle); len(found) > 0 {
			t.Errorf("the %s is kept in %q", name, found)
		}
	}
}
