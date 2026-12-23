package engine

import (
	"testing"
	"time"
)

// Like the real player: playNext puts new items after the current one and keeps
// the ones already there.
const upNextMock = `(() => {
  const item = (id) => ({ id, attributes: { name: id } });
  const mk = { shuffleMode: 1, playbackState: 2, queue: { position: 1, items: ['a', 'b', 'c'].map(item) },
    playNext({ songs }) {
      setTimeout(() => mk.queue.items.splice(mk.queue.position + 1, 0, ...songs.map(item)), 100);
      return new Promise(() => {});
    } };
  window.MusicKit = { getInstance: () => mk };
  window.__mock = mk;
})()`

func TestSongsPlayedNextAreMarked(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, upNextMock, nil)
	e := &Engine{ctx: ctx}
	if err := e.QueueSongsNext([]string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	waitForJS(t, ctx, `__mock.queue.items.map((i) => i.id + (i.__amtuiNext ? '*' : '')).join(' ') === 'a b x* y* c'`, 5*time.Second)
	st, err := e.State()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, false, true, true, false} {
		if st.Queue[i].Next != want {
			t.Errorf("queue[%d] %s next = %v, want %v", i, st.Queue[i].ID, st.Queue[i].Next, want)
		}
	}
}

func TestShuffleIsSetAndAnEarlierHoldIsDropped(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, upNextMock, nil)
	e := &Engine{ctx: ctx}
	eval(t, ctx, `window.__amtuiShuffleHeld = 3; true`, nil)
	for _, on := range []bool{false, true} {
		if err := e.SetShuffle(on); err != nil {
			t.Fatal(err)
		}
		var got bool
		eval(t, ctx, `__mock.shuffleMode === 1 && !window.__amtuiShuffleHeld`, &got)
		if got != on {
			t.Errorf("shuffle %v: got %v", on, got)
		}
		var held int
		eval(t, ctx, `window.__amtuiShuffleHeld | 0`, &held)
		if held != 0 {
			t.Errorf("hold left at %d", held)
		}
	}
}

func TestAlbumTracksCarryTheirPlaceOnTheDisc(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `(() => {
	  window.MusicKit = { getInstance: () => ({ api: { music: async () => ({ data: { data: [
	    { id: 'i.1', type: 'library-songs', attributes: { name: 'n', discNumber: 2, trackNumber: 7, releaseDate: '1968-11-22', artwork: { url: 'u/{w}x{h}' } } },
	  ] } }) } }) };
	  return true;
	})()`, nil)
	got, err := (&Engine{ctx: ctx}).LibraryTracks("album", "l.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Disc != 2 || got[0].Number != 7 || got[0].Year != 1968 || got[0].Art != "u/{w}x{h}" {
		t.Fatalf("got %+v", got)
	}
}
