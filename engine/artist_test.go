package engine

import (
	"strings"
	"testing"
	"time"
)

const artistMock = `(() => {
  const album = (n) => ({ id: 'al' + n, attributes: { name: 'Album ' + n, artistName: 'Queen', releaseDate: (1970 + n) + '-03-02', artwork: { url: 'https://x/a/{w}x{h}bb.jpg' } } });
  window.__asked = [];
  const mk = { storefrontId: 'jp', api: { music: async (path, params) => {
    __asked.push([path, params || null]);
    if (path === '/v1/catalog/jp/artists/1') return { data: { data: [{ id: '1', attributes: {
        name: 'Queen', artistBio: 'For <i>Queen</i>,\nrock &amp; roll.<br>More.', artwork: { url: 'https://x/q/{w}x{h}bb.jpg' } },
      views: {
        'top-songs': { data: [{ id: 's1', attributes: { name: 'Song 1', artistName: 'Queen', albumName: 'Album 1', durationInMillis: 61000, playParams: {} } }, { id: 's2', attributes: { name: 'Not sold here' } }] },
        'full-albums': { data: [album(1), album(2)], next: '/next?offset=2' },
      } }] } };
    if (path === '/next?offset=2') return { data: { data: [album(3)], next: '/next?offset=3' } };
    if (path === '/next?offset=3') return { data: { data: [album(4)] } };
    return { data: { errors: [{ detail: 'no such artist' }] } };
  } } };
  window.MusicKit = { getInstance: () => mk };
})()`

func TestArtistReadsThePage(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, artistMock, nil)
	p, err := (&Engine{ctx: ctx}).Artist("1")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "1" || p.Name != "Queen" || p.Art != "https://x/q/{w}x{h}bb.jpg" {
		t.Errorf("artist = %+v", p)
	}
	if p.Bio != "For Queen, rock & roll. More." {
		t.Errorf("bio = %q", p.Bio)
	}
	want := Track{ID: "s1", Title: "Song 1", Artist: "Queen", Album: "Album 1", Kind: "song", Duration: 61 * time.Second}
	if len(p.TopSongs) != 1 || p.TopSongs[0] != want {
		t.Errorf("top songs = %+v", p.TopSongs)
	}
	var names []string
	for _, a := range p.Albums {
		names = append(names, a.Kind+" "+a.Title+" "+a.Album)
	}
	// only the first answer is waited for; the rest is asked for afterwards
	if got := strings.Join(names, "; "); got != "album Album 1 1971; album Album 2 1972" || p.More != "/next?offset=2" {
		t.Errorf("albums = %s, more = %q", got, p.More)
	}
	var asked int
	eval(t, ctx, `__asked.length`, &asked)
	if asked != 1 {
		t.Errorf("%d requests before the page was shown", asked)
	}
}

func TestArtistAlbumsComeAPageAtATime(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, artistMock, nil)
	e := &Engine{ctx: ctx}
	albums, next, err := e.ArtistAlbums("/next?offset=2")
	if err != nil || len(albums) != 1 || albums[0].Title != "Album 3" || albums[0].Kind != "album" || albums[0].Album != "1973" || next != "/next?offset=3" {
		t.Fatalf("%+v %q %v", albums, next, err)
	}
	albums, next, err = e.ArtistAlbums(next)
	if err != nil || len(albums) != 1 || albums[0].Title != "Album 4" || next != "" {
		t.Fatalf("%+v %q %v", albums, next, err)
	}
	if _, _, err := e.ArtistAlbums("/gone"); err == nil {
		t.Error("a refused page should say so")
	}
}

func TestArtistSaysWhyItFailed(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, artistMock, nil)
	_, err := (&Engine{ctx: ctx}).Artist("2")
	if err == nil || err.Error() != "no such artist" {
		t.Errorf("err = %v", err)
	}
}
