package engine

// The account's side of a song (library, favorite, playlists), stations, and
// the lists of the Library tab that come from the store.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/chromedp/chromedp"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// apiJS wraps a script that talks to Apple's API. ask reads and send writes;
// both throw what Apple refuses, and the script answers with what it returns.
//
// Writes do not go through mk.api.music: it throws the same error for the empty
// answer of a success as for an empty refusal. They are sent as the web player
// sends its own.
const apiJS = `(async () => {
  const mk = MusicKit.getInstance();
  const sf = mk.storefrontId || 'us';
  const send = async (method, path, params, body) => {
    const query = params ? '?' + new URLSearchParams(params) : '';
    const r = await fetch('https://amp-api.music.apple.com' + path + query, {
      method,
      headers: { Authorization: 'Bearer ' + mk.developerToken, 'Media-User-Token': mk.musicUserToken,
        ...(body ? { 'Content-Type': 'application/json' } : {}) },
      ...(body ? { body: JSON.stringify(body) } : {}),
    });
    if (r.ok) return;
    let bad;
    try { bad = ((await r.json()).errors || [])[0]; } catch (e) {}
    throw new Error((bad && (bad.detail || bad.title) || 'Apple refused') + ' (' + r.status + ')');
  };
  const ask = async (path, params) => {
    const r = await mk.api.music(path, params || {});
    const b = (r && r.data) || {};
    const bad = (b.errors || (r && r.errors) || [])[0];
    if (bad) throw new Error(bad.detail || bad.messageForDisplay || bad.title || 'request failed');
    return b;
  };
  const own = (id) => /^i\./.test(id);
  const ref = (id) => ({ id, type: own(id) ? 'library-songs' : 'songs' });
  const catalog = async (id) => {
    if (!own(id)) return id;
    const b = await ask('/v1/me/library/songs/' + id, { include: 'catalog' });
    const c = ((((b.data || [])[0] || {}).relationships || {}).catalog || {}).data || [];
    if (!c.length) throw new Error('this song is not on Apple Music');
    return c[0].id;
  };
  // copyOf is the library's id for what may be in the library, else ''.
  const copyOf = async (type, id) => {
    if (/^[ilp]\./.test(id)) return id;
    const b = await ask('/v1/catalog/' + sf + '/' + type + '/' + id, { relate: 'library' });
    const found = ((((b.data || [])[0] || {}).relationships || {}).library || {}).data || [];
    return found.length ? String(found[0].id) : '';
  };
  const favorites = async (ids) => {
    const out = [];
    for (const type of ['songs', 'library-songs']) {
      const some = ids.filter((id) => type === 'songs' ? /^[0-9]+$/.test(id) : own(id));
      for (let i = 0; i < some.length; i += 100) {
        const b = await ask('/v1/me/ratings/' + type, { ids: some.slice(i, i + 100).join(',') });
        for (const x of b.data || []) if ((x.attributes || {}).value === 1) out.push(String(x.id));
      }
    }
    return out;
  };
  try {
    const value = await (async () => { %s })();
    return JSON.stringify({ value: value === undefined ? null : value });
  } catch (e) {
    return JSON.stringify({ err: (e && e.message) || String(e) });
  }
})()`

// api runs body, whose verbs are filled with args as JavaScript literals, and
// reads what it returns into out, if not nil.
func (e *Engine) api(out any, body string, args ...any) error {
	lits := make([]any, len(args))
	for i, a := range args {
		b, err := json.Marshal(a)
		if err != nil {
			return err
		}
		lits[i] = string(b)
	}
	tctx, cancel := context.WithTimeout(e.ctx, libraryTimeout)
	defer cancel()
	var raw string
	if err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(apiJS, fmt.Sprintf(body, lits...)), &raw, awaitPromise)); err != nil {
		return err
	}
	var res struct {
		Value json.RawMessage `json:"value"`
		Err   string          `json:"err"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return err
	}
	if res.Err != "" {
		return errors.New(textsafe.Line(res.Err))
	}
	if out == nil {
		return nil
	}
	return decode(res.Value, out)
}

// SongStatus is how the account holds a song.
type SongStatus struct {
	InLibrary bool   `json:"inLibrary"`
	Favorite  bool   `json:"favorite"`
	LibraryID string `json:"libraryId"` // of the library's copy, "" if there is none
}

func (e *Engine) SongStatus(id string) (SongStatus, error) {
	var s SongStatus
	err := e.api(&s, `const id = %s;
      const libraryId = await copyOf('songs', id);
      return { inLibrary: !!libraryId, libraryId, favorite: (await favorites([id])).includes(id) };`, id)
	return s, err
}

// ListStatus is how the account holds an album or playlist.
type ListStatus struct {
	LibraryID string `json:"libraryId"` // "" if it is not in the library
	Deletable bool   `json:"deletable"`
	Own       bool   `json:"own"` // a playlist the user can edit
}

func (e *Engine) ListStatus(kind, id string) (ListStatus, error) {
	var s ListStatus
	err := e.api(&s, `const kind = %s;
      const libraryId = await copyOf(kind + 's', %s);
      if (!libraryId) return {};
      if (kind !== 'playlist') return { libraryId, deletable: true };
      const a = (((await ask('/v1/me/library/playlists/' + libraryId)).data || [])[0] || {}).attributes || {};
      return { libraryId, deletable: !!a.canDelete, own: !!a.canEdit };`, kind, id)
	return s, err
}

// The library's ids start with a letter for the kind.
var libraryPrefix = map[string]string{"song": "i.", "album": "l.", "playlist": "p."}

// DeleteFromLibrary takes a song or album out of the library, or deletes a
// playlist: Apple has one call for both.
func (e *Engine) DeleteFromLibrary(kind, libraryID string) error {
	if p := libraryPrefix[kind]; p == "" || !strings.HasPrefix(libraryID, p) {
		return fmt.Errorf("%q is not a %s in the library", libraryID, kind)
	}
	return e.api(nil, `await send('DELETE', '/v1/me/library/' + %s + '/' + encodeURIComponent(%s));`, kind+"s", libraryID)
}

// RemoveFromPlaylist takes a song out of an own playlist, every copy of it.
func (e *Engine) RemoveFromPlaylist(playlist, song string) error {
	if !strings.HasPrefix(playlist, "p.") || !strings.HasPrefix(song, "i.") {
		return errors.New("only a library song can be taken out of an own playlist")
	}
	return e.api(nil, `await send('DELETE', '/v1/me/library/playlists/' + encodeURIComponent(%s) + '/tracks',
        { 'ids[library-songs]': %s, mode: 'all' });`, playlist, song)
}

// Favorites picks out of these songs the ones marked as favorites.
func (e *Engine) Favorites(ids []string) ([]string, error) {
	var out []string
	err := e.api(&out, `return await favorites(%s);`, ids)
	return out, err
}

func (e *Engine) AddToLibrary(id string) error {
	return e.api(nil, `await send('POST', '/v1/me/library', { 'ids[songs]': %s });`, id)
}

// SetFavorite marks a song as a favorite, or takes the mark off. It reads back
// as a rating of 1.
func (e *Engine) SetFavorite(id string, on bool) error {
	return e.api(nil, `const id = %s;
      await send(%s, '/v1/me/favorites', { ['ids[' + ref(id).type + ']']: id });`, id, map[bool]string{true: "POST", false: "DELETE"}[on])
}

// EditablePlaylists are the playlists songs can be added to.
func (e *Engine) EditablePlaylists() ([]Track, error) {
	var raw []jsTrack
	err := e.api(&raw, `const out = [];
      for (let offset = 0; ; offset += 100) {
        const b = await ask('/v1/me/library/playlists', { limit: 100, offset });
        for (const x of b.data || []) {
          const a = x.attributes || {};
          if (a.canEdit) out.push({ id: String(x.id), kind: 'playlist', title: a.name || '' });
        }
        if (!b.next) return out;
      }`)
	return tracks(raw), err
}

func (e *Engine) AddToPlaylist(playlist, song string) error {
	return e.api(nil, `await send('POST', '/v1/me/library/playlists/' + %s + '/tracks', null, { data: [ref(%s)] });`, playlist, song)
}

// CreatePlaylist makes a playlist holding the song.
func (e *Engine) CreatePlaylist(name, song string) error {
	return e.api(nil, `await send('POST', '/v1/me/library/playlists', null,
        { attributes: { name: %s }, relationships: { tracks: { data: [ref(%s)] } } });`, name, song)
}

// SongStation is the station of music like a song.
func (e *Engine) SongStation(id string) (Track, error) {
	var raw jsTrack
	err := e.api(&raw, `const b = await ask('/v1/catalog/' + sf + '/songs/' + await catalog(%s) + '/station');
      const x = (b.data || [])[0];
      if (!x) throw new Error('no station for this song');
      return { id: String(x.id), kind: 'station', title: (x.attributes || {}).name || '' };`, id)
	return raw.track(), err
}

// MoveInQueue moves the song at from to to, if it is still id and both places
// are still to come. If the song at to is in another part of the queue (Playing
// Next, what was added last, the rest), it joins that part where it stands.
func (e *Engine) MoveInQueue(from, to int, id string) error {
	return e.do(fmt.Sprintf(moveJS, from, to, jsStr(id)))
}

const moveJS = `(() => {
  const q = MusicKit.getInstance().queue;
  const from = %d, to = %d, items = (q && q.items) || [];
  const item = items[from], other = items[to];
  if (!item || !other || String(item.id) !== %s || from <= q.position || to <= q.position) return true;
  const next = !!other.__amtuiNext, last = !!other.__amtuiLast;
  if (!!item.__amtuiNext !== next || !!item.__amtuiLast !== last) {
    item.__amtuiNext = next;
    item.__amtuiLast = last;
  } else {
    q.spliceQueueItems(to, 0, q.spliceQueueItems(from, 1, [], false));
  }
  return true;
})()`

// storeSections are the scripts for the lists that are not the library itself.
// Each answers with { items }, as the library's own reads do.
var storeSections = map[string]string{
	// either half is shown if the other is refused
	"recent": `const half = async (path, limit) => {
        try { return (await ask(path, { limit })).data || []; } catch (e) { failed = e; return []; }
      };
      const seen = new Set();
      for (const x of await half('/v1/me/recent/played/tracks', 30)) {
        if (/songs/.test(x.type) && !seen.has(x.id)) { seen.add(x.id); take(x, 'Songs'); }
      }
      for (const x of await half('/v1/me/recent/played', 10)) if (/albums|playlists/.test(x.type)) take(x, 'Albums & Playlists');`,
	// either half is shown if the other is refused
	"radio": `const half = async (group, path, params) => {
        try { return (await ask(path, params)).data || []; } catch (e) { failed = e; return []; }
      };
      const live = await half('Live', '/v1/catalog/' + sf + '/stations', { 'filter[featured]': 'apple-music-live-radio' });
      const recent = await half('Recent', '/v1/me/recent/radio-stations', { limit: 10 });
      live.forEach((x) => take(x, 'Live'));
      recent.forEach((x) => take(x, 'Recent'));`,
	"added": `for (const x of (await ask('/v1/me/library/recently-added', { limit: 25 })).data || []) take(x, '');`,
	// the rankings, Global and by country and city, are chart kinds of their
	// own, and each runs to more than one page
	"charts": `const b = await ask('/v1/catalog/' + sf + '/charts', { types: 'songs,albums,playlists',
        with: 'dailyGlobalTopCharts,cityCharts', limit: 50 });
      for (const [type, group] of [['songs', 'Songs'], ['dailyGlobalTopCharts', 'Daily Top 100'],
        ['cityCharts', 'City Charts'], ['albums', 'Albums'], ['playlists', 'Playlists']]) {
        let chart = (((b.results || {})[type] || [])[0]) || {};
        while (chart.data) {
          for (const x of chart.data) take(x, group);
          if (!chart.next || type === 'songs' || type === 'albums' || type === 'playlists') break;
          try { chart = (((await ask(chart.next)).results || {})[type] || [])[0] || {}; } catch (e) { break; }
        }
      }`,
}

func storeJS(body string) string {
	return fmt.Sprintf(apiJS, `const items = [];
    let failed;
    const take = (x, group) => {
      let kind = String(x.type).replace('library-', '').replace(/s$/, '');
      if (kind === 'music-video') {
        if (!window.__amtuiVideo) return;
        kind = 'video';
      }
      const a = x.attributes;
      if (!a || (kind === 'song' && !a.playParams)) return;
      items.push({
        id: String(x.id), kind, group, title: a.name || '', artist: a.artistName || a.curatorName || '',
        album: a.albumName || '', durMs: a.durationInMillis || 0,
        rating: a.contentRating || '', art: (a.artwork && a.artwork.url) || '',
        year: parseInt(a.releaseDate, 10) || 0,
      });
    };
    `+body+`
    if (failed && !items.length) throw failed;
    return items;`)
}

// CreatePlaylistOf makes a playlist of these songs, in order.
func (e *Engine) CreatePlaylistOf(name string, songs []string) error {
	return e.api(nil, `await send('POST', '/v1/me/library/playlists', null,
        { attributes: { name: %s }, relationships: { tracks: { data: %s.map(ref) } } });`, name, songs)
}

// ShareURL is the Apple Music web address of a song, video, album, playlist,
// artist or station, also of the library's copy of one.
func (e *Engine) ShareURL(kind, id string) (string, error) {
	types := map[string]string{"song": "songs", "video": "music-videos", "album": "albums",
		"playlist": "playlists", "artist": "artists", "station": "stations"}
	of := types[kind]
	if of == "" {
		return "", errors.New("no link for this")
	}
	var url string
	err := e.api(&url, `const type = %s, id = %s;
      let b;
      if (/^[ilpr]\./.test(id)) {
        const mine = await ask('/v1/me/library/' + type + '/' + id, { include: 'catalog' });
        const c = ((((mine.data || [])[0] || {}).relationships || {}).catalog || {}).data || [];
        if (!c.length) return '';
        b = c[0].attributes ? { data: c } : await ask('/v1/catalog/' + sf + '/' + type + '/' + c[0].id);
      } else {
        b = await ask('/v1/catalog/' + sf + '/' + type + '/' + id);
      }
      return (((b.data || [])[0] || {}).attributes || {}).url || '';`, of, id)
	if err != nil {
		return "", err
	}
	// it goes to a clipboard and a browser: an address of Apple's and no other
	if !strings.HasPrefix(url, "https://music.apple.com/") || strings.ContainsFunc(url, unicode.IsControl) {
		return "", errors.New("not on Apple Music, so it has no link")
	}
	return url, nil
}
