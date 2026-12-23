//go:build linux && integration

package engine

// The real browser over the pipe, on a profile of its own.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// browserProcesses are those started on this profile, and their children.
func browserProcesses(profile string) []int {
	parent := map[int]int{}
	ours := map[int]bool{}
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, _ := os.ReadFile("/proc/" + e.Name() + "/stat")
		if at := strings.LastIndexByte(string(stat), ')'); at > 0 {
			if f := strings.Fields(string(stat)[at+1:]); len(f) > 1 {
				parent[pid], _ = strconv.Atoi(f[1])
			}
		}
		cmd, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if strings.Contains(string(cmd), profile) {
			ours[pid] = true
		}
	}
	for range 5 {
		for pid, ppid := range parent {
			if ours[ppid] {
				ours[pid] = true
			}
		}
	}
	var out []int
	for pid := range ours {
		out = append(out, pid)
	}
	return out
}

// listening are the TCP sockets those processes wait on.
func listening(t *testing.T, pids []int) []string {
	t.Helper()
	inodes := map[string]string{}
	for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) > 9 && f[3] == "0A" {
				inodes["socket:["+f[9]+"]"] = f[1]
			}
		}
	}
	var out []string
	for _, pid := range pids {
		fds, _ := filepath.Glob("/proc/" + strconv.Itoa(pid) + "/fd/*")
		for _, fd := range fds {
			if to, err := os.Readlink(fd); err == nil && inodes[to] != "" {
				out = append(out, strconv.Itoa(pid)+" on "+inodes[to])
			}
		}
	}
	return out
}

func TestChromeOverThePipeListensNowhere(t *testing.T) {
	if chromePath() == "" {
		t.Skip("no Google Chrome")
	}
	profile := t.TempDir()
	ctx, cancels := launch(profile, modeHeadless)
	defer closeAll(cancels)
	var sum int
	var webdriver bool
	var big string
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank"), chromedp.Evaluate(`1+1`, &sum),
		chromedp.Evaluate(`navigator.webdriver`, &webdriver),
		chromedp.Evaluate(`'x'.repeat(8<<20)`, &big)); err != nil {
		t.Fatal(err)
	}
	if sum != 2 || len(big) != 8<<20 {
		t.Fatalf("answered %d and %d bytes", sum, len(big))
	}
	t.Log("navigator.webdriver:", webdriver)
	pid := browserPID(ctx)
	pids := browserProcesses(profile)
	if pid == 0 || len(pids) < 2 {
		t.Fatalf("browser pid %d, processes %v", pid, pids)
	}
	if on := listening(t, pids); len(on) > 0 {
		t.Errorf("the browser is listening: %v", on)
	}
	if _, err := os.Stat(filepath.Join(profile, "DevToolsActivePort")); err == nil {
		t.Error("a DevTools port is announced")
	}

	// closed gracefully, it has exited by the time this returns
	if err := quitBrowser(ctx, cancels); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/proc/" + strconv.Itoa(pid)); err == nil {
		t.Error("the browser is still there after quitting")
	}
}

// Killed, or left by amtui, it goes: nothing keeps playing on its own.
func TestChromeGoesWithItsConnection(t *testing.T) {
	if chromePath() == "" {
		t.Skip("no Google Chrome")
	}
	profile := t.TempDir()
	ctx, cancels := launch(profile, modeHeadless)
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Fatal(err)
	}
	closeAll(cancels)
	for i := 0; len(browserProcesses(profile)) > 0; i++ {
		if i > 100 {
			t.Fatalf("still running: %v", browserProcesses(profile))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Signing in lasts only if a browser closed gracefully has written its cookies
// by the time amtui goes on.
func TestChromeKeepsCookiesOverAQuit(t *testing.T) {
	if chromePath() == "" {
		t.Skip("no Google Chrome")
	}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	}))
	defer site.Close()
	profile := t.TempDir()
	var got string
	for i, js := range []string{`document.cookie = 'kept=yes; max-age=3600'`, `document.cookie`} {
		ctx, cancels := launch(profile, modeHeadless)
		if err := chromedp.Run(ctx, chromedp.Navigate(site.URL), chromedp.Evaluate(js, &got)); err != nil {
			t.Fatal(i, err)
		}
		if err := quitBrowser(ctx, cancels); err != nil {
			t.Fatal(i, err)
		}
	}
	if got != "kept=yes" {
		t.Errorf("cookies %q", got)
	}
}

// With amtui gone the pipes close, and that alone ends the browser.
func TestChromeGoesWhenThePipesClose(t *testing.T) {
	if chromePath() == "" {
		t.Skip("no Google Chrome")
	}
	ctx, cancels := launch(t.TempDir(), modeHeadless)
	defer closeAll(cancels)
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Fatal(err)
	}
	p := browserOf(ctx)
	p.quit.Store(true)
	p.bridge.Close()
	wctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := p.closed(wctx); err != nil {
		t.Fatal("still running:", err)
	}
}
