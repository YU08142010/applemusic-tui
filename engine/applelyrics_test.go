package engine

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// A library song has its own id; Apple's lyrics are filed under the catalog one.
func TestLyricsJSAsksForTheCatalogSong(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `(() => {
	  const mk = { storefrontId: 'jp',
	    queue: { items: [{ id: 'i.lib', attributes: { playParams: { catalogId: '22' } } }, { id: 'i.own', attributes: {} }] },
	    api: { music: async (p) => {
	      if (p.includes('/songs/404/')) throw new Error('no lyrics');
	      if (p === '/v1/catalog/jp/songs/33/syllable-lyrics') throw new Error('no word timing');
	      return { data: { data: [{ attributes: { ttml: 'ttml of ' + p } }] } };
	    } } };
	  window.MusicKit = { getInstance: () => mk };
	})()`, nil)
	for id, want := range map[string]string{
		"11":    "ttml of /v1/catalog/jp/songs/11/syllable-lyrics",
		"i.lib": "ttml of /v1/catalog/jp/songs/22/syllable-lyrics",
		"33":    "ttml of /v1/catalog/jp/songs/33/lyrics",
		"i.own": "", // an upload with no catalog song
		"404":   "",
		"a/b":   "",
	} {
		var got string
		js := fmt.Sprintf(lyricsJS, jsStr(id))
		if err := chromedp.Run(ctx, chromedp.Evaluate(js, &got, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("lyrics of %q = %q, want %q", id, got, want)
		}
	}
}
