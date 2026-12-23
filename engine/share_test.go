package engine

import (
	"strings"
	"testing"
)

const shareMock = `(() => {
  window.__sent = [];
  window.fetch = async (url, o) => {
    window.__sent.push([o.method, url, o.body]);
    return new Response(null, { status: 201 });
  };
  const at = (url) => ({ data: { data: [{ attributes: { url } }] } });
  window.MusicKit = { getInstance: () => ({ storefrontId: 'jp', developerToken: 'd', musicUserToken: 'u', api: { music: async (path) => {
    if (path === '/v1/catalog/jp/songs/1') return at('https://music.apple.com/jp/album/x/2?i=1');
    if (path === '/v1/me/library/playlists/p.mine') return { data: { data: [{}] } };
    if (path === '/v1/me/library/albums/l.1') return { data: { data: [{ relationships: { catalog: { data: [{ id: '7' }] } } }] } };
    if (path === '/v1/catalog/jp/albums/7') return at('https://music.apple.com/jp/album/y/7');
    if (path === '/v1/catalog/jp/songs/6') return at('file:///etc/passwd');
    return { data: { data: [] } };
  } } }) };
  return true;
})()`

func TestShareURL(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shareMock, nil)
	e := &Engine{ctx: ctx}
	for _, c := range []struct{ kind, id, want string }{
		{"song", "1", "https://music.apple.com/jp/album/x/2?i=1"},
		{"album", "l.1", "https://music.apple.com/jp/album/y/7"},
		{"playlist", "p.mine", ""},
		{"song", "6", ""},
	} {
		got, err := e.ShareURL(c.kind, c.id)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s %s: %q %v", c.kind, c.id, got, err)
		}
	}
}

func TestCreatePlaylistOfSendsTheSongs(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, shareMock, nil)
	e := &Engine{ctx: ctx}
	if err := e.CreatePlaylistOf("Микс", []string{"1", "i.2"}); err != nil {
		t.Fatal(err)
	}
	var sent [][]string
	eval(t, ctx, `window.__sent`, &sent)
	want := `{"attributes":{"name":"Микс"},"relationships":{"tracks":{"data":[{"id":"1","type":"songs"},{"id":"i.2","type":"library-songs"}]}}}`
	if len(sent) != 1 || sent[0][0] != "POST" || !strings.HasSuffix(sent[0][1], "/v1/me/library/playlists") || sent[0][2] != want {
		t.Errorf("%q", sent)
	}
}
