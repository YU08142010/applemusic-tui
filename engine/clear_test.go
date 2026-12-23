package engine

import (
	"testing"
	"time"
)

const clearMock = `
  window.__log = [];
  const items = ['a', 'b', 'c', 'd'].map((id) => ({ id }));
  const q = window.__q = { items, position: 1, remove(i) { this.items.splice(i, 1); } };
  window.__mk = { queue: q, shuffleMode: 0,
    stop: async () => window.__log.push('stop'),
    clearQueue: async () => { window.__log.push('clear'); q.items.length = 0; q.position = -1; } };
  window.MusicKit = { getInstance: () => window.__mk };
  true`

func TestClearUpNextKeepsThePlayingSong(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, clearMock, nil)
	eval(t, ctx, clearUpNextJS, nil)
	var left string
	eval(t, ctx, `window.__q.items.map((i) => i.id).join()`, &left)
	if left != "a,b" {
		t.Errorf("left %q", left)
	}
}

func TestClearUpNextKeepsTheSongBeingJumpedTo(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, clearMock, nil)
	eval(t, ctx, `window.__amtuiPlayGeneration = 3; window.__amtuiJumpQueue = 3;
	  window.__amtuiJumpRunning = true; window.__amtuiJumpTarget = 2; true`, nil)
	eval(t, ctx, clearUpNextJS, nil)
	var left string
	eval(t, ctx, `window.__q.items.map((i) => i.id).join()`, &left)
	if left != "a,b,c" {
		t.Errorf("left %q", left)
	}
}

func TestClearQueueStopsAndForgetsWhatWasPending(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, clearMock, nil)
	eval(t, ctx, `window.__amtuiPlayGeneration = 3; window.__amtuiResume = { generation: 3 };
	  window.__amtuiStation = true; window.__amtuiShuffleOwed = true; true`, nil)
	eval(t, ctx, clearQueueJS, nil)
	waitForJS(t, ctx, `window.__q.items.length === 0`, 2*time.Second)
	var ok bool
	eval(t, ctx, `window.__log.join() === 'stop,clear' && window.__amtuiPlayGeneration === 4 &&
	  window.__amtuiResume === null && !window.__amtuiStation && window.__mk.shuffleMode === 1`, &ok)
	if !ok {
		t.Error("something was left pending")
	}
}
