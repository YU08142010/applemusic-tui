package engine

// vocalPageJS is what the page runs to take the voice away with the Open-Unmix
// model: window.__amtuiVocal. The sound goes through an AudioWorklet, which
// keeps it back long enough for a Worker to run the model on it (STFT, mask,
// inverse STFT). The two talk over their own channel, so the page's main thread
// is not in the way. Both are made from blobs, and the model and the runtime are
// handed over as bytes: the page's policy lets nothing else be loaded.
const vocalPageJS = `(() => {
  if (window.__amtuiVocal) return true;

  // Runs in the AudioWorklet. Off, the sound passes as it is. On, it comes out
  // DELAY samples late with the voice taken away; where the model has not got
  // to yet it comes out late and unchanged.
  const worklet = () => {
    const DELAY = 36 * 1024, SIZE = 1 << 18, AT = SIZE - 1, SEND = 1024;
    const RAMP = 1 / (0.05 * sampleRate);
    class Vocal extends AudioWorkletProcessor {
      constructor() {
        super();
        const ring = () => [new Float32Array(SIZE), new Float32Array(SIZE)];
        this.dry = ring();
        this.inst = ring();
        this.gen = 0;
        this.on = false;
        this.held = false;
        this.tail = 0; // samples left to play of a song that ran out
        this.seq = 0; // which running out the page last told of
        this.amount = 0;
        this.want = 0;
        this.mix = 0; // 0 the live sound, 1 the delayed one
        this.volume = 1;
        this.since = 0;
        this.reset();
        this.port.onmessage = (e) => {
          const m = e.data;
          if (m.worker) {
            this.worker = m.worker;
            this.worker.onmessage = (e) => this.take(e.data);
            this.worker.postMessage({ reset: true, gen: this.gen });
            return;
          }
          if (m.amount !== undefined) {
            if (m.amount > 0) {
              if (!this.on && this.mix === 0) { this.reset(); this.amount = m.amount; }
              this.on = true;
              this.want = m.amount;
              this.missed = 0;
            } else {
              this.on = false;
            }
          }
          if (m.volume !== undefined) this.volume = m.volume;
          if (m.held !== undefined) { this.held = m.held; this.tail = 0; }
          if (m.ended) {
            this.held = false;
            this.tail = DELAY;
            this.seq = m.seq;
            this.old = this.mix > 0 ? Math.min(this.n, DELAY) : 0;
          }
          if (m.flush) this.reset();
          this.report();
        };
      }

      reset() {
        this.n = 0; // samples taken in
        this.ready = 0; // samples the model has given back
        this.gen++;
        this.filled = 0;
        this.send = [new Float32Array(SEND), new Float32Array(SEND)];
        this.missed = 0;
        this.counted = 0;
        this.old = 0; // samples yet to be heard of a song that ran out
        if (this.worker) this.worker.postMessage({ reset: true, gen: this.gen });
      }

      take(m) {
        if (m.fail) return this.fail(m.fail);
        if (m.gen !== this.gen) return;
        for (let c = 0; c < 2; c++) {
          for (let i = 0; i < m.out[c].length; i++) this.inst[c][(m.start + i) & AT] = m.out[c][i];
        }
        this.ready = m.start + m.out[0].length;
      }

      fail(why) {
        if (!this.on) return;
        this.on = false;
        this.port.postMessage({ fail: why });
      }

      report() {
        this.port.postMessage({
          behind: this.on && this.mix > 0 ? Math.min(this.n, DELAY) / sampleRate : 0,
          missed: this.total | 0,
          old: this.old / sampleRate, held: this.held, seq: this.seq,
        });
      }

      process(inputs, outputs) {
        const input = inputs[0], out = outputs[0];
        const left = input[0], right = input[1] || input[0];
        const length = out[0].length;
        this.since += length;
        if (!this.on && this.mix === 0) {
          if (left) { out[0].set(left); if (out[1]) out[1].set(right); }
          return true;
        }
        // While the player rests, what is kept back waits for it.
        if (!this.held) {
          for (let i = 0; i < length; i++) {
            const live = [left ? left[i] : 0, right ? right[i] : 0];
            const n = this.n, p = n - DELAY;
            if (this.on && n >= DELAY && this.ready > 0) this.mix = Math.min(1, this.mix + RAMP);
            else if (!this.on) this.mix = Math.max(0, this.mix - RAMP);
            if (this.amount < this.want) this.amount = Math.min(this.want, this.amount + RAMP);
            else if (this.amount > this.want) this.amount = Math.max(this.want, this.amount - RAMP);
            const made = p >= 0 && p < this.ready;
            if (p >= 0 && !made && this.on && this.mix > 0) { this.missed++; this.total = (this.total | 0) + 1; }
            for (let c = 0; c < 2; c++) {
              this.dry[c][n & AT] = live[c];
              this.send[c][this.filled] = live[c];
              let wet = 0;
              if (p >= 0) {
                wet = this.dry[c][p & AT];
                if (made) wet += this.amount * (this.inst[c][p & AT] - wet);
              }
              if (out[c]) out[c][i] = live[c] + this.mix * (wet - live[c]);
            }
            this.n++;
            if (++this.filled === SEND) {
              this.filled = 0;
              if (this.worker && this.on) {
                this.worker.postMessage({ gen: this.gen, volume: this.volume, in: this.send });
              }
            }
          }
          // more than a second unmade in ten is a model that cannot keep up,
          // and so is one that gives nothing at all
          if (this.missed > sampleRate || (this.ready === 0 && this.n > DELAY + 4 * sampleRate)) {
            this.fail('the vocal model cannot keep up');
          }
          this.counted += length;
          if (this.counted > 10 * sampleRate) { this.counted = 0; this.missed = 0; }
          if (this.old > 0 && (this.old -= length) <= 0) { this.old = 0; this.report(); }
          // the end has been heard and nothing followed: the model can rest
          if (this.tail > 0 && (this.tail -= length) <= 0) {
            this.reset();
            this.held = true;
            this.report();
          }
        }
        if (this.since >= 2048) { this.since = 0; this.report(); }
        return true;
      }
    }
    registerProcessor('amtui-vocal', Vocal);
  };

  // Runs in the Worker, after the runtime (ort).
  const worker = () => {
    const N = 4096, HOP = 1024, BINS = N / 2 + 1, FRAMES = 256, STEP = 22;
    const RING = 1 << 17, AT = RING - 1;
    const window_ = new Float32Array(N).map((_, i) => 0.5 - 0.5 * Math.cos(2 * Math.PI * i / N));
    const cos = new Float64Array(N / 2), sin = new Float64Array(N / 2), rev = new Uint16Array(N);
    for (let i = 0; i < N / 2; i++) { cos[i] = Math.cos(2 * Math.PI * i / N); sin[i] = Math.sin(2 * Math.PI * i / N); }
    for (let i = 1; i < N; i++) rev[i] = (rev[i >> 1] >> 1) | ((i & 1) ? N >> 1 : 0);
    // sign -1 forward, 1 back (not scaled)
    const fft = (re, im, sign) => {
      for (let i = 0; i < N; i++) {
        const j = rev[i];
        if (j > i) {
          let t = re[i]; re[i] = re[j]; re[j] = t;
          t = im[i]; im[i] = im[j]; im[j] = t;
        }
      }
      for (let size = 2; size <= N; size *= 2) {
        const half = size / 2, stride = N / size;
        for (let i = 0; i < N; i += size) {
          for (let k = 0; k < half; k++) {
            const wr = cos[k * stride], wi = sign * sin[k * stride];
            const a = i + k, b = a + half;
            const r = re[b] * wr - im[b] * wi, m = re[b] * wi + im[b] * wr;
            re[b] = re[a] - r; im[b] = im[a] - m;
            re[a] += r; im[a] += m;
          }
        }
      }
    };

    let session = null, running = Promise.resolve();
    const stream = (port) => {
      const two = (n, T) => [new (T || Float32Array)(n), new (T || Float32Array)(n)];
      let s = null;
      const fresh = (gen) => ({
        gen, count: 0, frame: 0, volume: 1,
        in: two(RING), sum: two(RING, Float64Array), weight: new Float64Array(RING),
        history: new Float32Array(FRAMES * 2 * BINS),
      });
      const step = async (s) => {
        const first = s.frame, re = [], im = [];
        for (let f = first; f < first + STEP; f++) {
          const slot = (f % FRAMES) * 2 * BINS;
          for (let c = 0; c < 2; c++) {
            const r = new Float64Array(N), m = new Float64Array(N);
            for (let i = 0; i < N; i++) {
              const at = f * HOP - N / 2 + i;
              r[i] = at >= 0 ? s.in[c][at & AT] * window_[i] : 0;
            }
            fft(r, m, -1);
            re.push(r); im.push(m);
            // the volume is taken off again: the model knows songs at theirs
            for (let b = 0; b < BINS; b++) s.history[slot + c * BINS + b] = Math.hypot(r[b], m[b]) / s.volume;
          }
        }
        const last = first + STEP - 1;
        const x = new Float32Array(2 * BINS * FRAMES);
        for (let t = 0; t < FRAMES; t++) {
          const f = last - (FRAMES - 1) + t;
          if (f < 0) continue;
          const slot = (f % FRAMES) * 2 * BINS;
          for (let c = 0; c < 2; c++) {
            for (let b = 0; b < BINS; b++) x[(c * BINS + b) * FRAMES + t] = s.history[slot + c * BINS + b];
          }
        }
        const began = performance.now();
        const result = await session.run({ x: new ort.Tensor('float32', x, [1, 2, BINS, FRAMES]) });
        const took = performance.now() - began;
        const y = result.y.data;
        for (let f = first; f <= last; f++) {
          const t = FRAMES - 1 - (last - f), slot = (f % FRAMES) * 2 * BINS;
          for (let c = 0; c < 2; c++) {
            const r = re[(f - first) * 2 + c], m = im[(f - first) * 2 + c];
            for (let b = 0; b < BINS; b++) {
              const v = y[(c * BINS + b) * FRAMES + t];
              const rest = Math.max(s.history[slot + c * BINS + b] - v, 0);
              const mask = (rest * rest + 1e-10) / (rest * rest + v * v + 2e-10);
              r[b] *= mask; m[b] *= mask;
              if (b > 0 && b < N / 2) { r[N - b] = r[b]; m[N - b] = -m[b]; }
            }
            fft(r, m, 1);
            for (let i = 0; i < N; i++) {
              const at = f * HOP - N / 2 + i;
              if (at >= 0) s.sum[c][at & AT] += r[i] / N * window_[i];
            }
          }
          for (let i = 0; i < N; i++) {
            const at = f * HOP - N / 2 + i;
            if (at >= 0) s.weight[at & AT] += window_[i] * window_[i];
          }
        }
        // what no later frame reaches is done
        const from = Math.max(0, first * HOP - N / 2), to = (last + 1) * HOP - N / 2;
        const out = two(to - from);
        for (let at = from; at < to; at++) {
          const w = Math.max(s.weight[at & AT], 1e-8);
          for (let c = 0; c < 2; c++) { out[c][at - from] = s.sum[c][at & AT] / w; s.sum[c][at & AT] = 0; }
          s.weight[at & AT] = 0;
        }
        s.frame += STEP;
        return { gen: s.gen, start: from, out, took };
      };
      const work = () => {
        running = running.then(async () => {
          const at = s;
          // every frame of the step must have its sound
          while (at === s && at.count >= (at.frame + STEP - 1) * HOP + N / 2) {
            const done = await step(at);
            if (at !== s) return;
            port.postMessage(done, [done.out[0].buffer, done.out[1].buffer]);
            postMessage({ took: done.took });
          }
        }).catch((e) => port.postMessage({ fail: 'vocal model: ' + ((e && e.message) || e) }));
      };
      port.onmessage = (e) => {
        const m = e.data;
        if (m.reset) { s = fresh(m.gen); return; }
        if (!s || m.gen !== s.gen) return;
        s.volume = Math.max(0.05, m.volume);
        const n = m.in[0].length;
        for (let c = 0; c < 2; c++) {
          for (let i = 0; i < n; i++) s.in[c][(s.count + i) & AT] = m.in[c][i];
        }
        s.count += n;
        work();
      };
    };

    onmessage = async (e) => {
      const m = e.data;
      if (m.port) return stream(m.port);
      try {
        ort.env.wasm.numThreads = 1; // the page is not cross-origin isolated
        ort.env.wasm.wasmPaths = { mjs: m.mjs }; // a blob, as the policy allows
        ort.env.wasm.wasmBinary = m.wasm;
        session = await ort.InferenceSession.create(new Uint8Array(m.model), { executionProviders: ['wasm'] });
        postMessage({ ready: true });
      } catch (e) {
        postMessage({ error: 'vocal model: ' + ((e && e.message) || e) });
      }
    };
  };

  const blob = (parts) => URL.createObjectURL(new Blob(parts, { type: 'text/javascript' }));
  const modules = new WeakMap(); // each context loads the worklet once

  const V = window.__amtuiVocal = {
    files: {}, loaded: false, error: '', took: 0,
    wait: 20000, // ms the Worker has to load the model
    tail: null, // of a song that ran out, what is yet to be heard

    heard() {
      const t = V.tail;
      if (!t) return null;
      // a graph no longer heard from holds nothing back
      if (!t.held && Date.now() - t.at > 2000) return (V.tail = null);
      return { left: t.left, held: t.held };
    },

    // Something was chosen: it shows at once.
    choose() { V.tail = null; },

    // Starts the Worker on the handed files; "" when the model is ready.
    prepare() {
      if (V.started) return V.started;
      V.error = '';
      V.started = new Promise((resolve) => {
        // the files are handed over again for another try
        let timer;
        const fail = (why) => {
          clearTimeout(timer);
          if (V.worker) V.worker.terminate();
          Object.assign(V, { error: why, worker: null, started: null, loaded: false, files: {} });
          resolve(why);
        };
        try {
          const w = V.worker = new Worker(blob([V.files.ort, '\n;(', worker.toString(), ')()']));
          w.onmessage = (e) => {
            if (e.data.ready) { clearTimeout(timer); resolve(''); }
            else if (e.data.error) fail(e.data.error);
            else if (e.data.took) V.took = e.data.took;
          };
          w.onerror = (e) => fail('vocal model: ' + (e.message || 'the worker failed'));
          const wasm = V.files.wasm.buffer, model = V.files.model.buffer;
          const mjs = blob([V.files.mjs]);
          w.postMessage({ mjs, wasm, model }, [wasm, model]);
          V.files = {};
          timer = setTimeout(() => fail('vocal model: the worker did not answer'), V.wait);
        } catch (e) { fail('vocal model: ' + ((e && e.message) || e)); }
      });
      return V.started;
    },

    // What takes the voice out of source on its way to out, which it is already
    // connected to. Nothing changes until it is first switched on. element is
    // what plays source, if anything does.
    graph(ctx, source, out, element) {
      let node = null, linked = null, attaching = null, ended = false, tail = null, seq = 0;
      const forget = () => { if (V.tail === tail) V.tail = null; tail = null; };
      // the node and the Worker talk over a channel of their own
      const link = () => {
        const channel = new MessageChannel();
        linked = V.worker;
        linked.postMessage({ port: channel.port1 }, [channel.port1]);
        node.port.postMessage({ worker: channel.port2 }, [channel.port2]);
      };
      const post = (m) => { if (node) node.port.postMessage(m); };
      const flush = () => { vocal.behind = 0; forget(); post({ flush: true }); };
      const volume = () => post({ volume: element.muted ? 1 : element.volume });
      const attach = async () => {
        if (!modules.has(ctx)) modules.set(ctx, ctx.audioWorklet.addModule(blob(['(', worklet.toString(), ')()'])));
        await modules.get(ctx);
        const made = new AudioWorkletNode(ctx, 'amtui-vocal', {
          numberOfInputs: 1, numberOfOutputs: 1, outputChannelCount: [2],
          channelCount: 2, channelCountMode: 'explicit',
        });
        made.port.onmessage = (e) => {
          if (e.data.fail) { vocal.err = e.data.fail; vocal.behind = 0; forget(); return; }
          if (tail && V.tail === tail && e.data.seq === tail.seq) {
            Object.assign(tail, { left: e.data.old, held: e.data.held, at: Date.now() });
            if (!(tail.left > 0)) forget();
          }
          vocal.behind = e.data.behind;
          vocal.missed = e.data.missed;
        };
        made.connect(out);
        source.connect(made);
        source.disconnect(out);
        node = made;
        link();
        if (!element || !element.addEventListener) return;
        const on = (name, f) => element.addEventListener(name, f);
        on('seeking', flush);
        // another song, or none if the element is left resting, as for a video;
        // but one that ran out is heard to its end first
        const other = () => { if (!ended) { flush(); post({ held: !!element.paused }); } };
        on('emptied', other);
        on('loadstart', other);
        on('ended', () => {
          ended = true;
          seq++;
          // said here at once: the player may be on the next song by the next poll
          if (vocal.behind > 0) tail = V.tail = { left: vocal.behind, held: false, at: Date.now(), seq };
          post({ ended: true, seq });
        });
        on('pause', () => { if (!element.ended) post({ held: true }); });
        on('play', () => { ended = false; post({ held: false }); });
        on('playing', () => { ended = false; post({ held: false }); });
        on('volumechange', volume);
        post({ held: !!element.paused });
        volume();
      };
      const vocal = {
        amount: 0, behind: 0, missed: 0, err: '',
        // Resolves to "" or why it cannot be done.
        async set(amount) {
          vocal.amount = amount;
          vocal.err = '';
          if (amount > 0) {
            try {
              const why = await V.prepare();
              if (why) return (vocal.err = why);
              if (!attaching) attaching = attach();
              await attaching;
              if (linked !== V.worker) link(); // a new Worker since
            } catch (e) {
              attaching = null;
              return (vocal.err = 'vocal model: ' + ((e && e.message) || e));
            }
          } else {
            vocal.behind = 0;
            forget();
          }
          post({ amount: vocal.amount }); // what was asked for last
          return '';
        },
      };
      return vocal;
    },
  };
  return true;
})()`
