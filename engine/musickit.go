package engine

import "fmt"

// MusicKit JS snippets evaluated in the music.apple.com page context.
// Action snippets end with `return true` so Evaluate always has a value.

const stateJS = `(async () => {
  const mk = MusicKit.getInstance();
  const err = window.__amtuiErr || '';
  window.__amtuiErr = '';
  const fmt = (x) => {
    const a = (x && x.attributes) || {};
    return {
      id: String((x && x.id) || (a.playParams && a.playParams.id) || ''),
      title: a.name || '',
      artist: a.artistName || '',
      album: a.albumName || '',
      durMs: a.durationInMillis || 0,
      // Template URL with {w}/{h} placeholders; the Go side picks the size.
      art: (a.artwork && a.artwork.url) || '',
    };
  };
  const q = mk.queue;
  const mip = (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
  const cp = mip && mip._currentPlayer;
  const audio = document.querySelector('audio');
  const buffer = cp && cp._buffer;
  const mediaSource = buffer && buffer.mediaSource;
  const hasSourceBuffer = !!(
    mediaSource &&
    mediaSource.sourceBuffers &&
    mediaSource.sourceBuffers.length > 0
  );
  const initializing = !!(
    (cp && cp._deferredPlay) ||
    (mk.nowPlayingItem && mk.playbackState === 1) ||
    (mk.nowPlayingItem && audio && !audio.paused && audio.readyState < 2)
  );
  const mseFullyUsable = !!(
    mediaSource &&
    hasSourceBuffer &&
    (mediaSource.readyState === 'ended' || buffer.isFullyBuffered === true)
  );
  // Raw/non-MSE assets have no MediaSource. playbackState plus HAVE_FUTURE_DATA
  // is the safe fallback; an MSE pipeline without attached data stays below it.
  const nonMSEReady = !mediaSource;
  const engineReady = !!(
    mk.playbackState === 2 &&
    audio &&
    audio.readyState >= 3 &&
    !(cp && cp._deferredPlay) &&
    (mseFullyUsable || nonMSEReady)
  );
  const hiddenStall = !!(
    document.visibilityState === 'hidden' &&
    initializing &&
    mk.playbackState !== 2 &&
    cp &&
    cp._deferredPlay &&
    mediaSource &&
    mediaSource.readyState === 'closed' &&
    !hasSourceBuffer &&
    audio &&
    audio.readyState === 0
  );
  // A direct jump leaves nowPlayingItem empty for a moment; show where it is
  // headed instead of "nothing playing".
  const jumping = window.__amtuiJumpRunning &&
    (window.__amtuiJumpQueue | 0) === (window.__amtuiPlayGeneration | 0);
  const headed = jumping && q && q.items[window.__amtuiJumpTarget];
  const now = headed || mk.nowPlayingItem;
  // Until the player gets there, its position belongs to the track being left.
  const leaving = !!headed && headed !== mk.nowPlayingItem;
  return JSON.stringify({
    err,
    // A session can die mid-run; the UI watches this to re-run the login flow.
    authed: mk.isAuthorized === true,
    playing: window.__amtuiSeekSilent ? !!window.__amtuiSeekResume : mk.playbackState === 2,
    initializing,
    engineReady,
    hiddenStall,
    eq: !!(window.__amtuiEQ && audio && window.__amtuiEQ.graphs.has(audio)),
    pos: leaving ? 0 : window.__amtuiSeekRunning ? window.__amtuiSeekTarget : mk.currentPlaybackTime || 0,
    dur: leaving ? fmt(headed).durMs / 1000 : mk.currentPlaybackDuration || 0,
    volume: Math.round((mk.volume || 0) * 100),
    shuffle: (mk.shuffleMode || 0) === 1,
    repeat: mk.repeatMode || 0,
    now: now ? fmt(now) : null,
    queuePos: headed ? window.__amtuiJumpTarget : q ? q.position : -1,
    queue: q ? q.items.slice(0, 200).map(fmt) : [],
  });
})()`

// accountJS reads who is signed in. The social profile is the only place Apple
// puts a name — /v1/me/account carries an avatar and nothing else — and a user
// who never created one has no profile, which is not an error, just no name.
const accountJS = `(async () => {
  const mk = MusicKit.getInstance();
  const first = async (path) => {
    try {
      const r = await mk.api.music(path);
      const d = r && r.data && r.data.data;
      return (d && d[0]) || null;
    } catch (e) {
      return null;
    }
  };
  const profile = await first('/v1/me/social-profile');
  const store = await first('/v1/me/storefront');
  const pa = (profile && profile.attributes) || {};
  const sa = (store && store.attributes) || {};
  return JSON.stringify({
    name: pa.name || '',
    handle: pa.handle || '',
    storefront: sa.name || '',
    country: (store && store.id) || mk.storefrontId || '',
  });
})()`

// unauthorize() drops the MusicKit user token. It is fired rather than awaited
// for the same reason as every other action here; SignOut waits on isAuthorized.
const signOutJS = `(() => { MusicKit.getInstance().unauthorize(); return true; })()`

// Actions are fire-and-forget: MusicKit promises sometimes never resolve
// (awaiting them held the engine mutex until the 10s deadline), and the
// 500ms state poll picks up the real result anyway. Rejections are recorded
// in window.__amtuiErr and surfaced by the next state poll.

// trap(name) attaches a rejection recorder to a promise.
const trapJS = `const trap = (name) => (p) => { if (p && p.catch) p.catch((e) => { window.__amtuiErr = name + ': ' + ((e && e.message) || e); }); };`

// MusicKit action promises can remain pending after the action has succeeded.
// Wait for observable state instead: cold DRM setup to finish, audio to
// play/pause, or the queue position to move.
const playerWaitJS = `
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const mipOf = (mk) => (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
  const cpOf = (mk) => {
    const mip = mipOf(mk);
    return mip && mip._currentPlayer;
  };
  const waitFor = async (condition, timeout, label) => {
    const deadline = Date.now() + timeout;
    while (!condition()) {
      if (Date.now() >= deadline) throw new Error('timeout waiting for ' + label);
      await sleep(25);
    }
  };
  const waitForColdStart = (mk) =>
    waitFor(() => {
      const cp = cpOf(mk);
      return !cp || !cp._deferredPlay;
    }, 30000, 'initial Apple Music playback');
`

// Pause and resume only through MusicKit so its PlayActivity state stays in
// sync. During the first DRM load, wait for _deferredPlay instead of starting
// overlapping operations. Never await play/pause promises themselves.
const playPauseJS = `(() => {
  ` + trapJS + playerWaitJS + `
  const mk = MusicKit.getInstance();
  const el = document.querySelector('audio');
  const playing = mk.playbackState === 2 && (!el || !el.paused);
  // During a silent seek the player looks paused to the user.
  if (window.__amtuiSeekSilent) {
    window.__amtuiSeekResume = !window.__amtuiSeekResume;
    return true;
  }
  if (window.__amtuiTransportRunning) return true;
  window.__amtuiTransportRunning = true;
  const toggle = async () => {
    try {
      await waitForColdStart(mk);
      const mip = mipOf(mk);
      const cp = cpOf(mk);
      if (playing) {
        if (cp && cp.pause) trap('pause')(cp.pause());
        else if (mip && mip.pause) trap('pause')(mip.pause());
        else if (mk.pause) trap('pause')(mk.pause());
        else if (el) el.pause();
        await waitFor(() => {
          const audio = document.querySelector('audio');
          return !audio || audio.paused || mk.playbackState !== 2;
        }, 3000, 'pause');
        return;
      }

      const started = () => {
        const audio = document.querySelector('audio');
        return !!audio && !audio.paused && audio.readyState >= 2;
      };
      // startPlaying may already be completing the cold start.
      if (started()) return;
      if (cp && cp.play) trap('resume')(cp.play(true));
      else if (mip && mip.play) trap('resume')(mip.play());
      else trap('resume')(mk.play());
      await waitFor(started, 3000, 'resume');
    } finally {
      window.__amtuiTransportRunning = false;
    }
  };
  trap(playing ? 'pause' : 'resume')(toggle());
  return true;
})()`

// autoplayJS applies the infinity autoplay setting: when on, MusicKit appends
// recommended tracks behind the queue (the web player's ∞). It is written even
// when off, because MusicKit keeps the last value it was given. playItemJS
// reapplies it before every new queue.
const autoplayJS = `(() => {
  window.__amtuiAutoplay = %t;
  try { MusicKit.getInstance().autoplayEnabled = window.__amtuiAutoplay; } catch (e) {}
  return true;
})()`

func autoplayScript(on bool) string { return fmt.Sprintf(autoplayJS, on) }

// The player throws away audio behind the position, and while paused it ignores
// a seek to anything it no longer holds. Such a seek is made by playing muted,
// seeking, and pausing again. Calls arriving meanwhile only move the target.
const seekJS = `(() => {
  ` + trapJS + playerWaitJS + `
  const mk = MusicKit.getInstance();
  window.__amtuiSeekTarget = %f;
  if (window.__amtuiSeekRunning) return true;
  window.__amtuiSeekRunning = true;
  const item = () => mk.nowPlayingItem && mk.nowPlayingItem.id;
  const held = (el, t) => {
    const b = el.buffered;
    for (let i = 0; i < b.length; i++) {
      if (t >= b.start(i) - 0.5 && t <= b.end(i)) return true;
    }
    return b.length === 0;
  };
  // MusicKit sometimes drops the audio around its old position and then never
  // moves, saying it is playing all the while. Moving the element itself into
  // what it kept finishes the seek.
  const stranded = (a) => {
    const b = a.buffered;
    if (a.seeking || !b.length) return false;
    for (let i = 0; i < b.length; i++) {
      if (a.currentTime >= b.start(i) - 0.1 && a.currentTime <= b.end(i)) return false;
    }
    return true;
  };
  // There is no event for "done": the position moves before the seek is over
  // (a pause is lost until then), and audio can still be dropped afterwards. So
  // it has to look right for a moment.
  const arrive = (audio, to, started) => {
    let good = 0, bad = 0;
    return waitFor(() => {
      if (item() !== started) return true;
      const now = Date.now();
      if (audio && stranded(audio)) {
        good = 0;
        bad = bad || now;
        if (now - bad > 150 && held(audio, to)) {
          audio.currentTime = Math.max(to, audio.buffered.start(0) + 0.05);
          bad = 0;
        }
        return false;
      }
      bad = 0;
      const there = mk.currentPlaybackTime - to > -1.5 && mk.currentPlaybackTime - to < 2.5 &&
        mk.playbackState !== 6 && !(audio && audio.seeking);
      good = there ? good || now : 0;
      // a position already replaced by a newer one need not be watched
      return there && (window.__amtuiSeekTarget !== to || now - good >= 200);
    }, 30000, 'seek'); // the player itself can take well over ten seconds
  };
  // The player's buffer holds minutes of audio ahead and is then full. Its own
  // seek only drops what is behind the target, so audio from further back does
  // not fit, and it gives up until playback has moved on ten seconds. Emptying
  // the buffer right there avoids that. It cannot be done any earlier:
  // seekToTime starts late, and loading would have refilled the room by then.
  const patchBuffer = () => {
    const cp = cpOf(mk);
    const proto = cp && cp._buffer && Object.getPrototypeOf(cp._buffer);
    if (!proto || proto.__amtuiSeek || typeof proto.seek !== 'function' ||
      typeof proto.isTimeBuffered !== 'function') return;
    const real = proto.__amtuiSeek = proto.seek;
    // whether t is in the stretch of audio that is being heard
    const near = (buffer, t) => {
      const at = Math.min(t, buffer.duration) + (buffer.currentTimestampOffset || 0);
      const now = buffer.element.currentTime;
      const b = buffer.sourceBuffer.buffered;
      for (let i = 0; i < b.length; i++) {
        if (at >= b.start(i) && at <= b.end(i) && now >= b.start(i) - 0.5 && now <= b.end(i) + 0.5) return true;
      }
      return false;
    };
    proto.seek = function (t) {
      const sb = this.sourceBuffer;
      const empty = sb && !sb.updating && sb.buffered.length && !near(this, +t);
      if (empty) {
        this.isAtEndOfStream = false;
        this.isFullyBuffered = false;
        this.isOverBufferLimit = false;
        this.segmentIndexToFetch = -1; // drops what is still being fetched
        sb.remove(0, Infinity); // the real seek waits for this
      }
      const before = this.seekWhenUpdated;
      const result = real.call(this, t);
      // A put off seek is run by a handler that then forgets whatever is put
      // off, including this very seek if it had to wait again. Put it back.
      const later = this.seekWhenUpdated;
      // Not the one being run right now, which is still booked at this point.
      if (later && later !== before) queueMicrotask(() => { this.seekWhenUpdated = this.seekWhenUpdated || later; });
      return result;
    };
  };
  // The player loses a pause asked for while it is still busy with a seek, so
  // it is asked until it stays paused.
  const pauseAgain = () => {
    let since = 0, asked = 0;
    return waitFor(() => {
      const now = Date.now();
      if (mk.playbackState === 3) {
        since = since || now;
        return now - since >= 150;
      }
      since = 0;
      if (mk.playbackState === 2 && now - asked >= 300) {
        asked = now;
        trap('seek')(mk.pause());
      }
      return false;
    }, 3000, 'seek');
  };
  const seek = async () => {
    const started = item();
    const element = () => document.getElementById('apple-music-player') || document.querySelector('audio');
    // Seeking while paused stays unheard and ends paused, whatever the player
    // does on the way.
    let el = element(), wasMuted = false, played = false;
    if (mk.playbackState !== 2 && el && el.paused) {
      wasMuted = el.muted;
      el.muted = true;
      window.__amtuiSeekResume = false;
      window.__amtuiSeekSilent = true;
    } else {
      el = null;
    }
    const play = async () => {
      played = true;
      trap('seek')(mk.play());
      await waitFor(() => mk.playbackState === 2 && !element().paused, 5000, 'seek');
    };
    try {
      let done;
      // Also takes what is asked for while the player is being paused again.
      while (done !== window.__amtuiSeekTarget && item() === started) {
        while (done !== window.__amtuiSeekTarget && item() === started) {
          const to = done = window.__amtuiSeekTarget;
          const audio = element();
          if (el && !played && !held(audio, to)) await play();
          patchBuffer();
          trap('seek')(mk.seekToTime(to));
          await arrive(audio, to, started);
        }
        // Another track chosen meanwhile is left to play.
        if (el && item() === started) {
          if (!window.__amtuiSeekResume) await pauseAgain();
          else if (mk.playbackState !== 2) await play();
        }
      }
    } finally {
      if (el) el.muted = wasMuted;
      window.__amtuiSeekSilent = false;
      window.__amtuiSeekRunning = false;
    }
  };
  trap('seek')(seek());
  return true;
})()`

const volumeJS = `(() => { MusicKit.getInstance().volume = %f; return true; })()`

// eqJS builds/updates a Web Audio graph on the current <audio> element: a
// preamp GainNode (anti-clip headroom) feeding 10 BiquadFilterNodes (low/high
// shelf on the ends, peaking in between) into the destination. The
// AudioContext is shared (window.__amtuiEQ) but the graph is per-element,
// since createMediaElementSource can only be called once per element; a
// WeakMap keys the graph by element so a track change or reload reuses it
// instead of throwing. An element that failed once (already wired by someone
// else, Context creation blocked, …) is remembered and never retried.
const eqJS = `(() => {
  try {
    const gains = %s;
    const preampDb = %f;
    const freqs = [32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000];
    const state = window.__amtuiEQ || (window.__amtuiEQ = {
      ctx: null, graphs: new WeakMap(), failed: new WeakSet(),
    });
    const audio = document.querySelector('audio');
    if (!audio) return true; // nothing to attach to yet — next poll retries
    if (state.failed.has(audio)) return true;
    if (!state.ctx) {
      state.ctx = new (window.AudioContext || window.webkitAudioContext)();
    }
    const ctx = state.ctx;
    if (ctx.state === 'suspended') ctx.resume().catch(() => {});
    let g = state.graphs.get(audio);
    if (!g) {
      const source = ctx.createMediaElementSource(audio);
      const preamp = ctx.createGain();
      const filters = freqs.map((f, i) => {
        const filt = ctx.createBiquadFilter();
        filt.frequency.value = f;
        filt.Q.value = 1.41;
        filt.type = i === 0 ? 'lowshelf' : i === freqs.length - 1 ? 'highshelf' : 'peaking';
        return filt;
      });
      source.connect(preamp);
      let node = preamp;
      for (const filt of filters) {
        node.connect(filt);
        node = filt;
      }
      node.connect(ctx.destination);
      g = { preamp, filters };
      state.graphs.set(audio, g);
    }
    g.preamp.gain.value = Math.pow(10, preampDb / 20);
    gains.forEach((db, i) => { g.filters[i].gain.value = db; });
    return true;
  } catch (e) {
    const audio = document.querySelector('audio');
    if (audio && window.__amtuiEQ) window.__amtuiEQ.failed.add(audio);
    window.__amtuiErr = 'eq: ' + ((e && e.message) || e);
    return true;
  }
})()`

const shuffleJS = `(() => {
  const mk = MusicKit.getInstance();
  mk.shuffleMode = mk.shuffleMode === 1 ? 0 : 1;
  return true;
})()`

const repeatJS = `(() => {
  const mk = MusicKit.getInstance();
  mk.repeatMode = ((mk.repeatMode || 0) + 1) % 3;
  return true;
})()`

// Jump straight to the chosen index: walking there one skip at a time plays a
// slice of every track on the way. The Promise may never settle, so observe the
// player instead. A newer choice updates one pending target instead of spawning
// races, and a jump is dropped once playItemJS has replaced the queue its index
// refers to. jumpToJS goes on from a script that has set mk, q and the index i.
const jumpHeadJS = `(() => {
  ` + trapJS + playerWaitJS + `
  const mk = MusicKit.getInstance();
  const q = mk.queue;
`

const jumpToJS = `  window.__amtuiJumpTarget = i;
  window.__amtuiJumpQueue = window.__amtuiPlayGeneration | 0;
  if (window.__amtuiJumpRunning) return true;
  window.__amtuiJumpRunning = true;
  const replaced = () =>
    (window.__amtuiPlayGeneration | 0) !== window.__amtuiJumpQueue;
  const jump = async () => {
    try {
      let done = -1;
      while (true) {
        await waitForColdStart(mk);
        while (Date.now() < (window.__amtuiJumpSettle || 0)) await sleep(25);
        const target = window.__amtuiJumpTarget | 0;
        if (replaced() || target === done) return;
        const queue = mk.queue;
        if (!queue || target < 0 || target >= queue.items.length) {
          throw new Error('jump target left the queue');
        }
        if ((queue.position | 0) !== target) {
          let failed = false;
          const pending = mk.changeToMediaAtIndex(target);
          if (pending && pending.catch) {
            pending.catch((e) => {
              failed = true;
              window.__amtuiErr = 'jump: ' + ((e && e.message) || e);
            });
          }
          // The position moves first and the item loads a moment later. A new
          // choice ends the wait once this one has landed, or after a grace
          // period if it never does.
          const started = Date.now();
          await waitFor(() => {
            const moved = window.__amtuiJumpTarget !== target;
            const landed = !!mk.queue && (mk.queue.position | 0) === target;
            return failed || replaced() ||
              (landed && (!!mk.nowPlayingItem || moved)) ||
              (moved && Date.now() - started > 1000);
          }, 10000, 'chosen track');
        }
        done = target;
      }
    } finally {
      window.__amtuiJumpRunning = false;
    }
  };
  trap('jump')(jump());
  return true;
})()`

const jumpJS = jumpHeadJS + `  const i = %d;
  if (!q || !q.items || i < 0 || i >= q.items.length) return true;
  window.__amtuiJumpSettle = 0;
` + jumpToJS

// Next and previous move the pending target and load nothing until the presses
// stop, so only the track arrived at is loaded. The player's own skip is kept
// where there is no other track to name: at either end, and with one repeating.
const skipJS = jumpHeadJS + `  const step = %d;
  const original = () => trap(step > 0 ? 'next' : 'prev')(
    step > 0 ? mk.skipToNextItem() : mk.skipToPreviousItem());
  const n = (q && q.items && q.items.length) || 0;
  const pending = window.__amtuiJumpRunning &&
    (window.__amtuiJumpQueue | 0) === (window.__amtuiPlayGeneration | 0);
  if (!n || mk.repeatMode === 1) { original(); return true; }
  let i = (pending ? window.__amtuiJumpTarget : q.position | 0) + step;
  if (mk.repeatMode === 2) i = (i + n) %% n;
  if (i < 0 || i >= n) { if (!pending) original(); return true; }
  window.__amtuiJumpSettle = Date.now() + 250;
` + jumpToJS

const playItemJS = `(() => {
  const mk = MusicKit.getInstance();
  const generation = window.__amtuiPlayGeneration =
    (window.__amtuiPlayGeneration | 0) + 1;
  const reportSetQueueError = (e) => {
    if (window.__amtuiPlayGeneration === generation) {
      window.__amtuiErr = 'setQueue: ' + ((e && e.message) || e);
    }
  };
  try { mk.autoplayEnabled = window.__amtuiAutoplay === true; } catch (e) {}
  try {
    const setQueuePending = mk.setQueue({ %s: %s, startPlaying: true });
    if (setQueuePending && setQueuePending.catch) {
      setQueuePending.catch(reportSetQueueError);
    }
  } catch (e) {
    reportSetQueueError(e);
  }
  const watchdog = async () => {
    const superseded = () => window.__amtuiPlayGeneration !== generation;
    const reportRecoveryError = (e) => {
      if (!superseded()) {
        window.__amtuiErr = 'recovery: ' + ((e && e.message) || e);
      }
    };
    const trapRecovery = (pending) => {
      if (pending && pending.catch) pending.catch(reportRecoveryError);
    };
    let ownsRecovery = false;
    try {
      const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
      const healthy = () => {
        const audio = document.querySelector('audio');
        return mk.playbackState === 2 || !!(audio && audio.readyState >= 2);
      };
      const configuredDelay = window.__amtuiWatchdogDelay;
      const delay = Number.isFinite(configuredDelay)
        ? Math.max(0, configuredDelay)
        : 4000;
      const watchdogDeadline = Date.now() + delay;
      while (Date.now() < watchdogDeadline) {
        if (superseded() || healthy()) return;
        await sleep(Math.min(50, watchdogDeadline - Date.now()));
      }
      if (superseded() || healthy()) return;

      const mip = (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
      const cp = mip && mip._currentPlayer;
      const audio = document.querySelector('audio');
      const mediaSource = cp && cp._buffer && cp._buffer.mediaSource;
      const hasSourceBuffer = !!(
        mediaSource &&
        mediaSource.sourceBuffers &&
        mediaSource.sourceBuffers.length > 0
      );
      const stalled = !!(
        mk.playbackState !== 2 &&
        cp &&
        cp._deferredPlay &&
        mediaSource &&
        mediaSource.readyState === 'closed' &&
        !hasSourceBuffer &&
        audio &&
        audio.readyState === 0
      );
      if (
        !stalled ||
        window.__amtuiRecovering ||
        window.__amtuiRecoveredGeneration === generation
      ) return;
      window.__amtuiRecovering = true;
      window.__amtuiRecoveredGeneration = generation;
      ownsRecovery = true;

      cp.finishPlaybackSequence();

      const cleanupDeadline = Date.now() + 1500;
      const waitForCleanup = async () => {
        while (Date.now() < cleanupDeadline) {
          const buffer = cp._buffer;
          if (!buffer || !buffer.mediaSource || buffer.mediaSource.readyState !== 'closed') return;
          await sleep(Math.min(25, cleanupDeadline - Date.now()));
        }
      };
      const stopped = Promise.resolve(cp.stopMediaAndCleanup());
      await Promise.race([stopped, waitForCleanup()]);
      if (superseded()) return;

      const controller = mk._playbackController;
      trapRecovery(controller._changeToMediaAtIndex(
        mk.queue.position | 0,
        { userInitiated: true }
      ));
    } catch (e) {
      reportRecoveryError(e);
    } finally {
      if (ownsRecovery) window.__amtuiRecovering = false;
    }
  };
  setTimeout(watchdog, 0);
  return true;
})()`

const queueNextJS = `(() => {
  ` + trapJS + `
  trap('playNext')(MusicKit.getInstance().playNext({ %s: %s }));
  return true;
})()`
const queueLaterJS = `(() => {
  ` + trapJS + `
  trap('playLater')(MusicKit.getInstance().playLater({ %s: %s }));
  return true;
})()`

const libraryJS = `(async () => {
  const mk = MusicKit.getInstance();
  // An account without an active subscription is answered with a 400 that
  // MusicKit resolves rather than throws — the body carries errors instead of
  // data. Swallowing that into an empty list is how "no subscription" used to
  // reach the user as a blank library with nothing to explain it.
  const problems = [];
  const get = async (path, params) => {
    try {
      const r = await mk.api.music(path, params);
      const body = (r && r.data) || {};
      const bad = (body.errors || (r && r.errors) || [])[0];
      if (bad) {
        // detail names the missing privilege; messageForDisplay is just
        // "insufficient privileges", which tells the user nothing.
        problems.push(bad.detail || bad.messageForDisplay || bad.title || 'request failed');
        return [];
      }
      return body.data || [];
    } catch (e) {
      problems.push((e && e.message) || String(e));
      return [];
    }
  };
  const [albums, playlists, recent] = await Promise.all([
    get('/v1/me/library/albums', { limit: 100 }),
    get('/v1/me/library/playlists', { limit: 100 }),
    get('/v1/me/recent/played', { limit: 10 }), // API max is 10 for this endpoint
  ]);
  const item = (kind) => (x) => ({
    id: String(x.id), kind,
    title: (x.attributes && x.attributes.name) || '',
    artist: (x.attributes && (x.attributes.artistName || x.attributes.curatorName)) || '',
    album: '', durMs: 0,
    // Template URL with {w}/{h} placeholders; the Go side picks the size.
    art: (x.attributes && x.attributes.artwork && x.attributes.artwork.url) || '',
  });
  const rec = recent.map((x) => {
    const t = x.type || '';
    const kind = t.includes('album') ? 'album'
      : t.includes('playlist') ? 'playlist'
      : t.includes('song') ? 'song' : '';
    return item(kind)(x);
  }).filter((x) => x.kind);
  return JSON.stringify({
    songs: [], recent: rec,
    albums: albums.map(item('album')),
    playlists: playlists.map(item('playlist')),
    err: problems[0] || '',
  });
})()`

const searchJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  const r = await mk.api.music('/v1/catalog/' + sf + '/search',
    { term: %s, types: 'songs,albums,playlists', limit: 12 });
  const res = (r.data && r.data.results) || {};
  const song = (s) => ({
    id: String(s.id), kind: 'song',
    title: s.attributes.name, artist: s.attributes.artistName || '',
    album: s.attributes.albumName || '', durMs: s.attributes.durationInMillis || 0,
  });
  const item = (kind) => (x) => ({
    id: String(x.id), kind, title: x.attributes.name,
    artist: x.attributes.artistName || x.attributes.curatorName || '',
    album: '', durMs: 0,
  });
  return JSON.stringify({
    recent: [],
    songs: ((res.songs || {}).data || []).map(song),
    albums: ((res.albums || {}).data || []).map(item('album')),
    playlists: ((res.playlists || {}).data || []).map(item('playlist')),
  });
})()`
