package engine

// Everything that writes to the account is tried only against this mock.

import (
	"slices"
	"strings"
	"testing"
)

const socialMock = `(() => {
  window.__calls = [];
  const res = (data, extra) => ({ data: { data, ...extra } });
  const item = (id, type, name, more) => ({ id, type, attributes: { name, artistName: 'A', ...more } });
  const song = (id) => ({ id, attributes: { playParams: { id } } });
  const q = { position: 0, _queueItems: ['a','b','c','d','e'].map((id) => ({ item: song(id) })),
    get items() { return this._queueItems.map((w) => w.item); },
    spliceQueueItems(at, n, add) { return this._queueItems.splice(at, n, ...(add || []).map((x) => x.item ? x : { item: x })).map((w) => w.item); } };
  q.items[1].__amtuiNext = true;
  // writes go straight to the server: the player's own call cannot tell an
  // empty success from an empty refusal
  window.fetch = async (url, o) => {
    const u = new URL(url);
    if (o.headers.Authorization !== 'Bearer dev' || o.headers['Media-User-Token'] !== 'user') return new Response(null, { status: 401 });
    __calls.push([o.method, u.host, decodeURIComponent(u.pathname + u.search), o.body || '']);
    if (window.__status) return new Response(window.__body || null, { status: window.__status });
    return new Response(null, { status: o.method === 'POST' ? 202 : 204 });
  };
  const mk = { storefrontId: 'jp', queue: q, developerToken: 'dev', musicUserToken: 'user', api: { music: async (path, params, opt) => {
    if (opt) throw new Error('a write through the player');
    __calls.push(['GET', path]);
    if (path === '/v1/me/ratings/songs') return res([{ id: '1', attributes: { value: 1 } }, { id: '2', attributes: { value: -1 } }]);
    if (path === '/v1/me/ratings/library-songs') return res([{ id: 'i.a', attributes: { value: 1 } }]);
    if (path === '/v1/catalog/jp/songs/1') return res([{ id: '1', relationships: { library: { data: [{ id: 'i.a' }] } } }]);
    if (path === '/v1/catalog/jp/songs/2') return res([{ id: '2' }]);
    if (path === '/v1/catalog/jp/albums/9') return res([{ id: '9', relationships: { library: { data: [{ id: 'l.9' }] } } }]);
    if (path === '/v1/catalog/jp/albums/8') return res([{ id: '8', relationships: { library: { data: [] } } }]);
    if (path === '/v1/catalog/jp/playlists/pl.x') return res([{ id: 'pl.x', relationships: { library: { data: [{ id: 'p.followed' }] } } }]);
    if (path === '/v1/me/library/playlists/p.followed') return res([item('p.followed', 'library-playlists', 'F', { canEdit: false, canDelete: true })]);
    if (path === '/v1/me/library/playlists/p.1') return res([item('p.1', 'library-playlists', 'Mine', { canEdit: true, canDelete: true })]);
    if (path === '/v1/me/library/playlists/p.fixed') return res([item('p.fixed', 'library-playlists', 'Favorite Songs', { canEdit: false, canDelete: false })]);
    if (path === '/v1/catalog/jp/songs/1/station') return res([item('ra.1', 'stations', 'Song One Station')]);
    if (path === '/v1/me/library/playlists') return res([
      item('p.1', 'library-playlists', 'Mine', { canEdit: true }), item('p.2', 'library-playlists', 'Theirs', { canEdit: false })]);
    if (path === '/v1/me/recent/played') return res([item('l.1', 'library-albums', 'Old Album'), item('pl.2', 'playlists', 'Old Mix'), item('ra.9', 'stations', 'Skip me')]);
    if (path === '/v1/catalog/jp/stations') return res([item('ra.live', 'stations', 'Apple Music 1', { isLive: true })]);
    if (path === '/v1/me/recent/radio-stations') return res([item('ra.old', 'stations', 'Old Station')]);
    if (path === '/v1/catalog/jp/charts') return { data: { results: {
      songs: [{ data: [item('1', 'songs', 'Hit', { playParams: {} })] }], albums: [{ data: [item('2', 'albums', 'Big Album')] }],
      playlists: [{ data: [item('pl.3', 'playlists', 'Top 100', { curatorName: 'Apple' })] }] } } };
    return { data: { errors: [{ title: 'no such path' }] } };
  } } };
  window.MusicKit = { getInstance: () => mk };
})()`

func social(t *testing.T) (*Engine, func() []string) {
	ctx := testPage(t)
	eval(t, ctx, socialMock, nil)
	return &Engine{ctx: ctx}, func() []string {
		var out []string
		eval(t, ctx, `__calls.splice(0).map((c) => c.filter(Boolean).join(' '))`, &out)
		return out
	}
}

func TestSongActionsAsk(t *testing.T) {
	e, calls := social(t)
	check := func(err error, want ...string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got := calls(); !slices.Equal(got, want) {
			t.Errorf("asked %q, want %q", got, want)
		}
	}
	const api = " amp-api.music.apple.com "
	check(e.AddToLibrary("1"), "POST"+api+"/v1/me/library?ids[songs]=1")
	check(e.SetFavorite("1", true), "POST"+api+"/v1/me/favorites?ids[songs]=1")
	check(e.SetFavorite("i.a", false), "DELETE"+api+"/v1/me/favorites?ids[library-songs]=i.a")
	check(e.AddToPlaylist("p.1", "1"), "POST"+api+`/v1/me/library/playlists/p.1/tracks {"data":[{"id":"1","type":"songs"}]}`)
	check(e.CreatePlaylist(`夜の "曲"`, "i.a"), "POST"+api+`/v1/me/library/playlists {"attributes":{"name":"夜の \"曲\""},"relationships":{"tracks":{"data":[{"id":"i.a","type":"library-songs"}]}}}`)
}

func TestSongReads(t *testing.T) {
	e, _ := social(t)
	favs, err := e.Favorites([]string{"1", "2", "3", "i.a", "ra.1"})
	slices.Sort(favs)
	if err != nil || !slices.Equal(favs, []string{"1", "i.a"}) {
		t.Errorf("favorites %v %v", favs, err)
	}
	for id, want := range map[string]SongStatus{"1": {InLibrary: true, Favorite: true, LibraryID: "i.a"}, "2": {}, "i.a": {InLibrary: true, Favorite: true, LibraryID: "i.a"}} {
		if got, err := e.SongStatus(id); err != nil || got != want {
			t.Errorf("status of %s = %+v %v", id, got, err)
		}
	}
	pls, err := e.EditablePlaylists()
	if err != nil || len(pls) != 1 || pls[0].ID != "p.1" || pls[0].Title != "Mine" {
		t.Errorf("playlists %+v %v", pls, err)
	}
	st, err := e.SongStation("1")
	if err != nil || st.ID != "ra.1" || st.Kind != "station" || st.Title != "Song One Station" {
		t.Errorf("station %+v %v", st, err)
	}
}

func TestLibrarySectionsFromTheStore(t *testing.T) {
	e, _ := social(t)
	for section, want := range map[string]string{
		"recent": "Albums & Playlists/album:Old Album, Albums & Playlists/playlist:Old Mix",
		"radio":  "Live/station:Apple Music 1, Recent/station:Old Station",
		"charts": "Songs/song:Hit, Albums/album:Big Album, Playlists/playlist:Top 100",
	} {
		items, err := e.LibrarySection(section)
		var got []string
		for _, it := range items {
			s := it.Kind + ":" + it.Title
			if it.Group != "" {
				s = it.Group + "/" + s
			}
			got = append(got, s)
		}
		if err != nil || strings.Join(got, ", ") != want {
			t.Errorf("%s = %q %v", section, got, err)
		}
	}
}

func TestAccountRefusalsAreReported(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, socialMock, nil)
	e := &Engine{ctx: ctx}
	for _, refusal := range []struct{ js, want string }{
		{`window.__status = 403`, "Apple refused (403)"},
		{`window.__status = 500; window.__body = '{"errors":[{"title":"Server Error"}]}'`, "Server Error (500)"},
	} {
		eval(t, ctx, refusal.js, nil)
		for _, err := range []error{e.AddToLibrary("1"), e.SetFavorite("1", true), e.AddToPlaylist("p.1", "1"), e.CreatePlaylist("x", "1")} {
			if err == nil || err.Error() != refusal.want {
				t.Errorf("err = %v, want %q", err, refusal.want)
			}
		}
	}
}

func TestMoveInQueue(t *testing.T) {
	e, _ := social(t)
	order := func() string {
		var s string
		eval(t, e.ctx, `MusicKit.getInstance().queue.items.map((x) => x.id + (x.__amtuiNext ? '+' : '')).join('')`, &s)
		return s
	}
	for _, step := range []struct {
		from, to int
		id, want string
	}{
		{1, 2, "b", "abcde"},  // out of Playing Next, where it stands
		{1, 2, "b", "acbde"},  // and on down
		{2, 1, "b", "abcde"},  // and back up
		{1, 0, "b", "abcde"},  // the playing one stays put
		{0, 1, "a", "abcde"},  // and is not moved
		{3, 4, "zz", "abcde"}, // not the song expected there
		{4, 5, "e", "abcde"},  // past the end
		{3, 4, "d", "abced"},
	} {
		if err := e.MoveInQueue(step.from, step.to, step.id); err != nil {
			t.Fatal(err)
		}
		if got := order(); got != step.want {
			t.Fatalf("move %d to %d: %s, want %s", step.from, step.to, got, step.want)
		}
	}
}

func TestWhatCanBeDeleted(t *testing.T) {
	e, _ := social(t)
	for _, c := range []struct {
		kind, id string
		want     ListStatus
	}{
		{"album", "l.1", ListStatus{LibraryID: "l.1", Deletable: true}},
		{"album", "9", ListStatus{LibraryID: "l.9", Deletable: true}},
		{"album", "8", ListStatus{}},
		{"playlist", "p.1", ListStatus{LibraryID: "p.1", Deletable: true, Own: true}},
		{"playlist", "pl.x", ListStatus{LibraryID: "p.followed", Deletable: true}},
		{"playlist", "p.fixed", ListStatus{LibraryID: "p.fixed"}},
	} {
		if got, err := e.ListStatus(c.kind, c.id); err != nil || got != c.want {
			t.Errorf("%s %s = %+v %v", c.kind, c.id, got, err)
		}
	}
}

func TestDeletions(t *testing.T) {
	e, calls := social(t)
	const api = "DELETE amp-api.music.apple.com /v1/me/library/"
	check := func(err error, want string) {
		t.Helper()
		if got := calls(); err != nil || len(got) != 1 || got[0] != want {
			t.Errorf("asked %q (%v), want %q", got, err, want)
		}
	}
	check(e.DeleteFromLibrary("song", "i.a"), api+"songs/i.a")
	check(e.DeleteFromLibrary("album", "l.1"), api+"albums/l.1")
	check(e.DeleteFromLibrary("playlist", "p.1"), api+"playlists/p.1")
	check(e.RemoveFromPlaylist("p.1", "i.a"), api+"playlists/p.1/tracks?ids[library-songs]=i.a&mode=all")
	// nothing but a library id is ever sent
	for _, err := range []error{e.DeleteFromLibrary("song", "1"), e.DeleteFromLibrary("artist", "r.1"),
		e.DeleteFromLibrary("playlist", ""), e.RemoveFromPlaylist("p.1", "1"), e.RemoveFromPlaylist("pl.x", "i.a")} {
		if err == nil || len(calls()) != 0 {
			t.Errorf("sent something: %v", err)
		}
	}
}
