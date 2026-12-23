package engine

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// A floating video window is pinned, and a pinned one cannot be put away.
func TestReloadPutsAShowingVideoAwayFirst(t *testing.T) {
	f := &fakeWindowController{}
	e := &Engine{ctx: context.Background(), park: true, windows: f, videoShown: true}
	if err := e.prepareReloadLocked(); err != nil {
		t.Fatal(err)
	}
	if f.hideCalls != 1 || e.videoShown {
		t.Errorf("hidden %d times, shown %v", f.hideCalls, e.videoShown)
	}
}

func TestTheVideoGoesToANamedWorkspaceByName(t *testing.T) {
	captureHyprctl(t)
	var scripts []string
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "monitors":
			return []byte(`[{"width":1920,"height":1080,"scale":1,"focused":true,"activeWorkspace":{"id":-1337,"name":"web"}}]`), nil
		case "clients":
			return []byte(`[]`), nil
		case "activewindow":
			return []byte(`{}`), nil
		case "eval":
			scripts = append(scripts, args[1])
		}
		return []byte("ok\n"), nil
	})
	if err := (hyprlandWindowController{pid: 7}).showVideo(context.Background(), false, videoRoom{}); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(scripts, "\n"); !strings.Contains(all, `workspace = "name:web"`) {
		t.Errorf("%s", all)
	}
}

// One terminal process may have many windows: amtui's is the one that was in
// use when it started, not whichever is in use now.
func TestTheVideoGoesToTheWindowAmtuiStartedIn(t *testing.T) {
	captureHyprctl(t)
	defer func() { homeTerminal = "" }()
	homeTerminal = ""
	focused := "0xa"
	var scripts []string
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "monitors":
			return []byte(`[{"width":1920,"height":1080,"scale":1,"focused":true,"activeWorkspace":{"id":1}}]`), nil
		case "clients":
			history := map[bool]int{true: 0, false: 1}
			return fmt.Appendf(nil, `[{"address":"0xa","pid":%[1]d,"workspace":{"id":3},"focusHistoryID":%[2]d},
				{"address":"0xb","pid":%[1]d,"workspace":{"id":4},"focusHistoryID":%[3]d}]`,
				os.Getppid(), history[focused == "0xa"], history[focused == "0xb"]), nil
		case "eval":
			scripts = append(scripts, args[1])
		}
		return []byte("ok\n"), nil
	})
	hideFromTheStart(context.Background())
	focused = "0xb"
	hideFromTheStart(context.Background()) // a restart of the browser
	ws, _, _, err := (hyprlandWindowController{pid: 7}).place(context.Background())
	if err != nil || ws.ID != 3 {
		t.Errorf("workspace %d, %v", ws.ID, err)
	}
}

func TestAFinishedVideoIsNotShownAnyMore(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, videoQueue, &ok)
	eval(t, ctx, videoSetupJS(true), &ok)
	eval(t, ctx, `(() => { window.fake.playbackState = 10; return true })()`, &ok)
	var got bool
	if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS+`.then((s) => !!JSON.parse(s).over)`, &got, awaitPromise)); err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Error("not said to be over")
	}
}

func TestClosingDoesNotWaitForAHungBrowser(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{ctx: ctx, cancels: []context.CancelFunc{cancel}}
	e.mu.Lock() // a question the browser never answers
	done := make(chan struct{})
	go func() { e.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("still waiting")
	}
}

func TestTheVideoWindowsFirstAddressIsNeverLookedUp(t *testing.T) {
	videoOn(t, true)
	ctx, cancels := launch(t.TempDir(), modeParked)
	defer closeAll(cancels)
	// a name under .localhost is loopback to Chrome without being asked of anyone,
	// and needs no flag Chrome would warn about
	args := browserOf(ctx).args
	if !slices.Contains(args, "--app=http://amtui.localhost/") {
		t.Errorf("%v", args)
	}
	if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--host-resolver-rules") }) {
		t.Errorf("flag: %v", args)
	}
	if !strings.Contains(hiddenRule, `^chrome-amtui\\.localhost__.*$`) {
		t.Errorf("rule: %s", hiddenRule)
	}
}

func TestAnErrorFromAppleCannotDriveTheTerminal(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => {
	  const fail = async () => { throw new Error('no \u001b]52;c;eA==\u0007 luck') };
	  window.MusicKit = { getInstance: () => ({ storefrontId: 'us', api: { music: fail }, queue: { items: [] } }) };
	  return true })()`, &ok)
	e := &Engine{ctx: ctx}
	for name, ask := range map[string]func() error{
		"api":   func() error { _, err := e.SongStatus("1"); return err },
		"store": func() error { _, err := e.readStore("throw new Error('no \\u001b]0;x\\u0007 luck')"); return err },
	} {
		err := ask()
		if err == nil || strings.ContainsAny(err.Error(), "\x1b\x07") {
			t.Errorf("%s: %q", name, err)
		}
	}
}

// Songs timed only line by line have their translations on the other address.
func TestTranslationIsAlsoAskedForLineTimedLyrics(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => {
	  const music = async (url) => {
	    if (url.includes('syllable-lyrics')) throw new Error('404');
	    return { data: { data: [{ attributes: { ttmlLocalizations: '<tt/>' } }] } };
	  };
	  window.MusicKit = { getInstance: () => ({ storefrontId: 'us', api: { music }, queue: { items: [] } }) };
	  return true })()`, &ok)
	got, err := (&Engine{ctx: ctx}).TranslationTTML("1", "ja")
	if err != nil || got != "<tt/>" {
		t.Errorf("%q, %v", got, err)
	}
}
