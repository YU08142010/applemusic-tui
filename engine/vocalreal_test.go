package engine

import (
	"fmt"
	"io/fs"
	"math"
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

// cpuSeconds is the processor time of everything this test has started.
func cpuSeconds() float64 {
	parent, ticks := map[int]int{}, map[int]float64{}
	dirs, _ := fs.Glob(os.DirFS("/proc"), "[0-9]*")
	for _, d := range dirs {
		b, err := os.ReadFile("/proc/" + d + "/stat")
		if err != nil {
			continue
		}
		f := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+2:]))
		pid, _ := strconv.Atoi(d)
		parent[pid], _ = strconv.Atoi(f[1])
		u, _ := strconv.ParseFloat(f[11], 64)
		s, _ := strconv.ParseFloat(f[12], 64)
		ticks[pid] = (u + s) / 100
	}
	sum := 0.0
	for pid, t := range ticks {
		for p := parent[pid]; p > 1; p = parent[p] {
			if p == os.Getpid() {
				sum += t
				break
			}
		}
	}
	return sum
}

// TestVocalCutRealModel runs the real model live and compares what comes out
// with what the same model made of the same sound offline. AMTUI_VOCAL_TEST_DIR
// holds models/umx-vocals.onnx, web/ (onnxruntime-web) and out/ with
// 1-original.wav, 3-open-unmix-stream.wav and 6-true-instrumental.wav.
func TestVocalCutRealModel(t *testing.T) {
	dir := os.Getenv("AMTUI_VOCAL_TEST_DIR")
	if dir == "" {
		t.Skip("AMTUI_VOCAL_TEST_DIR is not set")
	}
	files := http.StripPrefix("/out/", http.FileServer(http.Dir(filepath.Join(dir, "out"))))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", appleCSP)
		if strings.HasPrefix(r.URL.Path, "/out/") {
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<!doctype html>")
	}))
	defer srv.Close()
	page := vocalTestPage(t)
	if err := chromedp.Run(page, chromedp.Navigate(srv.URL)); err != nil {
		t.Fatal(err)
	}
	e := &Engine{ctx: page}
	start := time.Now()
	if err := e.SetVocalModel(filepath.Join(dir, "models/umx-vocals.onnx"),
		filepath.Join(dir, "web/ort.wasm.min.js"), filepath.Join(dir, "web/ort-wasm-simd-threaded.wasm")); err != nil {
		t.Fatal(err)
	}
	var why string
	await(t, page, `window.__amtuiVocal.prepare()`, &why)
	if why != "" {
		t.Fatal(why)
	}
	t.Logf("handing over and loading the model took %v", time.Since(start).Round(time.Millisecond))

	const seconds = 21
	var ok bool
	await(t, page, `(async () => {
		const ctx = window.ctx = new AudioContext({ sampleRate: 44100 });
		const load = async (name) => ctx.decodeAudioData(await (await fetch('/out/' + name)).arrayBuffer());
		window.refs = [await load('3-open-unmix-stream.wav'), await load('6-true-instrumental.wav')];
		const source = ctx.createBufferSource();
		source.buffer = await load('1-original.wav');
		window.first = [source.buffer.getChannelData(0).slice(), source.buffer.getChannelData(1).slice()];
		const code = '(' + (() => registerProcessor('tape', class extends AudioWorkletProcessor {
			process(inputs) {
				const copy = (i) => [0, 1].map((c) => inputs[i][c] ? inputs[i][c].slice() : new Float32Array(128));
				this.port.postMessage([copy(0), copy(1)]);
				return true;
			}
		})).toString() + ')()';
		await ctx.audioWorklet.addModule(URL.createObjectURL(new Blob([code], { type: 'text/javascript' })));
		const tape = new AudioWorkletNode(ctx, 'tape', { numberOfInputs: 2, channelCount: 2, channelCountMode: 'explicit' });
		window.tape = { in: [], out: [] };
		tape.port.onmessage = (e) => { window.tape.in.push(e.data[0]); window.tape.out.push(e.data[1]); };
		tape.connect(ctx.destination);
		const out = ctx.createGain();
		out.connect(tape, 0, 1);
		source.connect(tape, 0, 0);
		source.connect(out);
		window.cut = window.__amtuiVocal.graph(ctx, source, out, null);
		const why = await window.cut.set(1);
		if (why) throw new Error(why);
		source.start(ctx.currentTime + 0.1);
		return true;
	})()`, &ok)
	cpu, began := cpuSeconds(), time.Now()
	var took []float64
	for time.Since(began) < (seconds+1)*time.Second {
		time.Sleep(500 * time.Millisecond)
		var ms float64
		eval(t, page, `window.__amtuiVocal.took`, &ms)
		if ms > 0 {
			took = append(took, ms)
		}
	}
	load := (cpuSeconds() - cpu) / time.Since(began).Seconds()

	var got struct {
		Delay, Missed                               int
		Err                                         string
		Match, LaterMatch, Live, Offline, Unchanged float64
	}
	await(t, page, fmt.Sprintf(`(() => { %s
		const delay = %d, end = %d * 44100;
		const i = [read('in', 0), read('in', 1)], o = [read('out', 0), read('out', 1)];
		// where the source began, on the tape
		let t0 = 0;
		while (t0 < i[0].length && i[0][t0] === 0 && i[1][t0] === 0) t0++;
		const [off, inst] = window.refs.map((b) => [b.getChannelData(0), b.getChannelData(1)]);
		const db = (ref, est, from, to) => {
			let s = 0, n = 0;
			for (let c = 0; c < 2; c++) {
				for (let k = from; k < to; k++) {
					const r = ref(c, k), d = r - est(c, k);
					s += r * r; n += d * d;
				}
			}
			return 10 * Math.log10((s + 1e-9) / (n + 1e-9));
		};
		// line the recording up with the file by its first samples
		const first = window.first;
		let lead = 0;
		while (first[0][lead] === 0 && first[1][lead] === 0) lead++;
		const zero = t0 - lead;
		const from = delay + 4410, to = end - delay;
		const out = (c, k) => o[c][zero + delay + k];
		return {
			delay, missed: window.cut.missed, err: window.cut.err,
			match: db((c, k) => off[c][k], out, from, Math.min(to, 7 * 44100 - 4096)),
			laterMatch: db((c, k) => off[c][k], out, 7 * 44100 + 3 * 44100, to),
			live: db((c, k) => inst[c][k], out, from, to),
			offline: db((c, k) => inst[c][k], (c, k) => off[c][k], from, to),
			unchanged: db((c, k) => inst[c][k], (c, k) => first[c][k], from, to),
		};
	})()`, tapeJS, vocalDelay, seconds), &got)
	sum := 0.0
	worst := 0.0
	for _, v := range took {
		sum, worst = sum+v, math.Max(worst, v)
	}
	t.Logf("delay %d samples (%.3f s); missed %d; error %q", got.Delay, float64(got.Delay)/44100, got.Missed, got.Err)
	t.Logf("model per step: mean %.0f ms, worst seen %.0f ms (a step is 511 ms)", sum/float64(len(took)), worst)
	t.Logf("processor: %.0f%% of one core for all of the browser", 100*load)
	t.Logf("match with the offline result: first clip %.1f dB, after %.1f dB", got.Match, got.LaterMatch)
	t.Logf("SDR against the true instrumental: live %.2f dB, offline %.2f dB, untouched %.2f dB", got.Live, got.Offline, got.Unchanged)
	if got.Missed != 0 || got.Err != "" {
		t.Errorf("dropouts: %d samples, %q", got.Missed, got.Err)
	}
	// the live frames start where the cut did, not where the file does
	if got.Match < 15 {
		t.Errorf("the live result matches the offline one by only %.1f dB", got.Match)
	}
	if got.Live < got.Unchanged+3 {
		t.Errorf("the voice is hardly cut: %.2f dB from %.2f", got.Live, got.Unchanged)
	}
}
