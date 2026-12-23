package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

func videoOn(t *testing.T, on bool) {
	t.Helper()
	before := Video
	Video = on
	t.Cleanup(func() { Video = before })
}

// The video takes a third of what it shares with the terminal, or two thirds,
// but never what amtui needs. Hyprland moves the split the other way for the
// window to the right or below.
func TestVideoTileSize(t *testing.T) {
	screen := hyprMonitor{Width: 3024, Height: 1964, Scale: 2, Reserved: [4]int{0, 32, 0, 0}}
	win := func(x, y, w, h int) hyprClient { return hyprClient{At: [2]int{x, y}, Size: [2]int{w, h}} }
	left, right := win(12, 44, 737, 926), win(763, 44, 737, 926)
	// amtui needs 70 of its 208 columns
	room := videoRoom{Width: 70.0 / 208, Height: 22.0 / 54}
	for name, test := range map[string]struct {
		term  *hyprClient
		video hyprClient
		room  videoRoom
		large bool
		w, h  int
		fit   tileFit
	}{
		"right":        {&left, right, room, false, 2*737 - 515, 926, tileSized},
		"right, large": {&left, right, room, true, 2*737 - 958, 926, tileSized},
		"left":         {&right, left, room, false, 515, 926, tileSized},
		"keeps amtui":  {&left, right, videoRoom{Width: 0.6}, true, 2*737 - (1474 - 900), 926, tileSized},
		"no room left": {&left, right, videoRoom{Width: 0.9}, false, 0, 0, tileNoRoom},
		"below":        {ptr(win(12, 44, 1488, 460)), win(12, 510, 1488, 460), room, false, 1488, 2*460 - 322, tileSized},
		"not beside":   {&left, win(763, 500, 737, 470), room, true, 0, 0, tileLeft},
		"no terminal":  {nil, right, room, false, 2*737 - 529, 926, tileSized},
		"alone":        {nil, win(12, 44, 1488, 926), room, false, 0, 0, tileLeft},
	} {
		w, h, fit := tileResize(screen, test.term, test.video, test.large, test.room)
		if fit != test.fit || w != test.w || h != test.h {
			t.Errorf("%s: %dx%d %v", name, w, h, fit)
		}
		// what stays for amtui
		if test.term != nil && fit == tileSized && h == 926 {
			took := w
			if test.video.At[0] > test.term.At[0] {
				took = 2*test.video.Size[0] - w
			}
			if left := test.term.Size[0] + test.video.Size[0] - took; float64(left) < 1474*test.room.Width {
				t.Errorf("%s: amtui left with %d", name, left)
			}
		}
	}
}

func ptr[T any](v T) *T { return &v }

// With too little to share, the video floats in the corner instead.
func TestVideoFloatsWhereATileWouldSqueezeAmtui(t *testing.T) {
	captureHyprctl(t)
	var scripts []string
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "monitors":
			return []byte(`[{"id":0,"width":3024,"height":1964,"scale":2,"reserved":[0,32,0,0],"focused":true,"activeWorkspace":{"id":3}}]`), nil
		case "clients":
			return fmt.Appendf(nil, `[{"pid":%d,"workspace":{"id":3,"name":"3"},"at":[12,44],"size":[371,926]},
				{"pid":7,"workspace":{"id":3,"name":"3"},"at":[397,44],"size":[371,926]}]`, os.Getppid()), nil
		case "eval":
			scripts = append(scripts, args[1])
		}
		return []byte("ok\n"), nil
	})
	if err := (hyprlandWindowController{pid: 7}).showVideo(context.Background(), false, videoRoom{Width: 0.9}); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(scripts, "\n")
	for _, want := range []string{`float({ window = w, action = "enable" })`, `pin({ window = w, action = "enable" })`, "x = 504, y = 283", "x = 988, y = 679"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
}

// fakeHyprland answers hyprctl with a terminal on workspace 3 and the player's
// browser (pid 7) wherever it was last moved.
func fakeHyprland(t *testing.T, term int) (scripts *[]string) {
	t.Helper()
	scripts = new([]string)
	at := "special:amtui"
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "monitors":
			return []byte(`[{"id":0,"width":3024,"height":1964,"scale":2,"focused":true,"activeWorkspace":{"id":5}}]`), nil
		case "activewindow":
			return []byte(`{"address":"0x1","pid":1}`), nil
		case "clients":
			return fmt.Appendf(nil, `[{"pid":%d,"workspace":{"id":3,"name":"3"},"focusHistoryID":0,"at":[12,44],"size":[737,926]},
				{"pid":7,"workspace":{"id":-99,"name":%q},"at":[763,44],"size":[737,926]}]`, term, at), nil
		case "eval":
			*scripts = append(*scripts, args[1])
			if strings.Contains(args[1], "special:amtui") {
				at = "special:amtui"
			}
			return []byte("ok\n"), nil
		}
		return nil, nil
	})
	return scripts
}

func TestHyprlandTilesTheVideoBesideTheTerminal(t *testing.T) {
	calls := captureHyprctl(t)
	scripts := fakeHyprland(t, os.Getppid())
	h := hyprlandWindowController{pid: 7}
	if err := h.showVideo(context.Background(), false, videoRoom{}); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(*scripts, "\n")
	for _, want := range []string{`pid:7`, `action = "disable"`, "workspace = 3, follow = false", "window.resize"} {
		if !strings.Contains(all, want) {
			t.Errorf("show has no %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, `action = "enable"`) {
		t.Errorf("floating:\n%s", all)
	}
	*scripts = nil
	if err := h.hideVideo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(append(*scripts, *calls...), "\n"); !strings.Contains(all, "special:amtui") {
		t.Errorf("hide sent:\n%s", all)
	}
}

// A terminal inside a server such as tmux is no parent of amtui.
func TestVideoGoesToTheScreenInUseWithoutATerminal(t *testing.T) {
	captureHyprctl(t)
	scripts := fakeHyprland(t, 99999999)
	if err := (hyprlandWindowController{pid: 7}).showVideo(context.Background(), false, videoRoom{}); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(*scripts, "\n"); !strings.Contains(all, "workspace = 5,") {
		t.Errorf("%s", all)
	}
}

// Without the Lua config manager eval only says so, and exits 0.
func TestHyprlandShowsTheVideoWithoutLua(t *testing.T) {
	calls := captureHyprctl(t)
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		switch args[0] {
		case "monitors":
			return []byte(`[{"width":1920,"height":1080,"scale":1,"focused":true,"activeWorkspace":{"id":2}}]`), nil
		case "clients":
			return []byte(`[{"pid":7,"at":[963,3],"size":[954,1074]}]`), nil
		}
		return []byte("eval is only supported with the lua config manager"), nil
	})
	if err := (hyprlandWindowController{pid: 7}).showVideo(context.Background(), false, videoRoom{}); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(*calls, "\n")
	for _, want := range []string{"settiled pid:7", "movetoworkspacesilent 2,pid:7", "resizewindowpixel exact 1236 1074,pid:7"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
}

// The window is out of sight from its first moment only if Hyprland knows of it
// before there is one.
func TestHyprlandIsToldOfTheHiddenWindowBeforeLaunch(t *testing.T) {
	calls := captureHyprctl(t)
	var script string
	stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
		script = args[1]
		return []byte("ok\n"), nil
	})
	hideFromTheStart(context.Background())
	for _, want := range []string{"hl.window_rule", `^chrome-amtui\\.localhost__.*$`, `"special:amtui silent"`, "no_initial_focus = true"} {
		if !strings.Contains(script, want) {
			t.Errorf("no %q in %s", want, script)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("also %q", *calls)
	}
}

// A sign-in window has an address bar and is no window to show videos in.
func TestSignInWithVideoOpensTheAppWindowAfresh(t *testing.T) {
	videoOn(t, true)
	var log []string
	oldOpen, oldQuit := openBrowser, quitBrowser
	t.Cleanup(func() { openBrowser, quitBrowser = oldOpen, oldQuit })
	signed := []bool{false, true, true}
	openBrowser = func(_ string, mode browserMode) (context.Context, []context.CancelFunc, error) {
		n := 0
		for _, l := range log {
			if strings.HasPrefix(l, "open") {
				n++
			}
		}
		log = append(log, "open "+map[browserMode]string{modeVisible: "visible", modeParked: "parked"}[mode])
		ctx := testPage(t)
		eval(t, ctx, fmt.Sprintf(`(() => { const mk = { isAuthorized: %t }; window.MusicKit = { getInstance: () => mk }; })()`, signed[n]), nil)
		return ctx, []context.CancelFunc{func() { log = append(log, "close") }}, nil
	}
	quitBrowser = func(context.Context, []context.CancelFunc) error {
		log = append(log, "quit")
		return nil
	}
	if _, _, err := signIn("dir", modeParked, func(string) {}, nil); err != nil {
		t.Fatal(err)
	}
	if want := []string{"open parked", "close", "open visible", "quit", "open parked"}; !slices.Equal(log, want) {
		t.Fatalf("%q", log)
	}
}

func TestOtherDesktopsShowAndMinimiseTheVideoWindow(t *testing.T) {
	var asked []browser.WindowState
	before := setWindowBounds
	setWindowBounds = func(_ context.Context, b *browser.Bounds) error {
		asked = append(asked, b.WindowState)
		return nil
	}
	t.Cleanup(func() { setWindowBounds = before })
	c := cdpWindowController{}
	_ = c.showVideo(context.Background(), false, videoRoom{})
	_ = c.showVideo(context.Background(), true, videoRoom{})
	_ = c.hideVideo(context.Background())
	want := []browser.WindowState{"normal", "", "normal", "fullscreen", "normal", "minimized"}
	if len(asked) != len(want) {
		t.Fatalf("%q", asked)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("%q", asked)
		}
	}
}

func TestVideoWindowFollowsWhatPlays(t *testing.T) {
	videoOn(t, true)
	f := &fakeWindowController{}
	e := &Engine{ctx: context.Background(), park: true, windows: f}
	e.updateVideoLocked(false)
	e.updateVideoLocked(true)
	e.updateVideoLocked(true)
	if f.showCalls != 1 || f.hideCalls != 0 {
		t.Fatalf("shown %d, hidden %d", f.showCalls, f.hideCalls)
	}
	// becoming ready must not put the window away from a video
	e.updateWindowLifecycleLocked(true, false)
	if f.minimizeCalls != 0 {
		t.Fatal("minimised while a video plays")
	}
	if err := e.ToggleVideoSize(); err != nil || f.showCalls != 2 || !f.large {
		t.Fatalf("size: %v, shown %d, large %v", err, f.showCalls, f.large)
	}
	e.updateVideoLocked(false)
	if f.hideCalls != 1 {
		t.Fatalf("hidden %d times", f.hideCalls)
	}
	if err := e.ToggleVideoSize(); err != nil || f.showCalls != 2 {
		t.Fatal("size change showed a hidden window")
	}
}

func TestVideoWindowStaysAwayWhenOff(t *testing.T) {
	videoOn(t, false)
	f := &fakeWindowController{}
	e := &Engine{ctx: context.Background(), park: true, windows: f}
	e.updateVideoLocked(true)
	if f.showCalls != 0 {
		t.Fatal("shown")
	}
}

func TestAppWindowOnlyForAParkedVideoBrowser(t *testing.T) {
	for _, test := range []struct {
		video bool
		mode  browserMode
		want  bool
	}{{true, modeParked, true}, {false, modeParked, false}, {true, modeVisible, false}, {true, modeHeadless, false}} {
		videoOn(t, test.video)
		if got := appWindow(test.mode); got != test.want {
			t.Errorf("video %v mode %d: %v", test.video, test.mode, got)
		}
	}
}

// videoQueue is a player with a video playing and another one waiting.
const videoQueue = `(() => {
  const item = (id, type) => ({ id, type, attributes: { name: 'n' + id } });
  const items = [item('1', 'musicVideo'), item('2', 'songs'), item('3', 'library-music-videos'), item('4', 'songs')];
  const q = { items, position: 0, remove: (i) => items.splice(i, 1) };
  window.skips = 0;
  window.fake = {
    queue: q, playbackState: 2, isAuthorized: true,
    get nowPlayingItem() { return items[q.position]; },
    skipToNextItem: async () => { window.skips++; },
    pause: async () => {},
  };
  window.MusicKit = { getInstance: () => window.fake };
  const v = document.createElement('video');
  v.id = 'apple-music-video-player';
  document.body.appendChild(v);
  return true;
})()`

func TestStateShowsVideosWhenOn(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, videoQueue, &ok)
	eval(t, ctx, videoSetupJS(true), &ok)
	var got string
	if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS+`.then((s) => { const x = JSON.parse(s);
		return [x.now.kind, x.queue.map((t) => t.kind || 'song').join(), window.skips,
		window.fake.videoContainerElement === document.getElementById('amtui-video')].join(' ') })`, &got, awaitPromise)); err != nil {
		t.Fatal(err)
	}
	if got != "video video,song,video,song 0 true" {
		t.Errorf("%q", got)
	}
}

func TestStateKeepsVideosOutWhenOff(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, videoQueue, &ok)
	var got string
	run := func() {
		if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS+`.then((s) => { const x = JSON.parse(s);
			return [x.queue.map((t) => t.id).join(), window.skips].join(' ') })`, &got, awaitPromise)); err != nil {
			t.Fatal(err)
		}
	}
	run()
	run()
	// the waiting one is taken out, the playing one skipped, once
	if got != "1,2,4 1" {
		t.Errorf("%q", got)
	}
}

func TestMediaElementIsTheVideoWhileOnePlays(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, videoQueue, &ok)
	var got string
	eval(t, ctx, `(() => { document.body.appendChild(document.createElement('audio'));
		`+mediaJS+`
		const a = media().tagName; window.fake.queue.position = 1; return a + ' ' + media().tagName })()`, &got)
	if got != "VIDEO AUDIO" {
		t.Errorf("%q", got)
	}
}

func TestSearchAsksForVideosOnlyWhenOn(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => { window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, p) => {
		window.types = p.types;
		return { data: { results: { 'music-videos': { data: [{ id: '9', type: 'music-videos', attributes: { name: 'V' } }] } } } };
	} } }) }; return true })()`, &ok)
	for _, on := range []bool{false, true} {
		eval(t, ctx, videoSetupJS(on), &ok)
		var got string
		js := strings.Replace(searchJS, "%s", `'x'`, 1) + `.then((s) => window.types + ' ' + JSON.parse(s).map((t) => t.kind).join())`
		if err := chromedp.Run(ctx, chromedp.Evaluate(js, &got, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		want := "songs,albums,playlists,artists "
		if on {
			want = "songs,albums,playlists,artists,music-videos video"
		}
		if got != want {
			t.Errorf("on %v: %q", on, got)
		}
	}
}

func TestListsOfTheLibraryAndStoreAndArtist(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => { const mv = (type) => ({ id: '9', type, attributes: { name: 'V', playParams: {} } });
	window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, p) => {
		window.views = p && p.views;
		if (path.includes('/artists/')) return { data: { data: [{ id: '1', attributes: { name: 'A' },
			views: { 'top-music-videos': { data: [mv('music-videos')] } } }] } };
		return { data: { data: [mv('library-music-videos'), { id: '2', type: 'library-songs', attributes: { name: 'S', playParams: {} } }] } };
	} } }) }; return true })()`, &ok)
	read := func(js string) string {
		var got string
		if err := chromedp.Run(ctx, chromedp.Evaluate(js, &got, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		return got
	}
	library := fmt.Sprintf(libraryPagesJS, `'/v1/me/library/x'`, "{}") +
		`.then((s) => JSON.parse(s).items.map((x) => x.kind || 'other').join())`
	store := storeJS(`for (const x of (await ask('/v1/me/library/recently-added')).data) take(x, '');`) +
		`.then((s) => JSON.parse(s).value.map((x) => x.kind).join())`
	artist := fmt.Sprintf(artistJS, `'1'`) +
		`.then((s) => window.views + ' ' + (JSON.parse(s).videos || []).map((x) => x.kind).join())`
	for _, test := range []struct {
		on                     bool
		library, store, artist string
	}{
		{false, "other", "song", "top-songs,full-albums,singles "},
		{true, "video,other", "video,song", "top-songs,full-albums,singles,top-music-videos video"},
	} {
		eval(t, ctx, videoSetupJS(test.on), &ok)
		for _, c := range [][2]string{{library, test.library}, {store, test.store}, {artist, test.artist}} {
			if got := read(c[0]); got != c[1] {
				t.Errorf("on %v: %q, want %q", test.on, got, c[1])
			}
		}
	}
}

// What a list says is a video stays one, whatever the list is of.
func TestVideosKeepTheirKind(t *testing.T) {
	ctx := testPage(t)
	e := &Engine{ctx: ctx}
	items, err := e.readItems(`JSON.stringify({ items: [{ id: '1', kind: 'video' }, { id: '2', kind: '' }] })`, "song")
	if err != nil || len(items) != 2 || items[0].Kind != "video" || items[1].Kind != "song" {
		t.Fatalf("%v %+v", err, items)
	}
}

// The room is measured against the terminal as it is without a video.
func TestVideoRoomIsTakenWhileNoVideoShows(t *testing.T) {
	videoOn(t, true)
	f := &fakeWindowController{}
	e := &Engine{ctx: context.Background(), park: true, windows: f}
	e.SetVideoRoom(0.3, 0.4)
	e.updateVideoLocked(true)
	e.SetVideoRoom(0.9, 0.9) // amtui is narrow now because of the video
	_ = e.ToggleVideoSize()
	if f.room != (videoRoom{0.3, 0.4}) {
		t.Errorf("%+v", f.room)
	}
}

// Hyprland refuses to unpin what is not pinned, and drops the rest of the script.
func TestOnlyAPinnedVideoWindowIsUnpinned(t *testing.T) {
	calls := captureHyprctl(t)
	for _, pinned := range []bool{false, true} {
		var scripts []string
		stubHyprctlOutput(t, func(_ context.Context, args ...string) ([]byte, error) {
			switch args[0] {
			case "clients":
				return fmt.Appendf(nil, `[{"pid":7,"pinned":%t,"workspace":{"name":"special:amtui"}}]`, pinned), nil
			case "eval":
				scripts = append(scripts, args[1])
			}
			return []byte("ok\n"), nil
		})
		*calls = nil
		if err := (hyprlandWindowController{pid: 7}).hideVideo(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(strings.Join(scripts, "\n"), "window.pin"); got != pinned {
			t.Errorf("pinned %v: unpinned %v", pinned, got)
		}
	}
}

func TestAHalfShownVideoWindowIsStillPutAway(t *testing.T) {
	videoOn(t, true)
	f := &fakeWindowController{showErr: errors.New("half way")}
	e := &Engine{ctx: context.Background(), park: true, windows: f}
	e.updateVideoLocked(true)
	e.updateVideoLocked(false)
	if f.hideCalls != 1 {
		t.Errorf("hidden %d times", f.hideCalls)
	}
}
