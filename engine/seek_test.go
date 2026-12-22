package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// seekMock behaves like the real player: audio is only kept from 86 s on, and a
// seek outside that range is ignored unless the player is playing. The new
// position shows while it is still seeking, and a pause then is lost.
const seekMock = `(() => {
  const el = document.createElement('audio');
  el.id = 'apple-music-player';
  document.body.appendChild(el);
  const kept = { from: 86, to: 364, empty: false };
  // window.__old: a piece from the start of the track is still held too
  Object.defineProperty(el, 'buffered', { get: () => {
    const r = kept.empty ? [] : window.__old ? [[0, 10], [kept.from, kept.to]] : [[kept.from, kept.to]];
    return { length: r.length, start: (i) => r[i][0], end: (i) => r[i][1] };
  } });
  let paused = true;
  Object.defineProperty(el, 'paused', { get: () => paused });
  Object.defineProperty(el, 'currentTime', {
    get: () => mk.currentPlaybackTime, set: (v) => { mk.currentPlaybackTime = v; } });
  const log = { plays: 0, seeks: [], at: [], audible: false };
  const mk = {
    playbackState: 3, currentPlaybackTime: 86, currentPlaybackDuration: 364,
    queue: { items: [], position: 0 },
    play() { log.plays++; if (!el.muted) log.audible = true;
      setTimeout(() => { mk.playbackState = 2; paused = false; }, 50); return new Promise(() => {}); },
    pause() { if (window.__losePause) { window.__losePause = false; return new Promise(() => {}); }
      if (mk.playbackState !== 6)
      setTimeout(() => { mk.playbackState = 3; paused = true; }, 50); return new Promise(() => {}); },
    seekToTime(t) {
      log.seeks.push(t);
      log.at.push(performance.now());
      setTimeout(() => {
        if (paused && (t < kept.from || t > kept.to)) return;
        buffer.seek(t);
      }, 100);
      return new Promise(() => {});
    },
  };
  // The player's own buffer manager, which seekToTime ends up in.
  const sourceBuffer = {
    updating: false,
    get buffered() { return el.buffered; },
    remove(start, end) {
      this.updating = true;
      if (end === undefined || end === Infinity) kept.empty = true;
      const handle = () => {
        // as the player does it: whatever seek() leaves here now is dropped
        const later = buffer.seekWhenUpdated;
        if (later) { later.seek().then(later.resolve); buffer.seekWhenUpdated = undefined; }
      };
      // the browser is done a moment before it says so
      setTimeout(() => { this.updating = false; setTimeout(handle, window.__lag || 0); }, 20);
    },
  };
  class Buffer {
    constructor() {
      this.sourceBuffer = sourceBuffer;
      this.element = el;
      this.duration = 364;
      this.isAtEndOfStream = true;
    }
    isTimeBuffered(t) {
      const b = el.buffered;
      for (let i = 0; i < b.length; i++) if (t >= b.start(i) && t <= b.end(i)) return true;
      return false;
    }
    seek(t) {
      if (sourceBuffer.updating) {
        return new Promise((r) => { this.seekWhenUpdated = { seek: this.seek.bind(this, t), resolve: r }; });
      }
      // A full buffer has no room for audio before what it holds, and the real
      // player then takes ten seconds and more to get there.
      if (window.__full && !kept.empty && t < kept.from) return Promise.resolve(false);
      if (kept.empty) {
        Object.assign(kept, { from: t, to: t + 250, empty: false });
        window.__old = false;
      }
      const go = () => {
        if (t < kept.from) kept.from = t;
        // Seen in the real player: it drops what is behind the target and then
        // never moves there, saying it is playing all the while.
        if (window.__stall && t > mk.currentPlaybackTime) { kept.from = t; return; }
        mk.currentPlaybackTime = t;
        const before = mk.playbackState;
        mk.playbackState = 6;
        setTimeout(() => { mk.playbackState = before; }, 80);
      };
      go();
      return Promise.resolve(true);
    }
  }
  const buffer = new Buffer();
  mk.services = { mediaItemPlayback: { _currentPlayer: { _buffer: buffer } } };
  window.__mock = { buffer, kept, mk, el, log, play: () => { mk.playbackState = 2; paused = false; } };
  window.MusicKit = { getInstance: () => mk };
})()`

type seekResult struct {
	Time    float64   `json:"t"`
	State   int       `json:"state"`
	Muted   bool      `json:"muted"`
	Plays   int       `json:"plays"`
	Seeks   []float64 `json:"seeks"`
	Audible bool      `json:"audible"`
}

func seekOutcome(t *testing.T, ctx context.Context) seekResult {
	t.Helper()
	waitForJS(t, ctx, `!window.__amtuiSeekRunning`, 15*time.Second)
	time.Sleep(200 * time.Millisecond) // whatever was asked for has happened
	var raw string
	eval(t, ctx, `JSON.stringify({t: __mock.mk.currentPlaybackTime, state: __mock.mk.playbackState,
	  muted: __mock.el.muted, ...__mock.log})`, &raw)
	var r seekResult
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSeekBackWhilePausedArrivesSilentlyAndStaysPaused(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	r := seekOutcome(t, ctx)
	if r.Time != 40 || r.State != 3 || r.Muted || r.Audible || r.Plays != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestSeekWithinTheBufferWhilePausedDoesNotPlay(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 91.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 91 || r.Plays != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestSeekWhilePlayingKeepsPlaying(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, `__mock.play()`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 40 || r.State != 2 || r.Muted || r.Plays != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestRepeatedSeeksEndOnTheLatest(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	var ok bool
	for _, to := range []float64{81, 76, 71} {
		eval(t, ctx, fmt.Sprintf(seekJS, to), &ok)
	}
	r := seekOutcome(t, ctx)
	if r.Time != 71 || r.State != 3 || r.Muted || r.Plays != 1 {
		t.Fatalf("%+v", r)
	}
}

// While the silent play is under way the UI must keep seeing a paused player at
// the chosen position, and pressing play must still end up playing.
func TestSilentSeekIsInvisibleAndPlayDuringItIsKept(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	var raw string
	if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS, &raw, awaitPromise)); err != nil {
		t.Fatal(err)
	}
	var st struct {
		Playing bool    `json:"playing"`
		Pos     float64 `json:"pos"`
	}
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatal(err)
	}
	if st.Playing || st.Pos != 40 {
		t.Fatalf("state during the seek = %+v", st)
	}
	eval(t, ctx, playPauseJS, &ok)
	if r := seekOutcome(t, ctx); r.Time != 40 || r.State != 2 || r.Muted {
		t.Fatalf("%+v", r)
	}
}

func TestSeekWhileBufferingDoesNotPause(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	// playing, but still loading after an earlier seek
	eval(t, ctx, `__mock.play(); __mock.mk.playbackState = 8`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 40 || r.Muted || r.Plays != 0 || r.State == 3 {
		t.Fatalf("%+v", r)
	}
}

func TestSeekThatStrandsThePlayerIsFinished(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, `__mock.play(); window.__stall = true`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 120.0), &ok)
	r := seekOutcome(t, ctx)
	if r.Time < 120 || r.Time > 121 || r.State != 2 {
		t.Fatalf("%+v", r)
	}
}

// fullPlayer is playing with its buffer full.
func fullPlayer(t *testing.T) context.Context {
	t.Helper()
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, `__mock.play(); window.__full = true`, nil)
	return ctx
}

func TestSeekOutsideWhatIsBeingHeardStartsWithAnEmptyBuffer(t *testing.T) {
	for name, c := range map[string]struct {
		old bool
		to  float64
	}{
		"back":                   {to: 81},
		"back, older audio held": {old: true, to: 81},
		"into the older audio":   {old: true, to: 5},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := fullPlayer(t)
			eval(t, ctx, fmt.Sprintf(`window.__old = %v`, c.old), nil)
			var ok bool
			eval(t, ctx, fmt.Sprintf(seekJS, c.to), &ok)
			if r := seekOutcome(t, ctx); r.Time != c.to || r.State != 2 {
				t.Fatalf("%+v", r)
			}
			var emptied bool
			eval(t, ctx, fmt.Sprintf(`__mock.kept.to === %v`, c.to+250), &emptied)
			if !emptied {
				t.Fatal("the buffer was not emptied")
			}
			// or the player would end the track after the next piece it adds
			var ending bool
			eval(t, ctx, `__mock.buffer.isAtEndOfStream`, &ending)
			if ending {
				t.Fatal("still marked as buffered to the end")
			}
		})
	}
}

func TestSeekWithinWhatIsBeingHeardKeepsTheBuffer(t *testing.T) {
	ctx := fullPlayer(t)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 91.0), &ok)
	seekOutcome(t, ctx)
	var kept bool
	eval(t, ctx, `!__mock.kept.empty && __mock.kept.to === 364`, &kept)
	if !kept {
		t.Fatal("the buffer was emptied")
	}
}

func TestAPauseThePlayerIgnoresIsRepeated(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, `window.__losePause = true`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 40 || r.State != 3 || r.Muted {
		t.Fatalf("%+v", r)
	}
}

func TestASeekAskedForWhilePausingAgainIsNotLost(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, fmt.Sprintf(`const pause = __mock.mk.pause;
	  __mock.mk.pause = () => { __mock.mk.pause = pause; %s; return pause(); }`, fmt.Sprintf(seekJS, 71.0)), nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 40.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 71 || r.State != 3 || r.Muted {
		t.Fatalf("%+v", r)
	}
}

func TestPlayPressedDuringAPausedSeekWithinTheBufferIsKept(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 91.0), &ok)
	eval(t, ctx, playPauseJS, &ok)
	if r := seekOutcome(t, ctx); r.Time != 91 || r.State != 2 || r.Muted {
		t.Fatalf("%+v", r)
	}
}

// Only the last of several presses has to be seen to hold.
func TestANewerSeekDoesNotWaitForTheOlderOneToSettle(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, `__mock.play()`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 91.0), &ok)
	eval(t, ctx, fmt.Sprintf(seekJS, 96.0), &ok)
	seekOutcome(t, ctx)
	var gap float64
	eval(t, ctx, `__mock.log.at[1] - __mock.log.at[0]`, &gap)
	if gap > 350 {
		t.Fatalf("the second seek was asked for %.0f ms after the first", gap)
	}
}

// The player drops old audio as it goes, and a seek then is put off.
func TestASeekWhileTheBufferIsBeingTrimmedIsNotLost(t *testing.T) {
	ctx := fullPlayer(t)
	// takes effect when seekToTime does, 100 ms after the request
	eval(t, ctx, `setTimeout(() => __mock.buffer.sourceBuffer.remove(0, 90), 95)`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 81.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 81 || r.State != 2 {
		t.Fatalf("%+v", r)
	}
}

// The notice that an old removal is done can arrive in the middle of a new one.
func TestASeekIsNotLostToALateNoticeFromAnEarlierTrim(t *testing.T) {
	ctx := fullPlayer(t)
	// done at 80 ms, announced at 110 ms; the seek starts at 100 ms
	eval(t, ctx, `window.__lag = 30; setTimeout(() => __mock.buffer.sourceBuffer.remove(0, 90), 60)`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 81.0), &ok)
	if r := seekOutcome(t, ctx); r.Time != 81 || r.State != 2 {
		t.Fatalf("%+v", r)
	}
}

// A put off seek that has run must not stay booked, or every later notice from
// the buffer runs it again, without end.
func TestASeekThatWasPutOffIsNotRunForEver(t *testing.T) {
	ctx := fullPlayer(t)
	// the seek arrives while this trim is still going on
	eval(t, ctx, `setTimeout(() => __mock.buffer.sourceBuffer.remove(0, 90), 95)`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 81.0), &ok)
	seekOutcome(t, ctx)
	eval(t, ctx, `__mock.buffer.sourceBuffer.remove(0, 70)`, nil)
	time.Sleep(200 * time.Millisecond)
	var booked bool
	eval(t, ctx, `!!__mock.buffer.seekWhenUpdated`, &booked)
	if booked {
		t.Fatal("the seek is still booked")
	}
}

// clock notes in the page when a condition first holds.
const clock = `window.__when = (cond) => { const i = setInterval(() => { if (cond()) { clearInterval(i); window.__at = performance.now(); } }, 5); }`

func TestAStrandedPlayerIsMovedPromptly(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, clock, nil)
	eval(t, ctx, `__mock.play(); window.__stall = true; __when(() => __mock.mk.currentPlaybackTime >= 120)`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 120.0), &ok)
	seekOutcome(t, ctx)
	var ms float64
	eval(t, ctx, `window.__at - __mock.log.at[0]`, &ms)
	if ms > 500 { // the player itself takes 100 ms in this mock
		t.Fatalf("moved after %.0f ms", ms)
	}
}

func TestASeekIsOverSoonAfterThePlayerArrives(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, seekMock, nil)
	eval(t, ctx, clock, nil)
	eval(t, ctx, `__mock.play()`, nil)
	var ok bool
	eval(t, ctx, fmt.Sprintf(seekJS, 91.0), &ok)
	eval(t, ctx, `__when(() => !window.__amtuiSeekRunning)`, nil)
	seekOutcome(t, ctx)
	var ms float64
	eval(t, ctx, `window.__at - __mock.log.at[0]`, &ms)
	// 100 ms to move, 80 ms still seeking, then the wait to be sure
	if ms > 440 {
		t.Fatalf("over after %.0f ms", ms)
	}
}
