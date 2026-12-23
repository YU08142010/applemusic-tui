package engine

import (
	"fmt"
	"slices"
	"testing"
)

const moreMock = `(() => {
  window.__calls = [];
  const res = (data) => ({ data: { data } });
  const it = (id, type, name, more) => ({ id, type, attributes: { name, artistName: 'A', playParams: { id }, ...more } });
  window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, params) => {
    __calls.push(path);
    if (path === '/v1/me/recent/played/tracks') return res([it('1', 'songs', 'Song'), it('i.2', 'library-songs', 'Mine'), it('1', 'songs', 'Song')]);
    if (path === '/v1/me/recent/played') return res([it('l.1', 'library-albums', 'Album')]);
    if (path === '/v1/catalog/jp/search/suggestions') return { data: { results: { suggestions: [
      { kind: 'terms', searchTerm: params.term + 'line', displayTerm: params.term + 'line' }, { kind: 'terms', searchTerm: 'hotel' }] } } };
    if (path === '/v1/me/music-summaries') return res([{ id: 'year-2026', views: {
      'top-songs': { data: [{ relationships: { song: { data: [{ id: '9', type: 'songs' }] } } }] },
      'top-albums': { data: [{ relationships: { album: { data: [it('8', 'albums', 'Big')] } } }] },
      'top-artists': { data: [{ relationships: { artist: { data: [it('7', 'artists', 'Drake')] } } }] } } }]);
    if (path === '/v1/catalog/jp/songs') return res([it(params.ids, 'songs', 'Fetched')]);
    if (path === '/v1/catalog/jp/artists/5') return res([{ id: '5', attributes: { name: 'D' }, views: {
      'latest-release': { data: [it('a1', 'albums', 'New', { releaseDate: '2026-01-02' })] },
      singles: { data: [it('a2', 'albums', 'One')] },
      'similar-artists': { data: [it('6', 'artists', 'Future')] } } }]);
    return { data: { errors: [{ title: 'no such path' }] } };
  } } }) };
})()`

func more(t *testing.T) *Engine {
	ctx := testPage(t)
	eval(t, ctx, moreMock, nil)
	return &Engine{ctx: ctx}
}

func named(items []LibraryItem) (out []string) {
	for _, x := range items {
		out = append(out, fmt.Sprintf("%s/%s:%s", x.Group, x.Kind, x.Title))
	}
	return
}

func TestRecentSongsAndReplay(t *testing.T) {
	e := more(t)
	for section, want := range map[string][]string{
		"recent": {"Songs/song:Song", "Songs/song:Mine", "Albums & Playlists/album:Album"},
		"replay": {"Songs/song:Fetched", "Albums/album:Big", "Artists/artist:Drake"},
	} {
		got, err := e.LibrarySection(section)
		if err != nil || !slices.Equal(named(got), want) {
			t.Errorf("%s: %q %v", section, named(got), err)
		}
	}
}

func TestSuggestionsAndTheRestOfAnArtist(t *testing.T) {
	e := more(t)
	got, err := e.Suggestions("hot")
	if err != nil || !slices.Equal(got, []string{"hotline", "hotel"}) {
		t.Fatalf("%q %v", got, err)
	}
	a, err := e.Artist("5")
	if err != nil || len(a.Latest) != 1 || a.Latest[0].Album != "2026" || len(a.Singles) != 1 || len(a.Similar) != 1 || a.Similar[0].Kind != "artist" {
		t.Fatalf("%+v %v", a, err)
	}
}
