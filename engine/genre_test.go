package engine

import (
	"reflect"
	"testing"
)

const genreMock = `(() => {
  const song = (genres, extra) => ({ id: '7', type: 'songs', attributes: Object.assign({ name: 'S', genreNames: genres, playParams: {} }, extra) });
  window.__asked = [];
  window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', api: { music: async (path, params) => {
    window.__asked.push(path + ' ' + ((params || {}).l || ''));
    let data = [];
    if (path === '/v1/catalog/jp/songs/7') data = [song(['Hip-Hop/Rap', 'Music'])];
    if (path === '/v1/me/library/songs/i.1') data = [{ attributes: { genreNames: ['x'] }, relationships: { catalog: { data: [{ id: '7' }] } } }];
    if (path === '/v1/me/library/songs/i.upload') data = [{ attributes: { genreNames: ['Jazz'] } }];
    if (path.endsWith('/search')) return { data: { results: { songs: { data: [
      song([], { contentRating: 'explicit' }), Object.assign(song([], { contentRating: 'clean' }), { id: '8' })] } } } };
    return { data: { data } };
  } } }) };
  return true;
})()`

func TestGenresOfASong(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, genreMock, nil)
	e := &Engine{ctx: ctx}
	for id, want := range map[string][]string{
		"7": {"Hip-Hop/Rap", "Music"}, "i.1": {"Hip-Hop/Rap", "Music"}, "i.upload": {"Jazz"},
	} {
		got, err := e.Genres(id)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v", id, got, err)
		}
	}
	var asked []string
	eval(t, ctx, `window.__asked`, &asked)
	for _, a := range asked {
		// names are matched in English, whatever language the player is in
		if a[:len("/v1/catalog")] == "/v1/catalog" && a[len(a)-5:] != "en-US" {
			t.Errorf("asked %q", a)
		}
	}
}

func TestSearchSaysWhatIsExplicit(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, genreMock, nil)
	got, err := (&Engine{ctx: ctx}).Search("s")
	if err != nil || len(got) != 2 || !got[0].Explicit || got[1].Explicit {
		t.Fatalf("%+v %v", got, err)
	}
}
