package engine

import (
	"testing"
	"time"
)

const editMock = `(() => {
  const item = (id) => ({ id, attributes: { name: id } });
  const mk = { shuffleMode: 0, playbackState: 2, storefrontId: 'jp', queue: { position: 1, items: ['a', 'b', 'c', 'd'].map(item),
      remove(i) { this.items.splice(i, 1); } },
    playLater({ songs }) { setTimeout(() => mk.queue.items.push(...songs.map(item)), 100); return new Promise(() => {}); },
    api: { music: async (path) => {
      if (path === '/v1/me/library/songs/i.gone') return { data: { data: [{ relationships: { catalog: { data: [] } } }] } };
      if (path === '/v1/me/library/songs/i.1') return { data: { data: [{ relationships: { catalog: { data: [{ id: '7' }] } } }] } };
      if (path === '/v1/catalog/jp/songs/7') return { data: { data: [{ relationships: {
        albums: { data: [{ id: '70', attributes: { name: 'Album', artistName: 'Who', artwork: { url: 'u' } } }] },
        artists: { data: [{ id: '700' }] } } }] } };
      throw new Error('not found ' + path);
    } } };
  window.MusicKit = { getInstance: () => mk };
  window.__mock = mk;
})()`

const queueIDs = `__mock.queue.items.map((i) => i.id + (i.__amtuiLast ? '+' : '')).join(' ')`

func TestSongsPlayedLastGoToTheEndAndAreMarked(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, editMock, nil)
	e := &Engine{ctx: ctx}
	if err := e.QueueSongsLast([]string{"x"}); err != nil {
		t.Fatal(err)
	}
	waitForJS(t, ctx, queueIDs+` === 'a b c d x+'`, 5*time.Second)
	st, err := e.State()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Queue[4].Last || st.Queue[4].Next || st.Queue[3].Last {
		t.Errorf("queue = %+v", st.Queue)
	}
}

func TestOnlyAnUpcomingSongIsRemoved(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, editMock, nil)
	e := &Engine{ctx: ctx}
	for _, c := range []struct {
		i    int
		id   string
		want string
	}{
		{1, "b", "a b c d"}, // playing
		{0, "a", "a b c d"}, // played
		{2, "d", "a b c d"}, // no longer the song there
		{2, "c", "a b d"},
	} {
		if err := e.RemoveFromQueue(c.i, c.id); err != nil {
			t.Fatal(err)
		}
		var got string
		eval(t, ctx, queueIDs, &got)
		if got != c.want {
			t.Errorf("remove %d %s: %q, want %q", c.i, c.id, got, c.want)
		}
	}
}

func TestSongLinks(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, editMock, nil)
	e := &Engine{ctx: ctx}
	for _, id := range []string{"i.1", "7"} {
		got, err := e.SongLinks(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.ArtistID != "700" || got.Album.ID != "70" || got.Album.Kind != "album" || got.Album.Title != "Album" || got.Album.Artist != "Who" || got.Album.Art != "u" {
			t.Errorf("%s: %+v", id, got)
		}
	}
	if _, err := e.SongLinks("i.gone"); err == nil {
		t.Error("a song not sold has no album to open")
	}
}
