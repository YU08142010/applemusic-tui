package engine

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// the parts of music.apple.com's policy that bear on blobs and WebAssembly
const appleCSP = "default-src 'self'; script-src 'self' blob: 'unsafe-eval'; connect-src 'self' data:; child-src 'self' blob:; media-src 'self' blob:"

// vocalTestPage is a page under that policy whose sound goes to no device:
// Chrome keeps time for it and throws it away.
func vocalTestPage(t *testing.T) context.Context {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", appleCSP)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<!doctype html><title>test</title>")
	}))
	t.Cleanup(srv.Close)
	alloc, cancel := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("disable-audio-output", true),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.WSURLReadTimeout(time.Minute),
	)...)
	t.Cleanup(cancel)
	ctx, cancel := chromedp.NewContext(alloc)
	t.Cleanup(cancel)
	if err := chromedp.Run(ctx, chromedp.Navigate(srv.URL)); err != nil {
		t.Fatal(err)
	}
	return ctx
}

// fakeOrt stands for onnxruntime-web. The model's bytes say what it does:
// "keep" finds no voice, "all" takes everything for voice, "slow" takes too
// long, "hang" never answers and anything else does not load.
const fakeOrt = `var ort = {
  env: { wasm: {} },
  Tensor: function (type, data, dims) { this.data = data; this.dims = dims; },
  InferenceSession: {
    create: async (bytes) => {
      const kind = new TextDecoder().decode(bytes);
      if (kind === 'hang') await new Promise(() => {});
      if (!['keep', 'all', 'slow'].includes(kind)) throw new Error('not a model');
      return {
        run: async ({ x }) => {
          if (kind === 'slow') await new Promise((r) => setTimeout(r, 900));
          const y = kind === 'all' ? x.data.slice() : new Float32Array(x.data.length);
          return { y: { data: y } };
        },
      };
    },
  },
};`

func fakeModel(t *testing.T, kind string) (model, ortJS, ortWasm string) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("ort-wasm-simd-threaded.mjs", "")
	return write("model.onnx", kind), write("ort.js", fakeOrt), write("ort.wasm", "none")
}

// startTones plays a tone in each channel through a voice cut, and keeps both
// what goes in and what comes out. element is an object standing for the
// <audio> element, for its events.
const startTones = `(async () => {
	const ctx = window.ctx = new AudioContext({ sampleRate: 44100 });
	const sr = 44100;
	const buf = ctx.createBuffer(2, sr, sr);
	for (let c = 0; c < 2; c++) {
		const x = buf.getChannelData(c);
		for (let i = 0; i < sr; i++) x[i] = 0.4 * Math.sin(2 * Math.PI * (c ? 700 : 500) * i / sr);
	}
	const source = ctx.createBufferSource();
	source.buffer = buf;
	source.loop = true;
	const code = '(' + (() => registerProcessor('tape', class extends AudioWorkletProcessor {
		process(inputs) {
			const copy = (i) => [0, 1].map((c) => inputs[i][c] ? inputs[i][c].slice() : new Float32Array(128));
			this.port.postMessage([copy(0), copy(1)]);
			return true;
		}
	})).toString() + ')()';
	await ctx.audioWorklet.addModule(URL.createObjectURL(new Blob([code], { type: 'text/javascript' })));
	const tape = new AudioWorkletNode(ctx, 'tape', { numberOfInputs: 2, numberOfOutputs: 1, channelCount: 2, channelCountMode: 'explicit' });
	window.tape = { in: [], out: [] };
	tape.port.onmessage = (e) => { window.tape.in.push(e.data[0]); window.tape.out.push(e.data[1]); };
	tape.connect(ctx.destination);
	const out = ctx.createGain();
	out.connect(tape, 0, 1);
	source.connect(tape, 0, 0);
	source.connect(out);
	window.element = Object.assign(new EventTarget(), { paused: false, ended: false, muted: false, volume: 1 });
	window.cut = window.__amtuiVocal.graph(ctx, source, out, window.element);
	source.start();
	return true;
})()`

// tapeJS defines read(name, channel): all that was kept, in one piece.
const tapeJS = `const read = (name, c) => {
	const blocks = window.tape[name], all = new Float32Array(blocks.length * 128);
	blocks.forEach((b, i) => all.set(b[c], i * 128));
	return all;
};`

func vocalModelPage(t *testing.T, kind string) (context.Context, *Engine) {
	t.Helper()
	page := vocalTestPage(t)
	e := &Engine{ctx: page}
	if err := e.SetVocalModel(fakeModel(t, kind)); err != nil {
		t.Fatal(err)
	}
	return page, e
}

func await(t *testing.T, page context.Context, js string, out any) {
	t.Helper()
	if err := chromedp.Run(page, chromedp.Evaluate(js, out, awaitPromise)); err != nil {
		t.Fatal(err)
	}
}

func setCut(t *testing.T, page context.Context, amount float64) {
	t.Helper()
	var why string
	await(t, page, fmt.Sprintf(`window.cut.set(%v)`, amount), &why)
	if why != "" {
		t.Fatal(why)
	}
}

type tapeStats struct {
	Delay  int     // samples the output is behind the input
	Error  float64 // largest difference from the input that late, times the gain
	Silent int     // longest run of near silence in the output, in samples
	Behind float64
	Missed int
}

// lastSecond compares the last second of the output with the input delay
// samples before it, gain times.
func lastSecond(t *testing.T, page context.Context, delay int, gain float64) tapeStats {
	t.Helper()
	var s tapeStats
	await(t, page, fmt.Sprintf(`(() => { %s
		const delay = %d, gain = %v;
		let worst = 0, silent = 0, run = 0;
		for (let c = 0; c < 2; c++) {
			const i = read('in', c), o = read('out', c);
			for (let n = o.length - 44100; n < o.length; n++) worst = Math.max(worst, Math.abs(o[n] - gain * i[n - delay]));
		}
		const o = read('out', 0);
		for (let n = 4410; n < o.length; n++) {
			run = Math.abs(o[n]) < 1e-4 && Math.abs(o[n - 1]) < 1e-4 ? run + 1 : 0;
			silent = Math.max(silent, run);
		}
		return { delay, error: worst, silent, behind: window.cut.behind, missed: window.cut.missed };
	})()`, tapeJS, delay, gain), &s)
	return s
}

const vocalDelay = 36 * 1024

// hearFor waits until that many more seconds of sound have been kept: the
// audio's time, which on a busy machine is slower than the clock's.
func hearFor(t *testing.T, page context.Context, seconds float64) {
	t.Helper()
	var want int
	eval(t, page, fmt.Sprintf(`window.tape.out.length + %d`, int(seconds*44100/128)), &want)
	waitForJS(t, page, fmt.Sprintf(`window.tape.out.length >= %d`, want), 30*time.Second)
}

// cleanSecond waits for a second of sound in which the model kept up, and
// compares it with the input delay samples before it, gain times. It returns
// the largest difference.
func cleanSecond(t *testing.T, page context.Context, delay int, gain, amount float64) float64 {
	t.Helper()
	var worst float64
	await(t, page, fmt.Sprintf(`(async () => { %s
		const delay = %d, gain = %v, amount = %v;
		const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
		const until = Date.now() + 30000;
		const late = () => Date.now() > until;
		while (!late()) {
			if (window.cut.err) { await window.cut.set(amount); }
			if (window.cut.behind < delay / 44100 - 1e-6) { await sleep(20); continue; }
			// a second, and what the switch over takes
			const missed = window.cut.missed, end = window.tape.out.length + 400;
			while (window.tape.out.length < end && !late()) await sleep(20);
			await sleep(200); // the count of what was missed comes by its own way
			if (window.cut.missed !== missed || window.cut.err || window.tape.out.length < end) continue;
			let worst = 0;
			for (let c = 0; c < 2; c++) {
				const i = read('in', c), o = read('out', c);
				for (let n = end * 128 - 44100; n < end * 128; n++) worst = Math.max(worst, Math.abs(o[n] - gain * i[n - delay]));
			}
			return worst;
		}
		return -1;
	})()`, tapeJS, delay, gain, amount), &worst)
	if worst < 0 {
		t.Fatal("never a second in which the model kept up")
	}
	return worst
}

func TestVocalCutDelaysTheSoundAndTakesAwayWhatTheModelFinds(t *testing.T) {
	for _, c := range []struct {
		model        string
		amount, gain float64
	}{
		{"keep", 1, 1},
		{"all", 1, 0},
		{"all", 0.25, 0.75},
	} {
		page, _ := vocalModelPage(t, c.model)
		eval(t, page, `true`, nil)
		var ok bool
		await(t, page, startTones, &ok)
		setCut(t, page, c.amount)
		if got := cleanSecond(t, page, vocalDelay, c.gain, c.amount); got > 2e-3 {
			t.Errorf("%s at %v: off by %v from the input %d samples before, times %v", c.model, c.amount, got, vocalDelay, c.gain)
		}
		var behind float64
		eval(t, page, `window.cut.behind`, &behind)
		if want := vocalDelay / 44100.0; math.Abs(behind-want) > 1e-6 {
			t.Errorf("%s: behind = %v, want %v", c.model, behind, want)
		}
	}
}

func TestVocalCutOffAfterOnIsTheSoundAsItIs(t *testing.T) {
	page, _ := vocalModelPage(t, "all")
	var ok bool
	await(t, page, startTones, &ok)
	hearFor(t, page, 0.5)
	if got := lastSecondShort(t, page); got != 0 {
		t.Errorf("never on: differs by %v", got)
	}
	setCut(t, page, 1)
	waitForJS(t, page, `window.cut.behind > 0`, 30*time.Second)
	setCut(t, page, 0)
	hearFor(t, page, 1.5)
	got := lastSecond(t, page, 0, 1)
	if got.Error != 0 || got.Behind != 0 {
		t.Errorf("off again: differs by %v, behind %v", got.Error, got.Behind)
	}
}

func lastSecondShort(t *testing.T, page context.Context) float64 {
	t.Helper()
	var worst float64
	await(t, page, fmt.Sprintf(`(() => { %s
		let worst = 0;
		for (let c = 0; c < 2; c++) {
			const i = read('in', c), o = read('out', c);
			for (let n = 0; n < o.length; n++) worst = Math.max(worst, Math.abs(o[n] - i[n]));
		}
		return worst;
	})()`, tapeJS), &worst)
	return worst
}

// quietJS is whether the output has been silent for the last 20 blocks.
const quietJS = `window.tape.out.slice(-20).every((b) => b[0].every((v) => v === 0))`

// fire has the element say what has happened to it.
func fire(t *testing.T, page context.Context, name string, paused, ended bool) {
	t.Helper()
	eval(t, page, fmt.Sprintf(`(() => { window.element.paused = %t; window.element.ended = %t;
		window.element.dispatchEvent(new Event('%s')); return true; })()`, paused, ended, name), nil)
}

// A seek or another song drops what was kept back; a pause holds it.
func TestVocalCutFollowsTheElement(t *testing.T) {
	page, _ := vocalModelPage(t, "keep")
	var ok bool
	await(t, page, startTones, &ok)
	setCut(t, page, 1)
	full := fmt.Sprintf(`Math.abs(window.cut.behind - %v) < 1e-6`, vocalDelay/44100.0)
	filled := func() {
		t.Helper()
		var ok bool
		await(t, page, `(async () => {
			const until = Date.now() + 30000;
			while (Date.now() < until) {
				if (window.cut.err) await window.cut.set(1);
				if (`+full+`) return true;
				await new Promise((r) => setTimeout(r, 20));
			}
			return false;
		})()`, &ok)
		if !ok {
			t.Fatal("what is kept back never filled up")
		}
	}
	filled()
	hearFor(t, page, 0.2)
	for _, name := range []string{"seeking", "emptied", "loadstart"} {
		var from int
		eval(t, page, `window.tape.out.length`, &from)
		fire(t, page, name, false, false)
		// what was kept is gone: nothing comes out until as much has come in again
		waitForJS(t, page, fmt.Sprintf(`window.tape.out.slice(%d).filter((b) => b[0].every((v) => v === 0)).length > 100`, from), 30*time.Second)
		filled()
		hearFor(t, page, 0.2)
	}

	// a song that ran out is heard to its end, and the next follows
	var from int
	eval(t, page, `window.tape.out.length`, &from)
	eval(t, page, `(() => { const e = window.element;
		e.paused = e.ended = true; e.dispatchEvent(new Event('ended'));
		e.dispatchEvent(new Event('loadstart'));
		e.paused = e.ended = false; e.dispatchEvent(new Event('playing'));
		return true; })()`, nil)
	hearFor(t, page, 1.2)
	var silent int
	eval(t, page, fmt.Sprintf(`window.tape.out.slice(%d).filter((b) => b[0].every((v) => v === 0)).length`, from), &silent)
	if silent != 0 {
		t.Errorf("after the song ran out: %d silent blocks", silent)
	}

	fire(t, page, "pause", true, false)
	waitForJS(t, page, quietJS, 30*time.Second)
	hearFor(t, page, 0.3)
	var still bool
	eval(t, page, quietJS+" && "+full, &still)
	if !still {
		t.Error("paused: what was kept back is not held")
	}
	fire(t, page, "playing", false, false)
	waitForJS(t, page, `window.tape.out.slice(-20).some((b) => b[0].some((v) => Math.abs(v) > 0.3))`, 30*time.Second)

	// nothing follows, as at the end of the queue or before a video: once the
	// tail is out the model has nothing more to do
	for _, c := range []struct {
		name  string
		ended bool
	}{{"ended", true}, {"emptied", false}} {
		// a model given up on a busy machine passes the sound on, which says
		// nothing about resting: such a try is made again
		var how string
		for try := 0; how != "idle"; try++ {
			if try == 3 {
				t.Fatalf("after %s with nothing following: still running (%s)", c.name, how)
			}
			fire(t, page, "playing", false, false)
			setCut(t, page, 1)
			filled()
			fire(t, page, c.name, true, c.ended)
			await(t, page, `(async () => {
				const until = Date.now() + 30000;
				while (Date.now() < until && !window.cut.err) {
					if (window.cut.behind === 0 && `+quietJS+`) return 'idle';
					await new Promise((r) => setTimeout(r, 20));
				}
				return window.cut.err || 'timed out';
			})()`, &how)
		}
		hearFor(t, page, 1)
		var idle bool
		eval(t, page, `window.cut.behind === 0 && `+quietJS, &idle)
		if !idle {
			t.Errorf("after %s with nothing following: it started again", c.name)
		}
	}
}

// An element whose sound cannot be had has no voice cut, and says so.
func TestVocalCutOnAnElementThatFailed(t *testing.T) {
	page, e := vocalModelPage(t, "keep")
	eval(t, page, `(() => { const a = document.createElement('audio'); document.body.appendChild(a);
		window.__amtuiEQ = { ctx: null, graphs: new WeakMap(), failed: new WeakSet([a]) }; return true; })()`, nil)
	if err := e.SetVocalCut(1); err == nil {
		t.Error("failed element: no error")
	}
	if err := e.SetVocalCut(0); err != nil {
		t.Errorf("turning off: %v", err)
	}
	// and one whose graph cannot be made
	eval(t, page, `(() => { window.__amtuiEQ.failed = new WeakSet();
		AudioContext.prototype.createMediaElementSource = () => { throw new Error('taken'); }; return true; })()`, nil)
	if err := e.SetVocalCut(1); err == nil {
		t.Error("graph not made: no error")
	}
}

// A model that never answers is given up, and can be tried again.
func TestVocalCutWorkerThatNeverAnswers(t *testing.T) {
	page, e := vocalModelPage(t, "hang")
	eval(t, page, `(window.__amtuiVocal.wait = 500)`, nil)
	start := time.Now()
	if err := e.SetVocalCut(1); err == nil {
		t.Error("no error")
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("given up only after %v", took)
	}
	if err := e.SetVocalModel(fakeModel(t, "keep")); err != nil {
		t.Fatal(err)
	}
	if err := e.SetVocalCut(1); err != nil {
		t.Errorf("after a good model: %v", err)
	}
}

func TestVocalCutThatCannotKeepUpLeavesTheSound(t *testing.T) {
	page, _ := vocalModelPage(t, "slow")
	var ok bool
	await(t, page, startTones, &ok)
	setCut(t, page, 1)
	waitForJS(t, page, `window.cut.err !== ''`, 30*time.Second)
	hearFor(t, page, 1.5)
	got := lastSecond(t, page, 0, 1)
	if got.Error != 0 || got.Behind != 0 {
		t.Errorf("given up: differs by %v, behind %v", got.Error, got.Behind)
	}
	if got.Silent > 128 {
		t.Errorf("silent for %d samples", got.Silent)
	}
	setCut(t, page, 0)
	var why string
	eval(t, page, `window.cut.err`, &why)
	if why != "" {
		t.Errorf("switched off, the error stays: %q", why)
	}
}

func TestVocalCutWithoutAWorkingModel(t *testing.T) {
	page := vocalTestPage(t)
	e := &Engine{ctx: page}
	if err := e.SetVocalCut(1); err == nil {
		t.Error("no model set: no error")
	}
	if err := e.SetVocalCut(0); err != nil {
		t.Errorf("turning off without a model: %v", err)
	}
	if err := e.SetVocalModel(filepath.Join(t.TempDir(), "none"), "none", "none"); err == nil {
		t.Error("missing files: no error")
	}
	if err := e.SetVocalModel(fakeModel(t, "rubbish")); err != nil {
		t.Fatal(err)
	}
	// with a player on the page, so that the element has its graph
	eval(t, page, `(() => { document.body.appendChild(document.createElement('audio')); return true; })()`, nil)
	if err := e.SetEQ([10]int{1}); err != nil {
		t.Fatal(err)
	}
	if err := e.SetVocalCut(1); err == nil {
		t.Error("a model that does not load: no error")
	}
	// another try with a good one
	if err := e.SetVocalModel(fakeModel(t, "keep")); err != nil {
		t.Fatal(err)
	}
	if err := e.SetVocalCut(1); err != nil {
		t.Errorf("after a good model: %v", err)
	}
}

// The player changes its <audio> element with the track, and a reload forgets
// the graph: the next poll puts the cut back. State's position is what is heard.
func TestVocalCutFollowsThePlayer(t *testing.T) {
	page := vocalTestPage(t)
	installLifecyclePlayer(t, page, "visible", 2, false, "open", 1, true, 2, false)
	e := &Engine{ctx: page}
	newAudio := func() {
		eval(t, page, `(() => {
			const a = document.createElement('audio');
			document.body.appendChild(a);
			const before = window.__testQuery || (window.__testQuery = document.querySelector.bind(document));
			document.querySelector = (s) => s === 'audio' ? a : before(s);
			window.__testAudio = a;
			MusicKit.getInstance().currentPlaybackTime = 100;
			return true;
		})()`, nil)
	}
	newAudio()
	cut := func() float64 {
		var v float64
		eval(t, page, `(() => { const g = window.__amtuiEQ && window.__amtuiEQ.graphs.get(window.__testAudio); return g ? (g.vocal ? g.vocal.amount : 0) : -1; })()`, &v)
		return v
	}
	poll := func() State {
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	restored := func(what string, want float64) {
		t.Helper()
		poll()
		deadline := time.Now().Add(10 * time.Second)
		for cut() != want && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
			poll()
		}
		if got := cut(); got != want {
			t.Errorf("%s: cut = %v, want %v", what, got, want)
		}
	}
	set := func(v float64) {
		t.Helper()
		if err := e.SetVocalCut(v); err != nil {
			t.Fatal(err)
		}
	}

	set(0)
	poll()
	if got := cut(); got != -1 {
		t.Fatalf("off and never used: a graph was attached (cut %v)", got)
	}
	if err := e.SetVocalModel(fakeModel(t, "keep")); err != nil {
		t.Fatal(err)
	}
	set(0.7)
	if got := cut(); got != 0.7 {
		t.Fatalf("cut = %v, want 0.7", got)
	}
	if poll().EQ {
		t.Error("a graph for the cut alone counts as the equalizer: its gains would never be sent")
	}
	if err := e.SetEQ([10]int{3}); err != nil {
		t.Fatal(err)
	}
	if !poll().EQ || cut() != 0.7 {
		t.Errorf("with the equalizer on: EQ = %v, cut = %v", poll().EQ, cut())
	}

	eval(t, page, `(() => { window.__amtuiEQ.graphs.get(window.__testAudio).vocal.behind = 0.5; return true; })()`, nil)
	if got := poll().Pos; got != 99500*time.Millisecond {
		t.Errorf("Pos = %v with the sound half a second behind, want 99.5s", got)
	}
	eval(t, page, `(() => { window.__amtuiEQ.graphs.get(window.__testAudio).vocal.err = 'the vocal model cannot keep up'; return true; })()`, nil)
	if got := poll().VocalErr; got == "" {
		t.Error("VocalErr is empty")
	}

	newAudio()
	if st := poll(); st.EQ {
		t.Error("new element: EQ reported before it has its gains")
	}
	restored("new element", 0.7)

	eval(t, page, `(() => { delete window.__amtuiEQ; delete window.__amtuiVocal; return true; })()`, nil) // as a reload does
	newAudio()
	restored("after a reload", 0.7)

	set(5)
	if got := cut(); got != 1 {
		t.Errorf("5 is clamped to %v, want 1", got)
	}
	set(-2)
	if got := cut(); got != 0 {
		t.Errorf("-2 is clamped to %v, want 0", got)
	}
	set(math.NaN())
	if got := cut(); got != 0 {
		t.Errorf("NaN gives %v, want 0", got)
	}
}
