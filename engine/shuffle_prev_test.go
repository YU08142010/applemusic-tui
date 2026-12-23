package engine

import (
	"testing"
	"time"
)

// Like the real player: shuffling puts the playing song first and mixes all the
// others, and unshuffling brings the first order back.
const shuffleQueueMock = `(() => {
  const item = (id, next) => ({ id, attributes: { name: id }, __amtuiNext: next });
  const original = [item('a'), item('b'), item('x', true), item('y', true), item('c'), item('d')];
  const q = {
    _queueItems: original.map((i) => ({ item: i })), position: 1,
    get items() { return this._queueItems.map((w) => w.item); },
    spliceQueueItems(at, n, add) { return this._queueItems.splice(at, n, ...add); },
  };
  let mode = 0;
  const mk = { queue: q, playbackState: 2,
    get shuffleMode() { return mode; },
    set shuffleMode(v) {
      if (v === mode) return;
      mode = v;
      const now = q._queueItems[q.position];
      if (v === 1) {
        q._queueItems = [now, ...q._queueItems.filter((w) => w !== now).reverse()];
        q.position = 0;
      } else {
        q._queueItems = original.map((i) => q._queueItems.find((w) => w.item === i));
        q.position = q._queueItems.indexOf(now);
      }
    } };
  window.MusicKit = { getInstance: () => mk };
  window.__mock = mk;
})()`

const queueOrder = `__mock.queue.items.map((i, n) => (n === __mock.queue.position ? '>' : '') + i.id).join(' ')`

func TestShuffleLeavesPlayingNextInPlace(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shuffleQueueMock, nil)
	e := &Engine{ctx: ctx}
	order := func() (s string) { eval(t, ctx, queueOrder, &s); return }
	if err := e.ToggleShuffle(); err != nil {
		t.Fatal(err)
	}
	if got := order(); got != ">b x y d c a" {
		t.Errorf("shuffled: %s", got)
	}
	// the song playing is now one that was behind the chosen ones in the first order
	eval(t, ctx, `__mock.queue.position = 3; true`, nil)
	eval(t, ctx, `__mock.queue._queueItems.forEach((w) => { w.item.__amtuiNext = w.item.id === 'c'; }); true`, nil)
	if err := e.ToggleShuffle(); err != nil {
		t.Fatal(err)
	}
	// d is playing; c, chosen next, stays right after it in the first order
	if got := order(); got != "a b x y >d c" {
		t.Errorf("unshuffled: %s", got)
	}
}

func TestShuffleMovesChosenSongsFromBeforeThePlayingOne(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shuffleQueueMock, nil)
	e := &Engine{ctx: ctx}
	var got string
	if err := e.ToggleShuffle(); err != nil {
		t.Fatal(err)
	}
	// playing d, with x and y still to come: unshuffled they would be behind it
	eval(t, ctx, `(() => { const q = __mock.queue; q._queueItems = ['b','d','x','y','c','a'].map((id) => q._queueItems.find((w) => w.item.id === id)); q.position = 1; return true; })()`, nil)
	if err := e.ToggleShuffle(); err != nil {
		t.Fatal(err)
	}
	eval(t, ctx, queueOrder, &got)
	if got != "a b c >d x y" {
		t.Errorf("queue = %s", got)
	}
}

// Shuffle held back while a chosen song starts still counts as on.
func TestShuffleKeyDuringAHeldShuffle(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shuffleQueueMock, nil)
	e := &Engine{ctx: ctx}
	eval(t, ctx, `window.__amtuiShuffleHeld = 2; true`, nil)
	st, err := e.State()
	if err != nil || !st.Shuffle {
		t.Fatalf("shuffle %v, %v", st.Shuffle, err)
	}
	if err := e.ToggleShuffle(); err != nil {
		t.Fatal(err)
	}
	var off bool
	eval(t, ctx, `__mock.shuffleMode === 0 && !window.__amtuiShuffleHeld`, &off)
	if !off {
		t.Error("shuffle should be off and stay off")
	}
}

func TestPreviousRestartsASongPastItsStart(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, skipMock, nil)
	eval(t, ctx, `__mock.mk.queue.position = 2; __mock.mk.seekToTime = async (t) => { __mock.mk.currentPlaybackTime = t; }; true`, nil)
	e := &Engine{ctx: ctx}
	if err := e.Prev(); err != nil {
		t.Fatal(err)
	}
	waitForJS(t, ctx, `__mock.mk.currentPlaybackTime === 0 && !window.__amtuiSeekRunning`, 5*time.Second)
	if changes, skips := skipped(t, ctx); len(changes)+len(skips) != 0 {
		t.Errorf("left the song: %v %v", changes, skips)
	}
	eval(t, ctx, `__mock.mk.currentPlaybackTime = 2; true`, nil)
	if err := e.Prev(); err != nil {
		t.Fatal(err)
	}
	if changes, _ := skipped(t, ctx); len(changes) != 1 || changes[0] != 1 {
		t.Errorf("changes = %v, want the song before", changes)
	}
}
