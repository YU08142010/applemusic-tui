package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const skipMock = `(() => {
  const items = [0, 1, 2, 3, 4].map((n) => ({ id: 's' + n, attributes: { name: 'Song ' + n, durationInMillis: 1000 * (100 + n) } }));
  const log = { changes: [], skips: [] };
  const mk = {
    playbackState: 2, currentPlaybackTime: 50, currentPlaybackDuration: 100, repeatMode: 0,
    queue: { items, position: 0 }, nowPlayingItem: items[0],
    changeToMediaAtIndex(i) {
      log.changes.push(i);
      setTimeout(() => { mk.queue.position = i; mk.nowPlayingItem = items[i]; mk.currentPlaybackTime = 0; }, 50);
      return new Promise(() => {});
    },
    skipToNextItem() { log.skips.push(1); return new Promise(() => {}); },
    skipToPreviousItem() { log.skips.push(-1); return new Promise(() => {}); },
  };
  window.__mock = { mk, log };
  window.MusicKit = { getInstance: () => mk };
})()`

func press(t *testing.T, ctx context.Context, steps ...int) {
	t.Helper()
	var ok bool
	for _, step := range steps {
		eval(t, ctx, fmt.Sprintf(skipJS, step), &ok)
	}
}

func skipped(t *testing.T, ctx context.Context) (changes, skips []int) {
	t.Helper()
	waitForJS(t, ctx, `!window.__amtuiJumpRunning`, 5*time.Second)
	var raw string
	eval(t, ctx, `JSON.stringify(__mock.log)`, &raw)
	var log struct{ Changes, Skips []int }
	if err := json.Unmarshal([]byte(raw), &log); err != nil {
		t.Fatal(err)
	}
	return log.Changes, log.Skips
}

func TestSeveralSkipsLoadOnlyTheLastTrack(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	press(t, ctx, 1, 1, 1)
	changes, skips := skipped(t, ctx)
	if fmt.Sprint(changes) != "[3]" || len(skips) != 0 {
		t.Fatalf("changes %v, skips %v", changes, skips)
	}
}

func TestTheStateShowsWhereSkippingIsHeaded(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	press(t, ctx, 1, 1)
	var raw string
	if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS, &raw, awaitPromise)); err != nil {
		t.Fatal(err)
	}
	var st struct {
		Now      struct{ ID string }
		QueuePos int     `json:"queuePos"`
		Pos      float64 `json:"pos"`
		Dur      float64 `json:"dur"`
	}
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatal(err)
	}
	if st.Now.ID != "s2" || st.QueuePos != 2 || st.Pos != 0 || st.Dur != 102 {
		t.Fatalf("%+v", st)
	}
}

func TestSkippingBackToThePlayingTrackLoadsNothing(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	press(t, ctx, 1, -1)
	if changes, skips := skipped(t, ctx); len(changes) != 0 || len(skips) != 0 {
		t.Fatalf("changes %v, skips %v", changes, skips)
	}
}

func TestSkipsAtTheEndsAndWithRepeat(t *testing.T) {
	for name, c := range map[string]struct {
		repeat, step   int
		changes, skips string
	}{
		"back at the first track": {0, -1, "[]", "[-1]"},
		"around with repeat all":  {2, -1, "[4]", "[]"},
		"repeat one":              {1, 1, "[]", "[1]"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testPage(t)
			eval(t, ctx, skipMock, nil)
			eval(t, ctx, fmt.Sprintf(`__mock.mk.repeatMode = %d`, c.repeat), nil)
			press(t, ctx, c.step)
			changes, skips := skipped(t, ctx)
			if fmt.Sprint(changes) != c.changes || fmt.Sprint(skips) != c.skips {
				t.Fatalf("changes %v, skips %v", changes, skips)
			}
		})
	}
}

func TestSkipsPressedSlowlyStillLoadOnlyTheLastTrack(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	press(t, ctx, 1)
	time.Sleep(200 * time.Millisecond)
	press(t, ctx, 1)
	if changes, _ := skipped(t, ctx); fmt.Sprint(changes) != "[2]" {
		t.Fatalf("changes %v", changes)
	}
}

// The queue on screen is the whole queue, however long, or the playing track
// drops out of it.
func TestStateCarriesTheWholeQueue(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	eval(t, ctx, `__mock.mk.queue.items = Array.from({ length: 1000 }, (_, n) => ({ id: 's' + n,
	  attributes: { name: 'Song ' + n, artistName: 'An artist', albumName: 'An album', durationInMillis: 200000,
	    artwork: { url: 'https://example.com/image/thumb/Music/v4/00/11/22/abcdef/{w}x{h}bb.jpg' } } }));
	  __mock.mk.queue.position = 640;`, nil)
	e := &Engine{ctx: ctx}
	start := time.Now()
	st, err := e.State()
	t.Logf("state of 1000 tracks took %v", time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Queue) != 1000 || st.QueuePos != 640 || st.Queue[640].Title != "Song 640" {
		t.Fatalf("%d tracks, at %d", len(st.Queue), st.QueuePos)
	}
}
