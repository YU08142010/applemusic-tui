package engine

// Music videos play in the browser's own window, which holds nothing but the
// picture. The window is out of sight until a video plays.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

// Video lets music videos be searched for and played. It needs a browser with
// a window, so it is set before Connect.
var Video bool

// appWindow is whether the browser opens without tabs and address bar. A window
// to sign in to keeps them: the address is there to be checked.
func appWindow(mode browserMode) bool { return Video && mode == modeParked }

// mediaJS defines media(), the element that is playing: MusicKit plays videos
// in another one than songs.
const mediaJS = `const isVideo = (x) => !!x && /music-?videos?/i.test(x.type || '');
  const media = () => (isVideo(MusicKit.getInstance().nowPlayingItem) && document.getElementById('apple-music-video-player')) || document.querySelector('audio');
`

// videoBoxJS gives MusicKit a place for the picture that covers the page.
const videoBoxJS = `const videoBox = (mk) => {
    let box = document.getElementById('amtui-video');
    if (!box) {
      box = document.createElement('div');
      box.id = 'amtui-video';
      box.style.cssText = 'position:fixed;inset:0;z-index:2147483647;background:#000';
      const css = document.createElement('style');
      css.textContent = '#amtui-video video{width:100%!important;height:100%!important;object-fit:contain}';
      box.appendChild(css);
      document.body.appendChild(box);
    }
    if (mk.videoContainerElement !== box) mk.videoContainerElement = box;
  };
`

// videoSetupJS tells the page whether there are videos at all.
func videoSetupJS(on bool) string {
	return fmt.Sprintf(`(() => {
  window.__amtuiVideo = %t;
  %s
  if (window.__amtuiVideo && document.body) videoBox(MusicKit.getInstance());
  return true;
})()`, on, videoBoxJS)
}

// setupPage hands the page what of the config it has to know.
func setupPage(ctx context.Context, autoplay bool) {
	var ok bool
	_ = chromedp.Run(ctx, chromedp.Evaluate(autoplayScript(autoplay), &ok),
		chromedp.Evaluate(videoSetupJS(Video), &ok))
}

// videoRoom is the part of amtui's terminal, across and down, that it cannot do
// without.
type videoRoom struct{ Width, Height float64 }

// SetVideoRoom says how little room amtui can do with, as parts of what it has
// now. While a video shows, what it has is already less, and nothing changes.
func (e *Engine) SetVideoRoom(width, height float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.videoShown {
		e.videoRoom = videoRoom{width, height}
	}
}

// updateVideoLocked shows the window when a video starts and puts it away when
// something else plays.
func (e *Engine) updateVideoLocked(playing bool) {
	if !Video || !e.park || playing == e.videoShown {
		return
	}
	tctx, cancel := context.WithTimeout(e.ctx, 1500*time.Millisecond)
	defer cancel()
	if playing {
		// counted as shown even when it failed part way, so that it is put away
		_ = e.windowController().showVideo(tctx, e.videoLarge, e.videoRoom)
		e.videoShown = true
	} else if e.windowController().hideVideo(tctx) == nil {
		e.videoShown, e.primed = false, true
	}
}

// ToggleVideoSize changes between the small and the large video window.
func (e *Engine) ToggleVideoSize() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.videoLarge = !e.videoLarge
	if !e.videoShown {
		return nil
	}
	tctx, cancel := context.WithTimeout(e.ctx, 1500*time.Millisecond)
	defer cancel()
	return e.windowController().showVideo(tctx, e.videoLarge, e.videoRoom)
}

// The window on desktops that amtui has no commands for: the browser is asked,
// and the desktop decides where it goes and what lies above it.

func (cdpWindowController) showVideo(ctx context.Context, large bool, _ videoRoom) error {
	// a minimized or fullscreen window takes no bounds until it is normal
	if err := setWindowBounds(ctx, &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateNormal}); err != nil {
		return err
	}
	if !large {
		return setWindowBounds(ctx, &cdpbrowser.Bounds{Left: 40, Top: 40, Width: 640, Height: 360})
	}
	return setWindowBounds(ctx, &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateFullscreen})
}

func (cdpWindowController) hideVideo(ctx context.Context) error {
	if err := setWindowBounds(ctx, &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateNormal}); err != nil {
		return err
	}
	return setWindowBounds(ctx, minimizedWindowBounds())
}

// On Hyprland the video is a tile beside the terminal amtui runs in, and waits
// on the special workspace in between.

// appAddress is what the video browser opens on. Chrome names an app window
// after its first address, so this one tells amtui's apart from an Apple Music
// web app of the person's own. Chrome takes it for this machine without a
// lookup; the player is loaded next.
const appAddress = "http://amtui.localhost/"

// hiddenRule places the window before it is ever drawn. A rule added by eval
// lasts until Hyprland reads its config again, so it is set before each launch.
const hiddenRule = `hl.window_rule({ name = "amtui-player", match = { class = "^chrome-amtui\\.localhost__.*$" }, workspace = "special:amtui silent", no_initial_focus = true })`

// hideFromTheStart tells Hyprland of the window to come. Without the Lua config
// manager there is no telling, and the window shows for a moment before it is
// moved away.
func hideFromTheStart(ctx context.Context) {
	rememberTerminal(ctx)
	_, _ = hyprctlOutput(ctx, "eval", hiddenRule)
}

type hyprMonitor struct {
	ID, X, Y, Width, Height int
	Scale                   float64
	Transform               int
	Reserved                [4]int // left, top, right, bottom: bars
	Focused                 bool
	ActiveWorkspace         hyprWorkspace
}

type hyprWorkspace struct {
	ID   int
	Name string
}

type hyprClient struct {
	Address        string
	Pid, Monitor   int
	At, Size       [2]int
	Workspace      hyprWorkspace
	FocusHistoryID int
	Pinned         bool
}

// area is the room the bars leave on a screen.
func (m hyprMonitor) area() (x, y, w, h int) {
	scale := m.Scale
	if scale <= 0 {
		scale = 1
	}
	w, h = int(float64(m.Width)/scale), int(float64(m.Height)/scale)
	if m.Transform%2 == 1 {
		w, h = h, w
	}
	return m.X + m.Reserved[0], m.Y + m.Reserved[1], w - m.Reserved[0] - m.Reserved[2], h - m.Reserved[1] - m.Reserved[3]
}

// The part of the shared room the video takes, and the least it is any use at.
const (
	videoSmall  = 0.35
	videoLarge  = 0.65
	videoMinW   = 240
	videoMinH   = 135
	videoSlack  = 16 // a terminal gives whole cells only
	videoMargin = 20 // what the floating window keeps from the corner
)

type tileFit int

const (
	tileLeft   tileFit = iota // nothing to share with: left as it is
	tileSized                 // ask for this size
	tileNoRoom                // a tile would squeeze amtui
)

// tileResize is what to ask of Hyprland for the tiled window c, beside or below
// the terminal. Asked of the window to the right or below, a size moves the
// split the other way.
func tileResize(m hyprMonitor, term *hyprClient, c hyprClient, large bool, room videoRoom) (w, h int, fit tileFit) {
	x, y, fw, fh := m.area()
	share := videoSmall
	if large {
		share = videoLarge
	}
	// along one direction: at and size of the video, where the room starts and
	// how much of it the two have
	along := func(at, size, start, total, second int, keep float64, least int) (int, tileFit) {
		want := min(int(float64(total)*share), total-int(float64(total)*keep)-videoSlack)
		if want < least {
			return 0, tileNoRoom
		}
		if at > start+second {
			want = 2*size - want
		}
		return want, tileSized
	}
	switch {
	case term != nil && term.At[1] == c.At[1] && term.Size[1] == c.Size[1]:
		w, fit = along(c.At[0], c.Size[0], term.At[0], term.Size[0]+c.Size[0], 0, room.Width, videoMinW)
		h = c.Size[1]
	case term != nil && term.At[0] == c.At[0] && term.Size[0] == c.Size[0]:
		h, fit = along(c.At[1], c.Size[1], term.At[1], term.Size[1]+c.Size[1], 0, room.Height, videoMinH)
		w = c.Size[0]
	case term != nil: // it split another window, and amtui's is untouched
	case c.Size[0] < fw*9/10:
		w, fit = along(c.At[0], c.Size[0], x, fw, fw/10, room.Width, videoMinW)
		h = c.Size[1]
	case c.Size[1] < fh*9/10:
		h, fit = along(c.At[1], c.Size[1], y, fh, fh/10, room.Height, videoMinH)
		w = c.Size[0]
	}
	if fit != tileSized {
		return 0, 0, fit
	}
	return w, h, fit
}

// videoRect is where the floating window goes on m: a third of the width in the
// bottom right corner, or all that the bars leave.
func videoRect(m hyprMonitor, large bool) (x, y, w, h int) {
	x, y, w, h = m.area()
	if large {
		return x, y, w, h
	}
	sw := min(max(w/3, 480), w)
	sh := sw * 9 / 16
	return x + w - sw - videoMargin, y + h - sh - videoMargin, sw, sh
}

func hyprQuery[T any](ctx context.Context, what string) (T, error) {
	var v T
	out, err := hyprctlOutput(ctx, what, "-j")
	if err == nil {
		err = json.Unmarshal(out, &v)
	}
	return v, err
}

// ancestors are the processes amtui runs under, its terminal among them.
func ancestors() map[int]bool {
	out := map[int]bool{}
	for pid := os.Getpid(); pid > 1 && !out[pid]; {
		out[pid] = true
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			break
		}
		// the parent is the second field after the name, which may hold spaces
		fields := strings.Fields(string(b)[strings.LastIndexByte(string(b), ')')+1:])
		if len(fields) < 2 {
			break
		}
		pid, _ = strconv.Atoi(fields[1])
	}
	return out
}

// place is the workspace the video goes to and its screen: that of amtui's
// terminal, else the one in use.
func (h hyprlandWindowController) place(ctx context.Context) (hyprWorkspace, hyprMonitor, *hyprClient, error) {
	screens, err := hyprQuery[[]hyprMonitor](ctx, "monitors")
	if err != nil {
		return hyprWorkspace{}, hyprMonitor{}, nil, err
	}
	clients, err := hyprQuery[[]hyprClient](ctx, "clients")
	if err != nil {
		return hyprWorkspace{}, hyprMonitor{}, nil, err
	}
	var terminal *hyprClient
	mine := ancestors()
	for i, c := range clients {
		// one terminal process can have several windows: the last used
		if mine[c.Pid] && c.Pid != h.pid && (terminal == nil || c.FocusHistoryID < terminal.FocusHistoryID) {
			terminal = &clients[i]
		}
	}
	for i, c := range clients {
		if homeTerminal != "" && c.Address == homeTerminal && mine[c.Pid] {
			terminal = &clients[i]
		}
	}
	for _, s := range screens {
		if terminal != nil && s.ID == terminal.Monitor {
			return terminal.Workspace, s, terminal, nil
		}
		if terminal == nil && s.Focused {
			return s.ActiveWorkspace, s, nil, nil
		}
	}
	return hyprWorkspace{}, hyprMonitor{}, nil, errors.New("no screen for the video")
}

// eval runs Lua in Hyprland. Without the Lua config manager hyprctl says so and
// still exits 0, so only "ok" counts.
func (h hyprlandWindowController) eval(ctx context.Context, script string) bool {
	out, err := hyprctlOutput(ctx, "eval", fmt.Sprintf(`local w = hl.get_window("pid:%d")
if not w then return end
`, h.pid)+script)
	return err == nil && strings.TrimSpace(string(out)) == "ok"
}

// sizes reads the tiled video window, and the terminal as the tiling left it.
func (h hyprlandWindowController) sizes(ctx context.Context, m hyprMonitor, term *hyprClient, large bool, room videoRoom) (w, ht int, fit tileFit) {
	clients, err := hyprQuery[[]hyprClient](ctx, "clients")
	if err != nil {
		return 0, 0, tileLeft
	}
	var video *hyprClient
	var now *hyprClient
	for i, c := range clients {
		switch {
		case c.Pid == h.pid:
			video = &clients[i]
		case term != nil && c.Pid == term.Pid && c.Address == term.Address:
			now = &clients[i]
		}
	}
	if video == nil {
		return 0, 0, tileLeft
	}
	return tileResize(m, now, *video, large, room)
}

// unpin unpins the window if it is pinned: Hyprland takes anything else for an
// error and drops the rest of a script.
func (h hyprlandWindowController) unpin(ctx context.Context) {
	clients, _ := hyprQuery[[]hyprClient](ctx, "clients")
	for _, c := range clients {
		if c.Pid == h.pid && c.Pinned {
			if !h.eval(ctx, `hl.dispatch(hl.dsp.window.pin({ window = w, action = "disable" }))`) {
				// only toggles there
				_ = hyprctlRun(ctx, "dispatch", "pin", fmt.Sprintf("pid:%d", h.pid))
			}
		}
	}
}

// float puts the video over the corner instead, where a tile has no room.
func (h hyprlandWindowController) float(ctx context.Context, m hyprMonitor, large bool) {
	x, y, w, ht := videoRect(m, large)
	h.eval(ctx, fmt.Sprintf(`hl.dispatch(hl.dsp.window.float({ window = w, action = "enable" }))
hl.dispatch(hl.dsp.window.resize({ window = w, x = %d, y = %d }))
hl.dispatch(hl.dsp.window.move({ window = w, x = %d, y = %d }))
hl.dispatch(hl.dsp.window.pin({ window = w, action = "enable" }))`, w, ht, x, y))
}

func (h hyprlandWindowController) showVideo(ctx context.Context, large bool, room videoRoom) error {
	ws, m, term, err := h.place(ctx)
	if err != nil {
		return err
	}
	target, name := strconv.Itoa(ws.ID), ws.Name
	if ws.ID < 0 { // special and named workspaces go by name
		if !strings.HasPrefix(name, "special") {
			name = "name:" + name
		}
		target = strconv.Quote(name)
	}
	before, _ := hyprQuery[hyprClient](ctx, "activewindow")
	// follow = false leaves the keyboard with the terminal
	h.unpin(ctx)
	if h.eval(ctx, fmt.Sprintf(`hl.dispatch(hl.dsp.window.float({ window = w, action = "disable" }))
hl.dispatch(hl.dsp.window.move({ window = w, workspace = %s, follow = false }))`, target)) {
		switch w, ht, fit := h.sizes(ctx, m, term, large, room); fit {
		case tileSized:
			h.eval(ctx, fmt.Sprintf(`hl.dispatch(hl.dsp.window.resize({ window = w, x = %d, y = %d }))`, w, ht))
		case tileNoRoom:
			h.float(ctx, m, large)
		}
		// a pointer resting where the window appears would take the keyboard
		if after, err := hyprQuery[hyprClient](ctx, "activewindow"); err == nil && after.Pid == h.pid && before.Pid != h.pid && before.Address != "" {
			h.eval(ctx, fmt.Sprintf(`hl.dispatch(hl.dsp.focus({ window = "address:%s" }))`, before.Address))
		}
		return nil
	}
	win := fmt.Sprintf("pid:%d", h.pid)
	if ws.ID < 0 {
		target = name
	}
	for _, args := range [][]string{{"settiled", win}, {"movetoworkspacesilent", target + "," + win}} {
		if err := hyprctlRun(ctx, append([]string{"dispatch"}, args...)...); err != nil {
			return err
		}
	}
	// there is no floating fallback without Lua: the tile keeps its half
	if w, ht, fit := h.sizes(ctx, m, term, large, room); fit == tileSized {
		return hyprctlRun(ctx, "dispatch", "resizewindowpixel", fmt.Sprintf("exact %d %d,%s", w, ht, win))
	}
	return nil
}

// hideVideo gives the terminal its room back.
func (h hyprlandWindowController) hideVideo(ctx context.Context) error {
	h.unpin(ctx)
	return h.hide(ctx)
}

// homeTerminal is the window of the terminal amtui was started in: a terminal
// that runs all its windows in one process cannot be told apart by it later.
var homeTerminal string

func rememberTerminal(ctx context.Context) {
	if homeTerminal != "" {
		return
	}
	clients, err := hyprQuery[[]hyprClient](ctx, "clients")
	if err != nil {
		return
	}
	mine, last := ancestors(), -1
	for _, c := range clients {
		if mine[c.Pid] && (last < 0 || c.FocusHistoryID < last) {
			homeTerminal, last = c.Address, c.FocusHistoryID
		}
	}
}
