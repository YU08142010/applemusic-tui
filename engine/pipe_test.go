package engine

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

// fakeChrome is the far end of the two pipes.
type fakeChrome struct {
	in  *bufio.Reader // what amtui sent
	out io.WriteCloser
}

func testBridge(t *testing.T) (*bridge, fakeChrome) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	b, err := newBridge(inW, outR)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close(); inR.Close(); outW.Close() })
	return b, fakeChrome{bufio.NewReader(inR), outW}
}

func dial(t *testing.T, url string) (net.Conn, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	c, _, _, err := ws.Dial(ctx, url)
	if c != nil {
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(20 * time.Second))
	}
	return c, err
}

func TestBridgeAddressIsSecret(t *testing.T) {
	a, _ := testBridge(t)
	b, _ := testBridge(t)
	host, token, ok := strings.Cut(strings.TrimPrefix(a.URL, "ws://"), "/")
	if !ok || !strings.HasPrefix(host, "127.0.0.1:") || len(token) != 64 {
		t.Fatalf("address %q", a.URL)
	}
	if strings.HasSuffix(b.URL, token) {
		t.Error("the same token twice")
	}
}

func TestBridgeRefusesStrangers(t *testing.T) {
	b, chrome := testBridge(t)
	base := b.URL[:strings.LastIndex(b.URL, "/")]
	for _, url := range []string{base + "/", base + "/devtools/browser", base + "/" + strings.Repeat("0", 64), b.URL + "x"} {
		if _, err := dial(t, url); err == nil || !strings.Contains(err.Error(), "404") {
			t.Errorf("%s: %v", url, err)
		}
	}
	// a web page always says where it comes from
	req, _ := http.NewRequest("GET", "http"+strings.TrimPrefix(b.URL, "ws"), nil)
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("with an Origin: %d", res.StatusCode)
	}

	// none of which used up the one connection
	c, err := dial(t, b.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dial(t, b.URL); err == nil {
		t.Error("a second connection was taken")
	}
	go wsutil.WriteClientText(c, []byte("still the first"))
	if got, err := chrome.in.ReadString(0); err != nil || got != "still the first\x00" {
		t.Errorf("%q %v", got, err)
	}
}

func TestBridgeCarriesMessagesBothWays(t *testing.T) {
	b, chrome := testBridge(t)
	c, err := dial(t, b.URL)
	if err != nil {
		t.Fatal(err)
	}
	// one message in three frames arrives as one
	big := strings.Repeat("a", 3<<20)
	go func() {
		for i, f := range []ws.Frame{
			ws.NewFrame(ws.OpText, false, []byte(big)),
			ws.NewFrame(ws.OpContinuation, false, []byte(big)),
			ws.NewFrame(ws.OpContinuation, true, []byte("end")),
		} {
			if err := ws.WriteFrame(c, ws.MaskFrameInPlace(ws.Frame{Header: f.Header, Payload: append([]byte(nil), f.Payload...)})); err != nil {
				t.Errorf("frame %d: %v", i, err)
			}
		}
		wsutil.WriteClientText(c, []byte("next"))
	}()
	for _, want := range []string{big + big + "end", "next"} {
		got, err := chrome.in.ReadString(0)
		if err != nil || got != want+"\x00" {
			t.Fatalf("got %d bytes, %v; want %d", len(got), err, len(want)+1)
		}
	}
	// and several of Chrome's in one write come out apart
	huge := strings.Repeat("b", 8<<20)
	go io.WriteString(chrome.out, "one\x00"+huge+"\x00")
	for _, want := range []string{"one", huge} {
		got, err := wsutil.ReadServerText(c)
		if err != nil || string(got) != want {
			t.Fatalf("got %d bytes, %v; want %d", len(got), err, len(want))
		}
	}
	// Chrome going away is the connection going away
	chrome.out.Close()
	if _, err := wsutil.ReadServerText(c); err == nil {
		t.Error("still connected")
	}
}

func TestBrowserThatDiesSaysWhy(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "google-chrome"), []byte("#!/bin/sh\necho no display here >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	ctx, cancels := launch(t.TempDir(), modeHeadless)
	defer closeAll(cancels)
	done := make(chan error, 1)
	go func() { done <- chromedp.Run(ctx) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "no display here") {
			t.Fatalf("%v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("still waiting for a browser that is gone")
	}
}

// The browser is started with the pipe, and with nothing that opens a port.
func TestBrowserIsStartedWithoutAPort(t *testing.T) {
	bin := t.TempDir()
	args := filepath.Join(bin, "args")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >" + args + "\n[ -p /proc/self/fd/3 ] && [ -p /proc/self/fd/4 ] && echo pipes-ok >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "google-chrome"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	profile := t.TempDir()
	ctx, cancels := launch(profile, modeHeadless)
	defer closeAll(cancels)
	err := chromedp.Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "pipes-ok") {
		t.Fatalf("fd 3 and 4 are not pipes: %v", err)
	}
	b, _ := os.ReadFile(args)
	got := "\n" + string(b)
	for _, want := range []string{"--remote-debugging-pipe", "--user-data-dir=" + profile, "--headless=new",
		"--autoplay-policy=no-user-gesture-required", "--no-first-run", "--no-default-browser-check",
		"--disable-breakpad", "--disable-crash-reporter"} {
		if !strings.Contains(got, "\n"+want+"\n") {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(got, "remote-debugging-port") {
		t.Error("a port is asked for")
	}
}
