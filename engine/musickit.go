package engine

import "fmt"

// MusicKit JS snippets evaluated in the music.apple.com page context.
// Action snippets end with `return true` so Evaluate always has a value.

const stateJS = `(async () => {
  const mk = MusicKit.getInstance();
  const err = window.__amtuiErr || '';
  window.__amtuiErr = '';
  ` + mediaJS + videoBoxJS + flavorJS + `
  const fmt = (x) => {
    const a = (x && x.attributes) || {};
    return {
      id: String((x && x.id) || (a.playParams && a.playParams.id) || ''),
      title: a.name || '',
      artist: a.artistName || '',
      album: a.albumName || '',
      durMs: a.durationInMillis || 0, rating: a.contentRating || '',
      // Template URL with {w}/{h} placeholders; the Go side picks the size.
      art: (a.artwork && a.artwork.url) || '',
      kind: isVideo(x) ? 'video' : '',
      next: !!(x && x.__amtuiNext),
      last: !!(x && x.__amtuiLast),
      stands: (x && x.__amtuiStands) || '',
    };
  };
  const q = mk.queue;
  if (window.__amtuiVideo) {
    if (document.body) videoBox(mk);
  } else if (q && q.items) {
    // Albums and playlists can hold videos: those to come are taken out, one
    // that starts is passed over.
    for (let i = q.items.length - 1; i > q.position; i--) {
      if (isVideo(q.items[i]) && q.remove) q.remove(i);
    }
    const on = mk.nowPlayingItem;
    if (!isVideo(on)) {
      window.__amtuiSongAt = q.position;
      window.__amtuiSkipped = null;
    } else if (window.__amtuiSkipped !== on || Date.now() - window.__amtuiSkippedAt > 1500) {
      // on the way back it is passed backwards; it is tried again if it stays
      window.__amtuiSkipped = on;
      window.__amtuiSkippedAt = Date.now();
      const back = q.position < window.__amtuiSongAt && q.position > 0;
      const passed = back ? mk.skipToPreviousItem()
        : q.position < q.items.length - 1 ? mk.skipToNextItem() : mk.pause();
      if (passed && passed.catch) passed.catch(() => {});
    }
  }
  const mip = (mk.services && mk.services.mediaItemPlayback) || mk._mediaItemPlayback;
  const cp = mip && mip._currentPlayer;
  const audio = media();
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
  // A queue restored and not yet played: the player holds no position for it.
  const held = window.__amtuiResume;
  if (held && (mk.playbackState === 2 || held.generation !== (window.__amtuiPlayGeneration | 0))) {
    window.__amtuiResume = null;
  }
  ` + heldAtJS + `
  const restingAt = window.__amtuiResume && q ? heldAt(q, window.__amtuiResume) : -1;
  const resting = restingAt >= 0 && q.items[restingAt];
  // MusicKit counts whole seconds. The element that plays knows the fraction,
  // on its own timeline, and is believed while the two agree.
  const sounding = isVideo(mk.nowPlayingItem) ? media()
    : [...document.querySelectorAll('audio')].find((a) => !a.paused) || document.querySelector('audio');
  const coarse = mk.currentPlaybackTime || 0;
  const exact = sounding ? sounding.currentTime - ((buffer && buffer.currentTimestampOffset) || 0) : NaN;
  const fine = Math.abs(exact - coarse) < 1.5;
  // While a song is swapped for another version, all is shown as it was.
  const swap = window.__amtuiSwap && window.__amtuiSwap.generation === (window.__amtuiPlayGeneration | 0)
    ? window.__amtuiSwap : null;
  const items = !q ? [] : swap ? q.items.filter((x) => swap.before.has(x)) : q.items;
  const graphs = window.__amtuiEQ, player = document.querySelector('audio');
  const cut = graphs && player ? (graphs.graphs.get(player) || {}).vocal : null;
  const state = {
    err,
    // A session can die mid-run; the UI watches this to re-run the login flow.
    authed: mk.isAuthorized === true,
    playing: window.__amtuiSeekSilent ? !!window.__amtuiSeekResume : mk.playbackState === 2,
    over: mk.playbackState === 10,
    initializing,
    engineReady,
    hiddenStall,
    eq: !!(window.__amtuiEQ && audio && (window.__amtuiEQ.graphs.get(audio) || {}).eq),
    // how much voice the song's element is set to take away; null: none to set
    vocal: (() => {
      const a = document.querySelector('audio'), s = window.__amtuiEQ;
      if (!a || (s && s.failed.has(a))) return null;
      const g = s && s.graphs.get(a);
      return g && g.vocal ? g.vocal.amount : 0;
    })(),
    vocalErr: cut ? cut.err : '',
    tail: window.__amtuiVocal && window.__amtuiVocal.heard ? window.__amtuiVocal.heard() : null,
    // the voice cut lets the sound out late, so what is heard is behind
    pos: leaving ? 0 : window.__amtuiSeekRunning ? window.__amtuiSeekTarget
      : Math.max(0, (fine ? exact : coarse) - (cut && !resting && !isVideo(mk.nowPlayingItem) ? cut.behind : 0)),
    fine: fine && !leaving && !window.__amtuiSeekRunning,
    dur: swap ? fmt(swap.show).durMs / 1000 : leaving ? fmt(headed).durMs / 1000 : mk.currentPlaybackDuration || 0,
    volume: Math.round(((window.__amtuiFade != null ? window.__amtuiFade : mk.volume) || 0) * 100),
    shuffle: (mk.shuffleMode || 0) === 1 || !!window.__amtuiShuffleHeld || !!window.__amtuiShuffleOwed,
    repeat: mk.repeatMode || 0,
    live: !!(now && (now.type === 'stations' || (now.attributes || {}).isLive)),
    now: swap ? fmt(swap.show) : now ? fmt(now) : null,
    queuePos: swap ? items.indexOf(swap.show) : headed ? window.__amtuiJumpTarget : q ? q.position : -1,
    queue: items.map(fmt),
    station: !!window.__amtuiStation,
    // of the asset MusicKit chose for what is loaded
    flavor: !leaving && mk.nowPlayingItem && !isVideo(mk.nowPlayingItem) ? flavorOf(mk.nowPlayingItem) : '',
  };
  if (resting) {
    Object.assign(state, {
      playing: false, initializing: false, engineReady: false, hiddenStall: false,
      pos: window.__amtuiResume.pos, fine: true, dur: fmt(resting).durMs / 1000,
      now: fmt(resting), queuePos: restingAt, flavor: '',
    });
  }
  return JSON.stringify(state);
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
// heldAtJS finds the restored song in the queue, which may have been mixed
// since: by its id, else at the place it was put.
const heldAtJS = `const heldAt = (q, held) => {
    if (q.items[held.index] && String(q.items[held.index].id) === held.id) return held.index;
    const at = q.items.findIndex((x) => String(x.id) === held.id);
    return at < 0 ? held.index : at;
  };
`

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
  ` + trapJS + playerWaitJS + heldAtJS + mediaJS + `
  const mk = MusicKit.getInstance();
  const el = media();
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
      // A restored queue starts at its song and then goes where it was.
      const held = window.__amtuiResume;
      if (held && held.generation === (window.__amtuiPlayGeneration | 0)) {
        window.__amtuiResume = null;
        trap('resume')(mk.changeToMediaAtIndex(heldAt(mk.queue, held)));
        await waitFor(() => {
          const audio = media();
          return !!audio && !audio.paused && audio.readyState >= 2;
        }, 10000, 'resume');
        if (held.pos > 0) await mk.seekToTime(held.pos);
        return;
      }
      const mip = mipOf(mk);
      const cp = cpOf(mk);
      if (playing) {
        if (cp && cp.pause) trap('pause')(cp.pause());
        else if (mip && mip.pause) trap('pause')(mip.pause());
        else if (mk.pause) trap('pause')(mk.pause());
        else if (el) el.pause();
        await waitFor(() => {
          const audio = media();
          return !audio || audio.paused || mk.playbackState !== 2;
        }, 3000, 'pause');
        return;
      }

      const started = () => {
        const audio = media();
        return !!audio && !audio.paused && audio.readyState >= 2;
      };
      // startPlaying may already be completing the cold start.
      if (started()) return;
      // With nothing loaded, as after the queue has run out, there is nothing
      // to resume: start the queue from the top.
      if (!mk.nowPlayingItem && mk.queue && mk.queue.items.length) {
        trap('resume')(mk.changeToMediaAtIndex(0));
        await waitFor(started, 10000, 'resume');
        return;
      }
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
  ` + trapJS + playerWaitJS + mediaJS + `
  const mk = MusicKit.getInstance();
  // While the end of the song before is still being heard, a seek is meant for
  // that song, which the player has left. A video is shown as soon as it starts.
  const v = window.__amtuiVocal;
  if (v && v.heard && v.heard() && !isVideo(mk.nowPlayingItem)) return true;
  if (window.__amtuiResume) { window.__amtuiResume.pos = %[1]f; return true; }
  window.__amtuiSeekTarget = %[1]f;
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
    const element = () => (isVideo(mk.nowPlayingItem) && media()) || document.getElementById('apple-music-player') || document.querySelector('audio');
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

// A volume set while it is faded for a swap is the one it is faded back to.
const volumeJS = `(() => {
  const v = %f;
  if (window.__amtuiFade != null) window.__amtuiFade = v;
  else MusicKit.getInstance().volume = v;
  return true;
})()`

// eqJS sets the gains of the <audio> element's graph (audioGraphJS), attaching
// it if need be.
const eqJS = `
    const gains = %s;
    const g = graph();
    gains.forEach((db, i) => { g.filters[i].gain.value = db; });
    // Anti-clip preamp: neighbouring bands add up, so pull everything down by
    // the highest point of what the filters do together.
    const at = new Float32Array(512).map((_, i) => 10 * Math.pow(2200, i / 511));
    const total = new Float32Array(at.length).fill(1);
    const mag = new Float32Array(at.length), phase = new Float32Array(at.length);
    for (const filt of g.filters) {
      filt.getFrequencyResponse(at, mag, phase);
      mag.forEach((m, i) => { if (!Number.isNaN(m)) total[i] *= m; });
    }
    g.preamp.gain.value = 1 / total.reduce((a, b) => Math.max(a, b), 1);
    g.eq = true;`

// shuffleJS turns shuffle on or off, counting one that is held back as on. Only
// the rest of the queue is to be mixed: songs chosen to play next are put back
// behind the playing one, in their order.
const shuffleJS = `(() => {
  const mk = MusicKit.getInstance();
  const on = mk.shuffleMode === 1 || !!window.__amtuiShuffleHeld || !!window.__amtuiShuffleOwed;
  window.__amtuiShuffleHeld = 0;
  window.__amtuiShuffleOwed = false;
  const q = mk.queue;
  const list = () => (q && q._queueItems) || [];
  const waiting = q && q.spliceQueueItems
    ? list().slice(q.position + 1).map((w) => w.item).filter((i) => i.__amtuiNext) : [];
  const later = q && q.spliceQueueItems
    ? list().slice(q.position + 1).map((w) => w.item).filter((i) => i.__amtuiLast) : [];
  const playing = list()[q ? q.position : -1];
  const current = playing && playing.item;
  mk.shuffleMode = on ? 0 : 1;
  if (!waiting.length && !later.length) return true;
  const take = (items) => items.flatMap((item) => {
    const i = list().findIndex((w) => w.item === item);
    return i >= 0 ? q.spliceQueueItems(i, 1, [], false) : [];
  });
  const moved = take(waiting), end = take(later);
  q.spliceQueueItems(list().length, 0, end);
  const at = list().findIndex((w) => w.item === current);
  q.spliceQueueItems(at + 1, 0, moved);
  if (at >= 0 && q.position !== at) q.position = at;
  return true;
})()`

// prevTmpl takes what restarts the song and what goes to the one before it. A
// song more than a few seconds in starts again instead.
const prevTmpl = `(() => {
  const mk = MusicKit.getInstance();
  const jumping = window.__amtuiJumpRunning &&
    (window.__amtuiJumpQueue | 0) === (window.__amtuiPlayGeneration | 0);
  const held = window.__amtuiResume;
  const at = jumping ? 0 : held ? held.pos : window.__amtuiSeekRunning ? window.__amtuiSeekTarget : mk.currentPlaybackTime || 0;
  return at > %d ? %s : %s;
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
  ` + trapJS + playerWaitJS + mediaJS + `
  // a swap under way is given up first, so that the queue is as it is shown
  if (window.__amtuiSwapCancel) window.__amtuiSwapCancel();
  if (window.__amtuiVocal) window.__amtuiVocal.choose();
  const mk = MusicKit.getInstance();
  const q = mk.queue;
`

const jumpToJS = `  // a restored song has no audio yet, even where the queue already stands
  if (window.__amtuiResume) window.__amtuiJumpReload = true;
  window.__amtuiResume = null;
  window.__amtuiJumpTarget = i;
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
        // A finished queue stays on its last place with nothing loaded, so
        // choosing that place still has to load it.
        if ((queue.position | 0) !== target || mk.playbackState === 10 || window.__amtuiJumpReload) {
          window.__amtuiJumpReload = false;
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
  const held = window.__amtuiResume;
  if (!n || (mk.repeatMode === 1 && !held)) { original(); return true; }
  let i = (pending ? window.__amtuiJumpTarget : q.position | 0) + step;
  if (mk.repeatMode === 2) i = (i + n) %% n;
  if (i < 0 || i >= n) {
    // nothing is loaded to skip from: back is the start of the restored song
    if (held) { if (step < 0) held.pos = 0; return true; }
    if (!pending) original();
    return true;
  }
  window.__amtuiJumpSettle = Date.now() + 300;
` + jumpToJS

const playItemJS = `(() => {
  if (window.__amtuiVocal) window.__amtuiVocal.choose();
  const mk = MusicKit.getInstance();
  ` + mediaJS + `
  const generation = window.__amtuiPlayGeneration =
    (window.__amtuiPlayGeneration | 0) + 1;
  const reportSetQueueError = (e) => {
    if (window.__amtuiPlayGeneration === generation) {
      window.__amtuiErr = 'setQueue: ' + ((e && e.message) || e);
    }
  };
  window.__amtuiStation = '%[1]s' === 'station';
  window.__amtuiResume = null;
  if (window.__amtuiShuffleOwed) {
    window.__amtuiShuffleOwed = false;
    try { mk.shuffleMode = 1; } catch (e) {}
  }
  try { mk.autoplayEnabled = window.__amtuiAutoplay === true; } catch (e) {}
  try {
    const setQueuePending = mk.setQueue({ %[1]s: %[2]s, startPlaying: true });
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
        const audio = media();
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
      const audio = media();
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

// queueAddJS takes playNext or playLater, the songs, and the mark to put on the
// queue items that appear, so that what the user added can be told from the
// rest. A queue replaced in the meantime has nothing of theirs in it.
const queueAddJS = `(() => {
  ` + trapJS + `
  const mk = MusicKit.getInstance();
  const before = new Set((mk.queue && mk.queue.items) || []);
  const generation = window.__amtuiPlayGeneration | 0, deadline = Date.now() + 15000;
  trap('%[1]s')(mk.%[1]s({ %[4]s: %[2]s }));
  const mark = () => {
    if ((window.__amtuiPlayGeneration | 0) !== generation) return;
    const fresh = ((mk.queue && mk.queue.items) || []).filter((x) => !before.has(x));
    fresh.forEach((x) => { x.%[3]s = true; });
    if (!fresh.length && Date.now() < deadline) setTimeout(mark, 100);
  };
  mark();
  return true;
})()`

// removeJS takes a place in the queue and the id expected there. Only what is
// still to come can be taken out.
const removeJS = `(() => {
  const q = MusicKit.getInstance().queue;
  const i = %d, item = q && q.items[i];
  if (item && String(item.id) === %s && i > q.position) q.remove(i);
  return true;
})()`

// linksJS takes a song id, from the catalog or the library, and reads which
// album and artist it belongs to.
const linksJS = `(async (id) => {
  const mk = MusicKit.getInstance();
  const first = async (path, params) => {
    const r = await mk.api.music(path, params);
    return r && r.data && r.data.data && r.data.data[0];
  };
  const related = (x, name) => ((x && x.relationships && x.relationships[name] && x.relationships[name].data) || [])[0];
  try {
    if (/^i\./.test(id)) {
      const own = related(await first('/v1/me/library/songs/' + id, { include: 'catalog' }), 'catalog');
      if (!own) return JSON.stringify({ err: 'this song is not on Apple Music' });
      id = own.id;
    }
    const song = await first('/v1/catalog/' + mk.storefrontId + '/songs/' + id, { include: 'albums,artists' });
    const album = related(song, 'albums'), artist = related(song, 'artists');
    const a = (album && album.attributes) || {};
    return JSON.stringify({
      artist: artist ? String(artist.id) : '',
      album: album ? { id: String(album.id), kind: 'album', title: a.name || '', artist: a.artistName || '',
        art: (a.artwork && a.artwork.url) || '', rating: a.contentRating || '' } : null,
    });
  } catch (e) {
    return JSON.stringify({ err: (e && e.message) || String(e) });
  }
})(%s)`

// genresJS takes a song id. A library song goes by its catalog entry, and one
// that was uploaded has only its own.
const genresJS = `(async (id) => {
  const mk = MusicKit.getInstance();
  const first = async (path, params) => {
    const r = await mk.api.music(path, params);
    return r && r.data && r.data.data && r.data.data[0];
  };
  const names = (x) => (x && x.attributes && x.attributes.genreNames) || [];
  try {
    if (/^i\./.test(id)) {
      const own = await first('/v1/me/library/songs/' + id, { include: 'catalog' });
      const listed = (((own && own.relationships && own.relationships.catalog) || {}).data || [])[0];
      if (!listed) return JSON.stringify(names(own));
      id = listed.id;
    }
    return JSON.stringify(names(await first('/v1/catalog/' + mk.storefrontId + '/songs/' + id, { l: 'en-US' })));
  } catch (e) {
    return '[]';
  }
})(%s)`

// setShuffleJS also drops a hold that would turn shuffle back on.
const setShuffleJS = `(() => {
  window.__amtuiShuffleHeld = 0;
  window.__amtuiShuffleOwed = false;
  MusicKit.getInstance().shuffleMode = %d;
  return true;
})()`

// searchJS lists Apple's top results first and then the rest of each kind, in
// the order Apple ranks the kinds for this term.
const searchJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  const r = await mk.api.music('/v1/catalog/' + sf + '/search',
    { term: %s, types: 'songs,albums,playlists,artists' + (window.__amtuiVideo ? ',music-videos' : ''), limit: 8, with: 'topResults' });
  const data = r.data || {};
  const res = data.results || {};
  const kinds = { songs: 'song', albums: 'album', playlists: 'playlist', artists: 'artist' };
  if (window.__amtuiVideo) kinds['music-videos'] = 'video';
  const order = ((data.meta || {}).results || {}).order || [];
  const seen = new Set(), out = [];
  for (const group of ['topResults', ...order, ...Object.keys(kinds)]) {
    for (const x of (res[group] || {}).data || []) {
      const kind = kinds[x.type];
      if (!kind || seen.has(kind + x.id)) continue;
      seen.add(kind + x.id);
      const a = x.attributes || {};
      out.push({
        id: String(x.id), kind, title: a.name || '',
        artist: a.artistName || a.curatorName || '',
        album: a.albumName || '', durMs: a.durationInMillis || 0, rating: a.contentRating || '',
        art: (a.artwork && a.artwork.url) || '',
      });
    }
  }
  return JSON.stringify(out);
})()`
