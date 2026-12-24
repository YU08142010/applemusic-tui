package engine

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"
)

// vocalFiles are the model and the runtime that runs it, on this computer.
type vocalFiles struct{ model, ortJS, ortWasm string }

// each is the files by the names the page has for them. The runtime's loader
// lies beside its script, under onnxruntime-web's own name.
func (f vocalFiles) each() [4]struct{ name, path string } {
	mjs := filepath.Join(filepath.Dir(f.ortJS), "ort-wasm-simd-threaded.mjs")
	return [4]struct{ name, path string }{{"ort", f.ortJS}, {"mjs", mjs}, {"wasm", f.ortWasm}, {"model", f.model}}
}

// vocalChunk is how much of a file one message carries.
const vocalChunk = 3 << 20

// SetVocalModel names the Open-Unmix vocals model (ONNX) and the onnxruntime-web
// script and WebAssembly that run it (with its .mjs loader beside the script),
// and hands them to the page. A reloaded page is handed them again when the
// voice is to be cut.
func (e *Engine) SetVocalModel(model, ortJS, ortWasm string) error {
	files := vocalFiles{model, ortJS, ortWasm}
	for _, f := range files.each() {
		if _, err := os.Stat(f.path); err != nil {
			return fmt.Errorf("vocal model: %w", err)
		}
	}
	e.vocalMu.Lock()
	defer e.vocalMu.Unlock()
	e.mu.Lock()
	e.vocalFiles, e.vocalErr = files, ""
	e.mu.Unlock()
	return e.handVocalFiles(files)
}

// handVocalFiles gives the page the files, unless it has them. e.vocalMu is held.
func (e *Engine) handVocalFiles(files vocalFiles) error {
	tctx, cancel := context.WithTimeout(e.ctx, time.Minute)
	defer cancel()
	run := func(js string, out any) error {
		if err := chromedp.Run(tctx, chromedp.Evaluate(js, out)); err != nil {
			return fmt.Errorf("vocal model: %w", err)
		}
		return nil
	}
	var done bool
	if err := run(vocalPageJS, &done); err != nil {
		return err
	}
	if err := run(`window.__amtuiVocal.loaded`, &done); err != nil || done {
		return err
	}
	for _, f := range files.each() {
		b, err := os.ReadFile(f.path)
		if err != nil {
			return fmt.Errorf("vocal model: %w", err)
		}
		if err := run(fmt.Sprintf(`(() => { window.__amtuiVocal.files.%s = new Uint8Array(%d); return true; })()`, f.name, len(b)), &done); err != nil {
			return err
		}
		for at := 0; at < len(b); at += vocalChunk {
			part := base64.StdEncoding.EncodeToString(b[at:min(at+vocalChunk, len(b))])
			if err := run(fmt.Sprintf(`(() => {
				const s = atob('%s'), to = window.__amtuiVocal.files.%s;
				for (let i = 0; i < s.length; i++) to[%d + i] = s.charCodeAt(i);
				return true;
			})()`, part, f.name, at), &done); err != nil {
				return err
			}
		}
	}
	return run(`(window.__amtuiVocal.loaded = true)`, &done)
}

// SetVocalCut takes the singing voice away with the model: 0 is off, 1 all the
// model finds. It is kept over track changes and reloads. While on, the sound is
// about 0.8 s late, which State's position allows for. Videos are not touched.
func (e *Engine) SetVocalCut(amount float64) error {
	if !(amount > 0) { // NaN too
		amount = 0
	}
	amount = min(amount, 1)
	e.vocalMu.Lock()
	defer e.vocalMu.Unlock()
	e.mu.Lock()
	files := e.vocalFiles
	if amount > 0 && files == (vocalFiles{}) {
		e.mu.Unlock()
		return errors.New("no vocal model is set")
	}
	e.vocal, e.vocalErr = amount, ""
	e.mu.Unlock()
	err := e.applyVocal(amount, files)
	if err != nil && amount > 0 {
		e.mu.Lock()
		e.vocal, e.vocalErr = 0, err.Error()
		e.mu.Unlock()
	}
	return err
}

// applyVocal sets the playing element to the amount. e.vocalMu is held, e.mu is
// not: loading the model takes a while and the keys must keep working.
func (e *Engine) applyVocal(amount float64, files vocalFiles) error {
	tctx, cancel := context.WithTimeout(e.ctx, 30*time.Second)
	defer cancel()
	var why string
	if amount > 0 {
		if err := e.handVocalFiles(files); err != nil {
			return err
		}
		if err := chromedp.Run(tctx, chromedp.Evaluate(`window.__amtuiVocal.prepare()`, &why, awaitPromise)); err != nil {
			return fmt.Errorf("vocal model: %w", err)
		}
		if why != "" {
			return errors.New(why)
		}
	}
	js := fmt.Sprintf(audioGraphJS, fmt.Sprintf(`
    const V = window.__amtuiVocal;
    // off needs no graph of its own
    const had = window.__amtuiEQ && window.__amtuiEQ.graphs.get(audio);
    if (%[1]v === 0 && !(had && had.vocal)) return '';
    const g = graph();
    if (!g.vocal) g.vocal = V.graph(g.ctx, g.source, g.preamp, audio);
    return g.vocal.set(%[1]v);`, amount))
	var result any // "" from the cut, true when there is nothing to do yet
	if err := chromedp.Run(tctx, chromedp.Evaluate(js, &result, awaitPromise)); err != nil {
		return fmt.Errorf("vocal cut: %w", err)
	}
	switch r := result.(type) {
	case string:
		if r != "" {
			return errors.New(r)
		}
	case bool: // false is an element whose sound cannot be had
		if !r && amount > 0 {
			return errors.New("vocal cut: the player's sound cannot be processed")
		}
	}
	return nil
}

// restoreVocal puts the cut back on a new element or a reloaded page.
func (e *Engine) restoreVocal() {
	defer e.vocalBusy.Store(false)
	e.vocalMu.Lock()
	defer e.vocalMu.Unlock()
	e.mu.Lock()
	amount, files := e.vocal, e.vocalFiles
	e.mu.Unlock()
	if err := e.applyVocal(amount, files); err != nil && amount > 0 {
		e.mu.Lock()
		e.vocalErr = err.Error() // not tried again until asked for
		e.mu.Unlock()
	}
}

// audioGraphJS runs its %s with the <audio> element and graph(), which gives
// that element's Web Audio graph: a preamp GainNode (anti-clip headroom)
// feeding 10 BiquadFilterNodes (low/high shelf on the ends, peaking in between)
// into the destination, with the voice cut, once used, before the preamp. The
// AudioContext is shared (window.__amtuiEQ) but the graph is per-element, since
// createMediaElementSource can only be called once per element; a WeakMap keys
// the graph by element so a track change or reload reuses it instead of
// throwing. An element that failed once (already wired by someone else, Context
// creation blocked, …) is remembered and never retried, and gives false. Video plays in another
// element, so none of this reaches it. The context runs at the rate of Apple's
// songs, which is also the model's.
const audioGraphJS = `(() => {
  try {
    const audio = document.querySelector('audio');
    if (!audio) return true; // nothing to attach to yet — next poll retries
    if (window.__amtuiEQ && window.__amtuiEQ.failed.has(audio)) return false;
    const graph = () => {
      const state = window.__amtuiEQ || (window.__amtuiEQ = {
        ctx: null, graphs: new WeakMap(), failed: new WeakSet(),
      });
      if (!state.ctx) {
        state.ctx = new (window.AudioContext || window.webkitAudioContext)({ sampleRate: 44100 });
      }
      const ctx = state.ctx;
      if (ctx.state === 'suspended') ctx.resume().catch(() => {});
      let g = state.graphs.get(audio);
      if (g) return g;
      const freqs = [32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000];
      const source = ctx.createMediaElementSource(audio);
      const preamp = ctx.createGain();
      const filters = freqs.map((f, i) => {
        const filt = ctx.createBiquadFilter();
        filt.frequency.value = f;
        filt.Q.value = 1.41;
        filt.type = i === 0 ? 'lowshelf' : i === freqs.length - 1 ? 'highshelf' : 'peaking';
        return filt;
      });
      let node = source;
      for (const n of [preamp, ...filters]) {
        node.connect(n);
        node = n;
      }
      node.connect(ctx.destination);
      g = { ctx, source, preamp, filters, vocal: null, eq: false };
      state.graphs.set(audio, g);
      return g;
    };
    %s
    return true;
  } catch (e) {
    const audio = document.querySelector('audio');
    if (audio && window.__amtuiEQ) window.__amtuiEQ.failed.add(audio);
    window.__amtuiErr = 'eq: ' + ((e && e.message) || e);
    return false;
  }
})()`
