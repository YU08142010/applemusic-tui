package engine

import (
	"slices"
	"testing"
)

const searchMock = `(() => {
  window.calls = [];
  const item = (type, id, extra) => ({ id, type, attributes: { name: id, artistName: 'a', durationInMillis: 1000, playParams: {}, ...extra } });
  const song = item('songs', 's1'), artist = item('artists', 'r1'), album = item('albums', 'l1');
  window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, params) => {
    window.calls.push(path + ' ' + (params.types || params.offset || 0));
    if (path.endsWith('/search')) return { data: {
      meta: { results: { order: ['topResults', 'albums', 'songs', 'playlists', 'artists'] } },
      results: {
        topResults: { data: [artist, song, item('music-videos', 'v1')] },
        songs: { data: [song, item('songs', 's2')] },
        albums: { data: [album] },
        playlists: { data: [item('playlists', 'pl.1', { artistName: undefined, curatorName: 'curator' })] },
        artists: { data: [artist] },
      } } };
    const offset = params.offset || 0;
    const data = [item('songs', 't' + offset), item('music-videos', 'v' + offset),
      item('songs', 'gone' + offset, { playParams: undefined })];
    return { data: { data, next: offset ? undefined : 'more' } };
  } } }) };
  return true;
})()`

func ids(tracks []Track) []string {
	var out []string
	for _, t := range tracks {
		out = append(out, t.Kind+" "+t.ID)
	}
	return out
}

// Apple's best matches lead, then the kinds in the order Apple ranks them.
func TestSearchIsOneListOfEveryKind(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, searchMock, &ok)
	e := &Engine{ctx: ctx}

	got, err := e.Search("x")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"artist r1", "song s1", "album l1", "song s2", "playlist pl.1"}
	if !slices.Equal(ids(got), want) {
		t.Errorf("results = %v, want %v", ids(got), want)
	}
	if got[4].Artist != "curator" || got[1].Duration == 0 {
		t.Errorf("details lost: %+v %+v", got[4], got[1])
	}
}

// Only songs that can be played: one video or delisted song fails a queue.
func TestCatalogTracksAreThePlayableSongs(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, searchMock, &ok)
	e := &Engine{ctx: ctx}

	got, err := e.CatalogTracks("album", "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "t0" || got[1].ID != "t100" || got[0].Kind != "song" {
		t.Errorf("tracks = %+v", got)
	}
	var calls []string
	eval(t, ctx, "window.calls", &calls)
	if len(calls) == 0 || calls[0] != "/v1/catalog/jp/albums/123/tracks 0" {
		t.Errorf("calls = %v", calls)
	}
	if _, err := e.CatalogTracks("artist", "1"); err == nil {
		t.Error("an artist has no track list")
	}
}
