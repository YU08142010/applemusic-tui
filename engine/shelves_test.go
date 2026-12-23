package engine

import (
	"reflect"
	"strings"
	"testing"
)

const shelvesMock = `(() => {
  const res = (data, extra) => ({ data: { data, ...extra } });
  const x = (id, type, name, more) => ({ id, type, attributes: { name, artistName: 'A', ...more } });
  const play = { playParams: {} };
  const artist = (name, roles) => ({ type: 'credit-artists', attributes: { name, roleNames: roles } });
  const mk = { storefrontId: 'jp', queue: { items: [] }, api: { music: async (path, params) => {
    const top = /\/artists\/(\w+)\/view\/top-songs$/.exec(path);
    if (top) return res([x(top[1] + '1', 'songs', top[1] + ' one', play), x('same', 'songs', 'Shared', play)]);
    if (path === '/v1/catalog/jp/artists/7/view/similar-artists') return res([x('b', 'artists', 'B'), x('c', 'artists', 'C')]);
    if (path === '/v1/catalog/jp/songs/1/credits') return res([
      { attributes: { title: 'PERFORMING ARTISTS' }, relationships: { 'credit-artists': { data: [artist('米津玄師', ['Vocals', 'Piano'])] } } },
      { attributes: { title: 'EMPTY' }, relationships: {} }]);
    if (path === '/v1/catalog/jp/songs/1/audio-analysis') return res([{ attributes: {
      bpm: { beginning: 66, main: 67, ending: 67, percentDeviation: 0.1 }, key: { main: { tonic: 'D', mode: 'minor' } },
      beats: { beatsInMilliseconds: [27, 914], barsInMilliseconds: [27] }, energy: 1 } }]);
    if (path === '/v1/catalog/jp/songs/2/audio-analysis') return { data: { errors: [{ title: 'Resource Not Found', status: '404' }] } };
    if (path === '/v1/catalog/jp/songs/1') return res([{ id: '1', attributes: {}, relationships: { albums: { data: [{ id: '9' }] } } }]);
    if (path === '/v1/catalog/jp/albums/9') return res([x('9', 'albums', 'Views', { editorialNotes: { standard: 'On <i>Views</i>,<br>a tower &amp; a coat.', short: 's' } })]);
    if (path === '/v1/catalog/jp/genres') return res([x('34', 'genres', 'Music'), x('14', 'genres', 'Pop'), x('27', 'genres', 'J-Pop')]);
    if (path === '/v1/catalog/jp/charts' && params.genre === '14') return { data: { results: { songs: [{ data: [x('5', 'songs', 'Hit', play)] }] } } };
    if (path === '/v1/me/library/recently-added') return res([x('l.1', 'library-albums', 'New Album'), x('p.2', 'library-playlists', 'New List')]);
    if (path === '/v1/me/recommendations') return res([
      { attributes: { kind: 'music-recommendations', resourceTypes: ['albums'], hasSeeAll: false }, relationships: { contents: { data: [x('1', 'albums', 'More From')] } } },
      { attributes: { kind: 'recently-played', resourceTypes: ['albums'], hasSeeAll: true }, relationships: { contents: { data: [x('2', 'albums', 'Played')] } } },
      { attributes: { kind: 'music-recommendations', resourceTypes: ['albums'], hasSeeAll: true }, relationships: { contents: { data: [x('3', 'albums', 'Brand New', { releaseDate: '2026-12-18' })] } } }]);
    return { data: { errors: [{ title: 'no such path ' + path }] } };
  } } };
  window.MusicKit = { getInstance: () => mk };
})()`

func shelves(t *testing.T) *Engine {
	ctx := testPage(t)
	eval(t, ctx, shelvesMock, nil)
	return &Engine{ctx: ctx}
}

func titles(items []LibraryItem) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Kind+":"+it.Title)
	}
	return strings.Join(out, ", ")
}

func TestShelves(t *testing.T) {
	e := shelves(t)
	for section, want := range map[string]string{
		"added": "album:New Album, playlist:New List",
	} {
		items, err := e.LibrarySection(section)
		if got := titles(items); err != nil || got != want {
			t.Errorf("%s = %q %v", section, got, err)
		}
	}
}

func TestCreditsAndNotes(t *testing.T) {
	e := shelves(t)
	got, err := e.Credits("1")
	if err != nil || len(got) != 1 || got[0].Title != "PERFORMING ARTISTS" ||
		!reflect.DeepEqual(got[0].People, []Credit{{Name: "米津玄師", Roles: []string{"Vocals", "Piano"}}}) {
		t.Errorf("credits %+v %v", got, err)
	}
	note, err := e.Editorial("1")
	if want := (Note{Title: "Views", Text: "On Views,\na tower & a coat."}); err != nil || note != want {
		t.Errorf("note %+v %v", note, err)
	}
}

func TestAudioAnalysis(t *testing.T) {
	e := shelves(t)
	got, err := e.AudioAnalysis("1")
	if want := (Analysis{BPM: 67, Key: "D minor", Beats: []int{27, 914}, Bars: []int{27}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v", got, err)
	}
	// none for a song is no error; anything else is
	if got, err := e.AudioAnalysis("2"); err != nil || got.BPM != 0 || got.Key != "" {
		t.Errorf("missing: %+v %v", got, err)
	}
	if _, err := e.AudioAnalysis("3"); err == nil {
		t.Error("swallowed a failure")
	}
}

func TestKeyName(t *testing.T) {
	for tonic, want := range map[string]string{
		"D": "D", "c#": "C♯", "C♯": "C♯", "CSharp": "C♯", "F_SHARP": "F♯", "Db": "D♭", "B♭": "B♭",
		"bFlat": "B♭", "b": "B", "H?": "H?",
	} {
		if got := keyName(tonic, "Minor"); got != want+" minor" {
			t.Errorf("%q is %q", tonic, got)
		}
	}
	if got := keyName("", "major"); got != "" {
		t.Errorf("no tonic is %q", got)
	}
}
