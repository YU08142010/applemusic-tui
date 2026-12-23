package engine

// amtui and its browser talk over two pipes that only they hold: Chrome opens no
// port for the DevTools protocol, which has no password of its own. chromedp
// speaks only WebSocket, so a bridge inside amtui stands between the two, on an
// address with a secret in it, and takes one connection, chromedp's.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

type bridge struct {
	URL string

	server *http.Server
	path   []byte
	taken  atomic.Bool

	mu   sync.Mutex
	conn net.Conn

	toChrome   io.WriteCloser
	fromChrome io.ReadCloser
}

// newBridge waits for the one client of the pipes. On the pipes each message ends
// with a NUL byte.
func newBridge(toChrome io.WriteCloser, fromChrome io.ReadCloser) (*bridge, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := &bridge{path: []byte("/" + hex.EncodeToString(token[:])), toChrome: toChrome, fromChrome: fromChrome}
	b.URL = "ws://" + l.Addr().String() + string(b.path)
	b.server = &http.Server{Handler: b, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = b.server.Serve(l) }()
	return b, nil
}

func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// no browser page leaves Origin out
	if subtle.ConstantTimeCompare([]byte(r.URL.Path), b.path) != 1 || r.Header.Get("Origin") != "" ||
		!b.taken.CompareAndSwap(false, true) {
		http.NotFound(w, r)
		return
	}
	conn, _, _, err := ws.UpgradeHTTP(r, w)
	if err != nil {
		b.taken.Store(false)
		return
	}
	_ = conn.SetDeadline(time.Time{})
	b.mu.Lock()
	b.conn = conn
	b.mu.Unlock()
	_ = b.server.Close() // nothing more to listen for; the connection stays
	go b.carry(conn)
}

func (b *bridge) carry(conn net.Conn) {
	defer conn.Close()
	// Chrome is read only once the client has spoken: chromedp cannot take a
	// message that comes with the answer to its handshake.
	spoken := sync.OnceFunc(func() {
		go func() {
			defer conn.Close()
			r := bufio.NewReaderSize(b.fromChrome, 64<<10)
			for {
				msg, err := r.ReadBytes(0)
				if err != nil || wsutil.WriteServerText(conn, msg[:len(msg)-1]) != nil {
					return
				}
			}
		}()
	})
	for {
		msg, err := wsutil.ReadClientText(conn)
		if err != nil {
			return
		}
		if _, err := b.toChrome.Write(append(msg, 0)); err != nil {
			return
		}
		spoken()
	}
}

// Close ends the connection and the pipes, on which Chrome exits.
func (b *bridge) Close() {
	_ = b.server.Close()
	b.mu.Lock()
	if b.conn != nil {
		_ = b.conn.Close()
	}
	b.mu.Unlock()
	_ = b.toChrome.Close()
	_ = b.fromChrome.Close()
}

// tail keeps the end of what a browser that failed had to say.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if n := len(t.b) - 2048; n > 0 {
		t.b = slices.Delete(t.b, 0, n)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.b))
}

// pipeBrowser is the allocator of one browser, run by amtui itself.
type pipeBrowser struct {
	path string
	args []string
	env  []string

	mu      sync.Mutex
	cmd     *exec.Cmd
	exited  chan struct{}
	bridge  *bridge
	stopped bool
	quit    atomic.Bool // asked to close: the connection is expected to go

	lost func() // the connection is gone: nothing asked of it can be answered
}

// start runs Chrome with the pipes as its descriptors 3 and 4.
func (p *pipeBrowser) start(out io.Writer) (toChrome, fromChrome *os.File, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		return nil, nil, context.Canceled
	}
	if p.path == "" {
		return nil, nil, exec.ErrNotFound
	}
	hears, says, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	answers, answering, err := os.Pipe()
	if err != nil {
		hears.Close()
		says.Close()
		return nil, nil, err
	}
	cmd := exec.Command(p.path, p.args...)
	cmd.Env = append(os.Environ(), p.env...)
	cmd.ExtraFiles = []*os.File{hears, answering}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second // the launcher's helpers hold its output
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}

	started, exited := make(chan error, 1), make(chan struct{})
	go func() {
		// Pdeathsig goes off when the thread that started the process ends, so
		// that thread is kept until the process has ended.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := cmd.Start()
		started <- err
		if err == nil {
			_ = cmd.Wait()
		}
		close(exited)
	}()
	err = <-started
	hears.Close()
	answering.Close()
	if err != nil {
		says.Close()
		answers.Close()
		return nil, nil, err
	}
	p.cmd, p.exited = cmd, exited
	return says, answers, nil
}

// Allocate is chromedp.Allocator: ExecAllocator without the port.
func (p *pipeBrowser) Allocate(ctx context.Context, opts ...chromedp.BrowserOption) (*chromedp.Browser, error) {
	out := &tail{}
	toChrome, fromChrome, err := p.start(out)
	if err != nil {
		return nil, fmt.Errorf("starting the browser: %w", err)
	}
	fail := func(err error) (*chromedp.Browser, error) {
		toChrome.Close()
		fromChrome.Close()
		p.stop() // waits for the last of its output
		if said := out.String(); said != "" {
			err = errors.New("the browser did not start:\n" + said)
		}
		return nil, err
	}
	if err := greet(ctx, toChrome, fromChrome); err != nil {
		return fail(err)
	}
	b, err := newBridge(toChrome, fromChrome)
	if err != nil {
		return fail(err)
	}
	p.mu.Lock()
	p.bridge = b
	p.mu.Unlock()

	browser, err := chromedp.NewBrowser(ctx, b.URL, opts...)
	if err != nil {
		return fail(err)
	}
	go func() {
		<-browser.LostConnection
		if !p.quit.Load() {
			p.lost()
		}
	}()
	return browser, nil
}

// greet waits for the browser to answer: one that cannot start never does. It is
// asked on the pipes, before chromedp has them.
func greet(ctx context.Context, toChrome io.Writer, fromChrome *os.File) error {
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := fromChrome.SetReadDeadline(deadline); err != nil {
		return err
	}
	// an id chromedp, which counts up from 1, never gets an answer mixed up with
	if _, err := io.WriteString(toChrome, `{"id":-1,"method":"Browser.getVersion"}`+"\x00"); err != nil {
		return err
	}
	// byte by byte: nothing after the answer may be taken from the bridge
	var c [1]byte
	var msg []byte
	for {
		if _, err := fromChrome.Read(c[:]); err != nil {
			return err
		}
		if c[0] != 0 {
			msg = append(msg, c[0])
			continue
		}
		if bytes.Contains(msg, []byte(`"id":-1`)) {
			return fromChrome.SetReadDeadline(time.Time{})
		}
		msg = msg[:0]
	}
}

// Wait is chromedp.Allocator.
func (p *pipeBrowser) Wait() {
	p.mu.Lock()
	exited := p.exited
	p.mu.Unlock()
	if exited != nil {
		<-exited
	}
}

// closed waits for a browser that was asked to close, and is whether it ended
// as one that has written everything out.
func (p *pipeBrowser) closed(ctx context.Context) (bool, error) {
	p.mu.Lock()
	cmd, exited := p.cmd, p.exited
	p.mu.Unlock()
	if exited == nil {
		return false, nil
	}
	select {
	case <-exited:
		return cmd.ProcessState.Success(), nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// pid is the browser's process, 0 before it has started.
func (p *pipeBrowser) pid() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *pipeBrowser) kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != nil {
		_ = p.cmd.Process.Kill()
	}
}

// stop kills the browser, if it has not exited by itself, and waits for it.
func (p *pipeBrowser) stop() {
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
	p.kill()
	p.Wait()
	p.mu.Lock()
	b := p.bridge
	p.mu.Unlock()
	if b != nil {
		b.Close()
	}
}

// pipeBrowserKey finds a context's browser.
type pipeBrowserKey struct{}

func browserOf(ctx context.Context) *pipeBrowser {
	p, _ := ctx.Value(pipeBrowserKey{}).(*pipeBrowser)
	return p
}

// newPipeContext is a chromedp context for a browser that starts at its first
// use. The second function returned by it stops the browser.
func newPipeContext(path string, args, env []string) (context.Context, []context.CancelFunc) {
	base, cancel := context.WithCancel(context.Background())
	p := &pipeBrowser{path: path, args: args, env: env, lost: cancel}
	// chromedp's own cancel function waits for something only its allocators
	// signal; cancelling the parent does the same work.
	ctx, _ := chromedp.NewContext(context.WithValue(base, pipeBrowserKey{}, p),
		func(c *chromedp.Context) { c.Allocator = p })
	return ctx, []context.CancelFunc{cancel, p.stop}
}
