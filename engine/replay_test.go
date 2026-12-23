package engine

import (
	"testing"
	"time"
)

// A queue that has played to its end: the player stays on the last place with no
// song loaded (state 10), and there play() does nothing.
const finishedMock = `(() => {
  const mk = { playbackState: 10, nowPlayingItem: null, asked: [],
    queue: { position: 1, items: [{ id: 'a' }, { id: 'b' }] },
    changeToMediaAtIndex(i) {
      mk.asked.push(i);
      setTimeout(() => { mk.queue.position = i; mk.nowPlayingItem = mk.queue.items[i]; mk.playbackState = 2; }, 50);
      return new Promise(() => {});
    },
    play() { return Promise.resolve(); } };
  window.MusicKit = { getInstance: () => mk };
  window.__mock = mk;
})()`

func TestAFinishedQueuePlaysAgain(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(*Engine) error
		want string
	}{
		{"the last song chosen again", func(e *Engine) error { return e.JumpTo(1) }, "1"},
		{"play", (*Engine).PlayPause, "0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := testPage(t)
			eval(t, ctx, finishedMock, nil)
			if err := c.do(&Engine{ctx: ctx}); err != nil {
				t.Fatal(err)
			}
			waitForJS(t, ctx, `__mock.playbackState === 2 && __mock.asked.join() === '`+c.want+`'`, 3*time.Second)
		})
	}
}
