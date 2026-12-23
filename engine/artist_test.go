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
	if got := strings.Join(names, "; "); got != "album Album 1 1971; album Album 2 1972; album Album 3 1973; album Album 4 1974" {
		t.Errorf("albums = %s", got)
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
