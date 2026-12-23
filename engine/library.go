package engine

// Whole lists: the user's own library, and the songs of a catalog album or
// playlist. Every read pages through the whole list and takes no lock, so playback controls never wait on it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

// LibraryItem is one entry of the user's library.
type LibraryItem struct {
	Track
	Artists []string // library artist ids, songs only
	Disc    int      // place on the album, 0 where there is none
	Number  int
	Year    int // of release, 0 where unknown
}

// libraryTimeout covers all the pages of one list.
const libraryTimeout = 60 * time.Second

var librarySections = map[string]string{
	"playlists": "playlist", "artists": "artist", "albums": "album", "songs": "song",
}

// LibrarySection returns everything under playlists, artists, albums or songs.
func (e *Engine) LibrarySection(section string) ([]LibraryItem, error) {
	kind, ok := librarySections[section]
	if !ok {
		return nil, fmt.Errorf("unknown library section %q", section)
	}
	params := "{}"
	if section == "songs" {
		params = "{ include: 'artists' }"
	}
	return e.libraryItems(jsStr("/v1/me/library/"+section), params, kind)
}

// LibraryTracks returns the songs of a library album or playlist, in its order.
func (e *Engine) LibraryTracks(kind, id string) ([]LibraryItem, error) {
	if kind != "album" && kind != "playlist" {
		return nil, fmt.Errorf("no tracks for kind %q", kind)
	}
	return e.libraryItems(jsStr("/v1/me/library/"+kind+"s/"+id+"/tracks"), "{}", "song")
}

// shuffleHoldJS keeps shuffle out of the way until the chosen song has
// started: a shuffling player mixes up a new queue and then starts at the same
// place in it, on some other song. Only the latest call puts shuffle back.
const shuffleHoldJS = `(() => {
  const mk = MusicKit.getInstance();
  if (mk.shuffleMode !== 1 && !window.__amtuiShuffleHeld) return true;
  const turn = window.__amtuiShuffleHeld = (window.__amtuiShuffleTurn = (window.__amtuiShuffleTurn | 0) + 1);
  mk.shuffleMode = 0;
  const want = %s, deadline = Date.now() + 30000;
  const restore = () => {
    if (window.__amtuiShuffleHeld !== turn) return;
    const now = mk.nowPlayingItem;
    if (Date.now() < deadline && !(now && String(now.id) === want && mk.playbackState === 2)) {
      setTimeout(restore, 100);
      return;
    }
    window.__amtuiShuffleHeld = 0;
    mk.shuffleMode = 1;
  };
  setTimeout(restore, 100);
  return true;
})()`

// CatalogTracks returns the playable songs of a catalog album or playlist, in
// its order.
func (e *Engine) CatalogTracks(kind, id string) ([]LibraryItem, error) {
	if kind != "album" && kind != "playlist" {
		return nil, fmt.Errorf("no tracks for kind %q", kind)
	}
	path := fmt.Sprintf("'/v1/catalog/' + (mk.storefrontId || 'us') + %s", jsStr("/"+kind+"s/"+id+"/tracks"))
	return e.libraryItems(path, "{}", "song")
}

// PlaySongs replaces the queue with these songs and starts at ids[start]. One
// id that does not resolve fails the whole queue, so the library's lists pass
// library ids: a song Apple no longer sells has no catalog entry.
func (e *Engine) PlaySongs(ids []string, start int) error {
	if start < 0 || start >= len(ids) {
		return fmt.Errorf("no song %d in a list of %d", start, len(ids))
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if err := e.do(fmt.Sprintf(shuffleHoldJS, jsStr(ids[start]))); err != nil {
		return err
	}
	return e.do(fmt.Sprintf(playItemJS, "songs", fmt.Sprintf("%s, startWith: %d", list, start)))
}

const libraryPagesJS = `(async () => {
  const mk = MusicKit.getInstance();
  const path = %s, extra = %s;
  const page = async (offset) => {
    const r = await mk.api.music(path, { ...extra, limit: 100, offset });
    const body = (r && r.data) || {};
    const bad = (body.errors || (r && r.errors) || [])[0];
    if (bad) throw new Error(bad.detail || bad.messageForDisplay || bad.title || 'request failed');
    return body;
  };
  let data = [];
  try {
    const first = await page(0);
    data = first.data || [];
    const total = first.meta && first.meta.total;
    if (total) {
      const rest = [];
      for (let o = 100; o < total; o += 100) rest.push(page(o));
      for (const b of await Promise.all(rest)) data = data.concat(b.data || []);
    } else {
      for (let o = 100, next = first.next; next; o += 100) {
        const b = await page(o);
        data = data.concat(b.data || []);
        next = b.next;
      }
    }
  } catch (e) {
    const msg = (e && e.message) || String(e);
    // An empty playlist has no tracks resource at all.
    if (!(path.endsWith('/tracks') && /NOT_FOUND|404/.test(msg + ' ' + (e && e.errorCode)))) {
      return JSON.stringify({ err: msg });
    }
  }
  // A catalog list can hold videos and songs not sold here, and either one
  // would fail the queue.
  if (path.startsWith('/v1/catalog/')) {
    data = data.filter((x) => x.type === 'songs' && x.attributes && x.attributes.playParams);
  }
  return JSON.stringify({ items: data.map((x) => {
    const a = x.attributes || {};
    const artists = x.relationships && x.relationships.artists;
    return {
      id: String(x.id),
      title: a.name || '', artist: a.artistName || a.curatorName || '',
      album: a.albumName || '', durMs: a.durationInMillis || 0,
      artists: ((artists && artists.data) || []).map((r) => String(r.id)),
      art: (a.artwork && a.artwork.url) || '',
      disc: a.discNumber || 0, number: a.trackNumber || 0,
      year: parseInt(a.releaseDate, 10) || 0,
    };
  }) });
})()`

// libraryItems reads every page of a list. path is a JavaScript expression.
func (e *Engine) libraryItems(path, params, kind string) ([]LibraryItem, error) {
	tctx, cancel := context.WithTimeout(e.ctx, libraryTimeout)
	defer cancel()
	var raw string
	js := fmt.Sprintf(libraryPagesJS, path, params)
	if err := chromedp.Run(tctx, chromedp.Evaluate(js, &raw, awaitPromise)); err != nil {
		return nil, err
	}
	var res struct {
		Items []struct {
			jsTrack
			Artists []string `json:"artists"`
			Disc    int      `json:"disc"`
			Number  int      `json:"number"`
			Year    int      `json:"year"`
		} `json:"items"`
		Err string `json:"err"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return nil, err
	}
	if res.Err != "" {
		return nil, errors.New(res.Err)
	}
	out := make([]LibraryItem, len(res.Items))
	for i, it := range res.Items {
		it.Kind = kind
		out[i] = LibraryItem{Track: it.track(), Artists: it.Artists, Disc: it.Disc, Number: it.Number, Year: it.Year}
	}
	return out, nil
}
