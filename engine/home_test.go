package engine

import (
	"reflect"
	"testing"
)

const homeMock = `(() => {
  const item = (type, id, name, extra) => ({ type, id, attributes: Object.assign({ name, playParams: {} }, extra) });
  window.__asked = [];
  window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, params) => {
    window.__asked.push(path);
    if (path === '/v1/me/recommendations') {
      const group = (title, ...data) => ({ attributes: { title: { stringForDisplay: title } }, relationships: { contents: { data } } });
      return { data: { data: [
        group('Your Mixes', item('playlists', 'pl.pm-1', 'New Music Mix', { curatorName: 'Apple Music' })),
        group('Stations', item('stations', 'ra.2', 'Radio')),
        group('Because', item('albums', '7', 'Views', { artistName: 'Drake', contentRating: 'explicit', releaseDate: '2016-04-29' }),
          item('library-albums', 'l.3', 'Kept', { artistName: 'C' }))] } };
    }
    if (path.endsWith('/tracks')) return { data: { data: [item('songs', '5', path)] } };
    return { data: { data: [] } };
  } } }) };
  return true;
})()`

func summary(items []LibraryItem) (out []string) {
	for _, it := range items {
		out = append(out, it.Group+"|"+it.Kind+"|"+it.ID+"|"+it.Title+"|"+it.Artist)
	}
	return out
}

func TestMadeForYou(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, homeMock, nil)
	e := &Engine{ctx: ctx}
	want := []string{"Your Mixes|playlist|pl.pm-1|New Music Mix|Apple Music",
		"Because|album|7|Views|Drake", "Because|album|l.3|Kept|C"}
	got, err := e.LibrarySection("made")
	if err != nil || !reflect.DeepEqual(summary(got), want) {
		t.Fatalf("%q %v", summary(got), err)
	}
	if !got[1].Explicit || got[1].Year != 2016 {
		t.Errorf("%+v", got[1])
	}
}

func TestTracksOfCatalogAndLibraryLists(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, homeMock, nil)
	e := &Engine{ctx: ctx}
	for _, c := range []struct{ kind, id, path string }{
		{"album", "7", "/v1/catalog/jp/albums/7/tracks"},
		{"playlist", "pl.pm-1", "/v1/catalog/jp/playlists/pl.pm-1/tracks"},
		{"album", "l.3", "/v1/me/library/albums/l.3/tracks"},
		{"playlist", "p.1", "/v1/me/library/playlists/p.1/tracks"},
	} {
		got, err := e.LibraryTracks(c.kind, c.id)
		if err != nil || len(got) != 1 || got[0].Title != c.path {
			t.Errorf("%s: %q %v", c.id, summary(got), err)
		}
	}
}
