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
  const kept = { from: 86, to: 364 };
  Object.defineProperty(el, 'buffered', { get: () => ({
    length: 1, start: () => kept.from, end: () => kept.to }) });
  let paused = true;
  Object.defineProperty(el, 'paused', { get: () => paused });
  Object.defineProperty(el, 'currentTime', {
    get: () => mk.currentPlaybackTime, set: (v) => { mk.currentPlaybackTime = v; } });
  const log = { plays: 0, seeks: [], audible: false };
  const mk = {
    playbackState: 3, currentPlaybackTime: 86, currentPlaybackDuration: 364,
    queue: { items: [], position: 0 },
    play() { log.plays++; if (!el.muted) log.audible = true;
      setTimeout(() => { mk.playbackState = 2; paused = false; }, 50); return new Promise(() => {}); },
    pause() { if (mk.playbackState !== 6)
      setTimeout(() => { mk.playbackState = 3; paused = true; }, 50); return new Promise(() => {}); },
    seekToTime(t) {
      log.seeks.push(t);
      setTimeout(() => {
        if (paused && (t < kept.from || t > kept.to)) return;
        if (t < kept.from) kept.from = t;
        // Seen in the real player: it drops what is behind the target and then
        // never moves there, saying it is playing all the while.
        if (window.__stall && t > mk.currentPlaybackTime) { kept.from = t; return; }
        mk.currentPlaybackTime = t;
        const before = mk.playbackState;
        mk.playbackState = 6;
        setTimeout(() => { mk.playbackState = before; }, 80);
      }, 100);
      return new Promise(() => {});
    },
  };
  window.__mock = { mk, el, log, play: () => { mk.playbackState = 2; paused = false; } };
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
