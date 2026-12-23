package engine

import (
	"strings"
	"testing"
	"time"
)

// A shuffling player mixes up a new queue and then starts at the same place in
// it, which is some other song than the one chosen.
const shufflingMock = `(() => {
  const mk = { shuffleMode: 1, playbackState: 0, queue: { position: 0, items: [] }, nowPlayingItem: null, asked: [],
    setQueue({ songs, startWith }) {
      const list = mk.shuffleMode === 1 ? songs.slice().reverse() : songs.slice();
      mk.asked.push(list.join(' '));
      setTimeout(() => { mk.queue.items = list.map((id) => ({ id })); mk.queue.position = startWith; mk.nowPlayingItem = mk.queue.items[startWith]; mk.playbackState = 2; }, 100);
      return new Promise(() => {});
    } };
  window.MusicKit = { getInstance: () => mk };
  window.__mock = mk;
})()`

func TestPlayingASongFromAListWhileShuffling(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shufflingMock, nil)
	e := &Engine{ctx: ctx}
	// the second call comes before the first has started
	for _, start := range []int{0, 2} {
		if err := e.PlaySongs([]string{"a", "b", "c"}, start); err != nil {
			t.Fatal(err)
		}
	}
	waitForJS(t, ctx, `__mock.shuffleMode === 1 && !!__mock.nowPlayingItem && __mock.nowPlayingItem.id === 'c'`, 5*time.Second)
	var asked string
	eval(t, ctx, `__mock.asked.join(', ')`, &asked)
	if strings.Contains(asked, "c b a") {
		t.Errorf("queued shuffled: %s", asked)
	}
}
