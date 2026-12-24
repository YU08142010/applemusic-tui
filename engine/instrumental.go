package engine

// A song can be swapped for the instrumental version Apple Music has of it, and
// back, without losing its place.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// matchable is what of a song decides whether it is another's instrumental.
type matchable struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	DurMs  int    `json:"durMs"`
}

// instrumentalMarks are what a title says, in brackets or behind a dash, of a
// version without the singing. One that leaves some voice in is none.
var instrumentalMarks = []string{
	"instrumental", "inst", "instr", "karaoke", "off vocal", "off-vocal", "offvocal",
	"instrumentale", "instrumentalversion", "instrumentaal", "strumentale",
	"инструментал", "инструментальная", "минус", "минусовка", "ορχηστρικό",
	"موسيقية", "연주곡", "반주",
	"インストゥルメンタル", "インスト", "カラオケ", "オリジナル・カラオケ", "オリジナルカラオケ",
	"オフボーカル", "オフ・ボーカル", "伴奏", "纯音乐", "純音樂",
}

// markFillers are words beside a mark that change nothing of what it says.
var markFillers = []string{
	"version", "ver", "versión", "versão", "versione", "versie", "track", "mix",
	"версия", "バージョン", "ヴァージョン", "版",
}

var titleBrackets = [][2]string{
	{"(", ")"}, {"[", "]"}, {"{", "}"}, {"<", ">"}, {"【", "】"}, {"「", "」"},
	{"『", "』"}, {"〈", "〉"}, {"《", "》"}, {"〔", "〕"}, {"-", "-"}, {"~", "~"}, {"〜", "〜"},
}

// trailingTag cuts the last thing a title says about itself off it.
func trailingTag(title string) (rest, tag string, ok bool) {
	for _, b := range titleBrackets {
		body, found := strings.CutSuffix(title, b[1])
		if !found {
			continue
		}
		if i := strings.LastIndex(body, b[0]); i > 0 {
			return strings.TrimSpace(body[:i]), body[i+len(b[0]):], true
		}
	}
	for _, dash := range []string{" - ", " – ", " — "} {
		if i := strings.LastIndex(title, dash); i > 0 {
			return strings.TrimSpace(title[:i]), title[i+len(dash):], true
		}
	}
	return title, "", false
}

func isInstrumentalMark(tag string) bool {
	var words []string
	for _, w := range strings.Fields(tag) {
		w = strings.Trim(w, ".")
		for _, f := range markFillers {
			if cut, ok := strings.CutSuffix(w, f); ok && slices.Contains(instrumentalMarks, strings.Trim(cut, ".")) {
				w = cut
			}
		}
		if w = strings.Trim(w, "."); w != "" && !slices.Contains(markFillers, w) {
			words = append(words, w)
		}
	}
	return slices.Contains(instrumentalMarks, strings.Join(words, " "))
}

// titleKey is a title without its instrumental mark and its guests, and whether
// it had the mark.
func titleKey(title string) (key string, instrumental bool) {
	rest := strings.TrimSpace(strings.ToLower(title))
	var kept []string
	for {
		before, tag, ok := trailingTag(rest)
		if !ok {
			break
		}
		rest = before
		tag = strings.TrimSpace(tag)
		switch {
		case isInstrumentalMark(tag):
			instrumental = true
		case strings.HasPrefix(tag, "feat.") || strings.HasPrefix(tag, "feat ") ||
			strings.HasPrefix(tag, "ft.") || strings.HasPrefix(tag, "featuring "):
		default:
			kept = append(kept, tag)
		}
	}
	return strings.Join(append(kept, rest), "\x00"), instrumental
}

// instrumentalSlack is how far apart in length the two versions may be.
const instrumentalSlack = 2000 // ms

// pickInstrumental is the candidate that is song without the singing, "" when
// none surely is: the same artist, the same title but for the mark, and about
// the same length. A song that is one already is its own.
func pickInstrumental(song matchable, candidates []matchable) string {
	key, already := titleKey(song.Title)
	if already {
		return song.ID
	}
	if song.DurMs <= 0 {
		return ""
	}
	best, off := "", instrumentalSlack+1
	for _, c := range candidates {
		k, marked := titleKey(c.Title)
		d := max(c.DurMs-song.DurMs, song.DurMs-c.DurMs)
		if marked && k == key && c.ID != song.ID && strings.EqualFold(c.Artist, song.Artist) && d < off {
			best, off = c.ID, d
		}
	}
	return best
}

// instrumentalJS takes a song id and reads the song, and what on its albums and
// in a search could be another version of it.
const instrumentalJS = `(async (id) => {
  const mk = MusicKit.getInstance();
  const first = async (path, params) => {
    const r = await mk.api.music(path, params);
    return r && r.data && r.data.data && r.data.data[0];
  };
  const related = (x, name) => (x && x.relationships && x.relationships[name] && x.relationships[name].data) || [];
  const norm = (s) => String(s || '').normalize('NFKC').toLowerCase().replace(/\s+/g, ' ').trim();
  const as = (x) => {
    const a = x.attributes || {};
    return { id: String(x.id), title: norm(a.name), artist: norm(a.artistName), durMs: a.durationInMillis || 0 };
  };
  try {
    if (/^i\./.test(id)) {
      const own = related(await first('/v1/me/library/songs/' + id, { include: 'catalog' }), 'catalog')[0];
      if (!own) return JSON.stringify({});
      id = String(own.id);
    }
    if (!/^\d+$/.test(id)) return JSON.stringify({});
    const catalog = '/v1/catalog/' + mk.storefrontId;
    const song = await first(catalog + '/songs/' + id, { include: 'albums' });
    if (!song || song.type !== 'songs') return JSON.stringify({});
    const a = song.attributes || {};
    const term = a.name + ' ' + a.artistName;
    const search = async (term) => {
      const r = await mk.api.music(catalog + '/search', { term, types: 'songs', limit: 25 });
      const found = r && r.data && r.data.results && r.data.results.songs;
      return (found && found.data) || [];
    };
    const album = async (x) => related(await first(catalog + '/albums/' + x.id), 'tracks');
    const looks = [search(term), search(term + ' instrumental'), ...related(song, 'albums').slice(0, 2).map(album)];
    const answers = await Promise.allSettled(looks);
    const found = answers.filter((r) => r.status === 'fulfilled');
    if (!found.length) throw answers[0].reason;
    return JSON.stringify({
      song: as(song),
      candidates: found.flatMap((r) => r.value).filter((x) => x.type === 'songs').map(as),
    });
  } catch (e) {
    return JSON.stringify({ err: (e && e.message) || String(e) });
  }
})(%s)`

// FindInstrumental is the catalog id of the instrumental version of a song, ""
// when there is none and the id given when the song is one itself. It takes a
// catalog or a library song id, only reads, and
// like SongLinks takes no lock.
func (e *Engine) FindInstrumental(id string) (string, error) {
	var out struct {
		Song       matchable   `json:"song"`
		Candidates []matchable `json:"candidates"`
		Err        string      `json:"err"`
	}
	if err := e.evalJSON(fmt.Sprintf(instrumentalJS, jsStr(id)), &out); err != nil {
		return "", err
	}
	if out.Err != "" {
		return "", errors.New(out.Err)
	}
	if found := pickInstrumental(out.Song, out.Candidates); out.Song.ID == "" || found != out.Song.ID {
		return found, nil
	}
	return id, nil
}

// swapJS puts the song to go to behind the playing one, loads it with the sound
// down to begin where the other was, and only then takes that one out.
// Meanwhile it holds the flags of a silent seek, so that the state shows the
// place, and a pause or a seek asked for is taken up. The queue entry taken out
// is kept to be put back as it was: spliceQueueItems takes and gives those
// entries (MusicKit's QueueItem, with the song as its item), not songs.
const swapJS = `(async (fromID, toID) => {
  ` + trapJS + playerWaitJS + heldAtJS + mediaJS + `
  const mk = MusicKit.getInstance();
  const q = mk.queue;
  if (window.__amtuiSwapRunning || window.__amtuiJumpRunning || window.__amtuiSeekRunning ||
    window.__amtuiSeekSilent || window.__amtuiTransportRunning) return 'the player is busy';
  const generation = window.__amtuiPlayGeneration | 0;
  const held = window.__amtuiResume && window.__amtuiResume.generation === generation ? window.__amtuiResume : null;
  const from = !q ? null : held ? q.items[heldAt(q, held)] : mk.nowPlayingItem;
  const is = (x, id) => !!x && (String(x.id) === id ||
    String(((x.attributes || {}).playParams || {}).catalogId) === id);
  if (!from || !is(from, fromID) || isVideo(from) || q.items.indexOf(from) < 0) return 'that song is not playing';

  let memo = window.__amtuiSwapMemo;
  if (!memo || memo.generation !== generation) memo = window.__amtuiSwapMemo = { generation, items: new Map() };
  const before = new Set(q.items);
  let cancelled = false;
  const replaced = () => (window.__amtuiPlayGeneration | 0) !== generation;
  const stale = () => cancelled || replaced();
  // Takes a song out of the queue, leaving the player on the one it is on.
  const drop = (x) => {
    const i = x ? q.items.indexOf(x) : -1;
    if (i < 0) return null;
    const on = held ? null : q.items[q.position];
    const out = q.spliceQueueItems ? q.spliceQueueItems(i, 1, [], false) : q.remove(i);
    const at = on ? q.items.indexOf(on) : -1;
    if (at >= 0 && q.position !== at) q.position = at;
    return (out && out[0]) || null;
  };
  let to = null;
  const load = async () => {
    const kept = memo.items.get(toID);
    if (kept && q.spliceQueueItems && q.items.indexOf(kept.item) < 0) {
      q.spliceQueueItems(q.items.indexOf(from) + 1, 0, [kept]);
      if (q.items.indexOf(kept.item) >= 0) to = kept.item;
    }
    if (!to) {
      let failed = null;
      const pending = mk.playNext({ songs: [toID] });
      if (pending && pending.catch) pending.catch((e) => { failed = e; });
      await waitFor(() => {
        to = q.items.find((x) => !before.has(x) && is(x, toID)) || null;
        return to || failed || stale();
      }, 8000, 'the other version');
      if (failed) throw failed;
    }
    if (stale()) throw new Error('something else was chosen');
    to.__amtuiNext = from.__amtuiNext;
    to.__amtuiLast = from.__amtuiLast;
    // What is put in says which song it stands for, wherever the queue has it
    // later. On the way back, what is put in is that song.
    if (from.__amtuiStands !== toID) to.__amtuiStands = fromID;
  };
  // What a load that was given up on still brings is taken out again.
  const dropLate = (tries) => {
    if (replaced()) return;
    const late = q.items.find((x) => !before.has(x) && is(x, toID));
    if (late && late !== mk.nowPlayingItem) drop(late);
    else if (tries > 0) setTimeout(() => dropLate(tries - 1), 500);
  };
  const keep = () => {
    const out = drop(from);
    if (!out || !out.item) return;
    memo.items.set(fromID, out);
    memo.items.set(String(from.id), out);
  };

  // A restored queue not yet played has nothing loaded: only the song changes.
  if (held) {
    window.__amtuiSwapRunning = true;
    try {
      await load();
      keep();
      held.id = String(to.id);
      held.index = q.items.indexOf(to);
      return '';
    } catch (e) {
      if (!replaced()) { drop(to); dropLate(30); }
      return (e && e.message) || String(e);
    } finally {
      window.__amtuiSwapRunning = false;
    }
  }

  const element = () => document.querySelector('audio');
  // the place to the fraction of a second, as the state reads it
  const heard = () => {
    const sounding = [...document.querySelectorAll('audio')].find((a) => !a.paused) || element();
    const cp = cpOf(mk);
    const coarse = mk.currentPlaybackTime || 0;
    const fine = sounding ? sounding.currentTime - ((cp && cp._buffer && cp._buffer.currentTimestampOffset) || 0) : NaN;
    return Math.abs(fine - coarse) < 1.5 ? fine : coarse;
  };
  const first = heard();
  window.__amtuiSwapRunning = true;
  window.__amtuiFade = mk.volume;
  window.__amtuiSeekTarget = first;
  window.__amtuiSeekResume = mk.playbackState === 2;
  window.__amtuiSeekRunning = true;
  window.__amtuiSeekSilent = true;
  window.__amtuiSwap = { generation, before, show: from };

  const fade = async (start, end) => {
    for (let i = 1; i <= 6 && !cancelled; i++) {
      mk.volume = start + (end - start) * i / 6;
      await sleep(20);
    }
  };
  // Loads a song of the queue to begin at the place wanted, and waits until it
  // is heard. MusicKit takes a start time from playOptions and seeks before it
  // plays; a player left paused is told to play.
  const options = (mipOf(mk) || {}).playOptions;
  const place = (item) => {
    const length = ((item.attributes || {}).durationInMillis || 0) / 1000;
    const at = window.__amtuiSeekTarget;
    return Math.max(0, length ? Math.min(at, length - 1) : at);
  };
  const change = async (item) => {
    let failed = null, asked = Date.now();
    const at = place(item);
    if (options && at > 0) options.set(item.id, { startTime: at });
    try {
      const pending = mk.changeToMediaAtIndex(q.items.indexOf(item));
      if (pending && pending.catch) pending.catch((e) => { failed = e; });
      await waitFor(() => {
        if (stale() || failed) return true;
        if (mk.volume) mk.volume = 0; // a player newly made takes up its own
        if (!mk.nowPlayingItem || mk.nowPlayingItem.id !== item.id) return false;
        const el = element();
        if (mk.playbackState === 2) return !el || (!el.paused && el.readyState >= 2);
        if (mk.playbackState === 3 && Date.now() - asked >= 1000) {
          asked = Date.now();
          trap('swap')(mk.play());
        }
        return false;
      }, 10000, 'the other version');
    } finally {
      if (options) options.delete(item.id);
    }
    if (failed) throw failed;
    if (stale()) throw new Error('something else was chosen');
  };
  // Goes where the song was, and to wherever a seek meanwhile asks for.
  const settle = async (item) => {
    let done;
    while (done !== window.__amtuiSeekTarget && !stale()) {
      done = window.__amtuiSeekTarget;
      const at = place(item);
      const there = () => {
        const off = mk.currentPlaybackTime - at;
        return off > -1.5 && off < 2.5;
      };
      if (there()) continue; // loaded at its place
      trap('swap')(mk.seekToTime(at));
      await waitFor(() => {
        const el = element();
        return stale() || (there() && mk.playbackState !== 6 && !(el && el.seeking));
      }, 20000, 'seek');
    }
    // The player loses a pause asked for while it is busy, so it is asked until
    // it stays paused.
    let since = 0, asked = 0;
    await waitFor(() => {
      const now = Date.now();
      if (stale()) return true;
      if (window.__amtuiSeekResume) {
        if (mk.playbackState === 2) return true;
        if (now - asked >= 300) { asked = now; trap('swap')(mk.play()); }
        return false;
      }
      if (mk.playbackState === 3) { since = since || now; return now - since >= 150; }
      since = 0;
      if (mk.playbackState === 2 && now - asked >= 300) { asked = now; trap('swap')(mk.pause()); }
      return false;
    }, 3000, 'pause');
  };

  // Hands the player back as it is, with one of the two songs: the one it is on.
  const release = () => {
    window.__amtuiSwapCancel = null;
    window.__amtuiSwap = null;
    window.__amtuiSeekSilent = false;
    window.__amtuiSeekRunning = false;
  };
  window.__amtuiSwapCancel = () => {
    cancelled = true;
    if (to) drop(q.items[q.position] === to ? from : to);
    mk.volume = window.__amtuiFade;
    window.__amtuiFade = null;
    release();
  };

  let why = '', changed = false;
  try {
    await load();
    await fade(mk.volume, 0);
    // unless a seek came meanwhile, on from where it has got to
    if (window.__amtuiSeekTarget === first) window.__amtuiSeekTarget = heard();
    changed = true;
    await change(to);
    await settle(to);
    if (stale()) throw new Error('something else was chosen');
    keep();
  } catch (e) {
    why = (e && e.message) || String(e);
    try {
      if (cancelled) dropLate(30);
      else if (!replaced()) {
        // back to the song that was there, asked twice: once the player has
        // been stopped it must not be left so
        for (let i = 0; changed && i < 2; i++) {
          try {
            await change(from);
            await settle(from);
            break;
          } catch (e) { if (stale()) break; }
        }
        if (to && mk.nowPlayingItem !== to) drop(to);
        dropLate(30);
      }
    } catch (again) { /* the first reason is the one to tell */ }
  } finally {
    // given up by a skip, all is handed back already
    if (!cancelled) {
      const volume = window.__amtuiFade;
      release();
      try {
        if (mk.playbackState === 2) await fade(mk.volume, volume);
      } finally {
        mk.volume = window.__amtuiFade;
        window.__amtuiFade = null;
      }
    }
    window.__amtuiSwapRunning = false;
  }
  if (why) console.warn('amtui swap ' + fromID + ' to ' + toID + ': ' + why);
  return why;
})(%s, %s)`

// swapWait is longer than all the waits of swapJS together.
const swapWait = 90 * time.Second

// SwapSong replaces the playing song with another, at the same place and paused
// or not as it was, provided fromID is still what plays. The rest of the queue
// stays. It is used to go to the instrumental version and back, and returns
// when that is done. It holds no lock meanwhile, so the keys keep working.
func (e *Engine) SwapSong(fromID, toID string) error {
	from, err := json.Marshal(fromID)
	if err != nil {
		return err
	}
	to, err := json.Marshal(toID)
	if err != nil {
		return err
	}
	e.mu.Lock()
	if e.park && !e.primed && !e.videoShown {
		_ = e.ensurePlayableLocked()
	}
	e.mu.Unlock()
	tctx, cancel := context.WithTimeout(e.ctx, swapWait)
	defer cancel()
	var why string
	if err := chromedp.Run(tctx, chromedp.Evaluate(fmt.Sprintf(swapJS, from, to), &why, awaitPromise)); err != nil {
		return err
	}
	if why != "" {
		return errors.New(why)
	}
	return nil
}
