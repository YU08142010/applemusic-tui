package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

// lyricsJS returns Apple's TTML for a song, or "" when there is none.
const lyricsJS = `(async (id) => {
  const mk = MusicKit.getInstance();
  if (!/^\d+$/.test(id)) {
    const item = mk.queue.items.find((x) => String(x.id) === id);
    const play = item && item.attributes && item.attributes.playParams;
    id = String((play && play.catalogId) || '');
  }
  if (!/^\d+$/.test(id)) return '';
  // the one timed word by word where there is one
  for (const kind of ['/syllable-lyrics', '/lyrics']) {
    try {
      const r = await mk.api.music('/v1/catalog/' + mk.storefrontId + '/songs/' + id + kind);
      const song = r.data && r.data.data && r.data.data[0];
      if (song && song.attributes && song.attributes.ttml) return song.attributes.ttml;
    } catch (e) { /* most often: none of this kind */ }
  }
  return '';
})(%s)`

// LyricsTTML fetches Apple Music's own lyrics through the signed-in player. It
// takes no lock: skipping must not wait for Apple to answer.
func (e *Engine) LyricsTTML(id string) (string, error) {
	tctx, cancel := context.WithTimeout(e.ctx, 6*time.Second)
	defer cancel()
	var ttml string
	err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(lyricsJS, jsStr(id)), &ttml, awaitPromise))
	return ttml, err
}

// translationJS returns the TTML that carries Apple's translations of a song's
// lyrics into a language, or "" when there is none.
const translationJS = `(async (id, lang) => {
  const mk = MusicKit.getInstance();
  if (!/^\d+$/.test(id)) {
    const item = mk.queue.items.find((x) => String(x.id) === id);
    const play = item && item.attributes && item.attributes.playParams;
    id = String((play && play.catalogId) || '');
  }
  if (!/^\d+$/.test(id)) return '';
  // songs timed line by line have theirs on the second address
  for (const kind of ['syllable-lyrics', 'lyrics']) {
    try {
      const r = await mk.api.music('/v1/catalog/' + mk.storefrontId + '/songs/' + id + '/' + kind,
        { 'l[lyrics]': lang, l: lang, extend: 'ttmlLocalizations' });
      const song = r.data && r.data.data && r.data.data[0];
      const ttml = song && song.attributes && song.attributes.ttmlLocalizations;
      if (ttml) return ttml;
    } catch (e) {
      // no lyrics, or none of this kind
    }
  }
  return '';
})(%s, %s)`

// TranslationTTML fetches Apple Music's translation of a song's lyrics.
func (e *Engine) TranslationTTML(id, lang string) (string, error) {
	tctx, cancel := context.WithTimeout(e.ctx, 6*time.Second)
	defer cancel()
	var ttml string
	err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(translationJS, jsStr(id), jsStr(lang)), &ttml, awaitPromise))
	return ttml, err
}
