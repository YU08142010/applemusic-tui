package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTheInstrumentalOfASongIsMatchedStrictly(t *testing.T) {
	song := matchable{ID: "1", Title: "night (feat. b)", Artist: "a", DurMs: 200000}
	c := func(id, title, artist string, dur int) matchable {
		return matchable{ID: id, Title: title, Artist: artist, DurMs: dur}
	}
	for _, x := range []struct {
		title string
		want  bool
	}{
		{"night (instrumental)", true},
		{"night [instrumental version]", true},
		{"night - instrumental", true},
		{"night -instrumental-", true},
		{"night (inst.)", true},
		{"night (feat. b) (karaoke version)", true},
		{"night (off vocal ver.)", true},
		{"night (オフボーカル)", true},
		{"night 【カラオケ】", true},
		{"night (伴奏)", true},
		{"night (инструментал)", true},
		{"night (version instrumentale)", true},
		{"night (반주)", true},
		{"night", false},
		{"night (remix)", false},
		{"night (remix) (instrumental)", false},
		{"night (less vocal)", false},
		{"nights (instrumental)", false},
		{"night instrumentally", false},
	} {
		got := pickInstrumental(song, []matchable{c("2", x.title, "a", 200500)})
		if (got == "2") != x.want {
			t.Errorf("%q: picked %q, want match %v", x.title, got, x.want)
		}
	}
	mark := "night (instrumental)"
	for name, bad := range map[string]matchable{
		"another artist": c("2", mark, "karaoke stars", 200000),
		"too long":       c("2", mark, "a", 202500),
		"no duration":    c("2", mark, "a", 0),
		"itself":         c("1", mark, "a", 200000),
	} {
		if got := pickInstrumental(song, []matchable{bad}); got != "" {
			t.Errorf("%s: picked %q", name, got)
		}
	}
	if got := pickInstrumental(song, []matchable{c("2", mark, "a", 201500), c("3", mark, "a", 200100)}); got != "3" {
		t.Errorf("the closest length: %q", got)
	}
	already := matchable{ID: "1", Title: mark, Artist: "a", DurMs: 200000}
	if got := pickInstrumental(already, []matchable{c("2", mark, "a", 200000)}); got != "1" {
		t.Errorf("an instrumental is its own: %q", got)
	}
}

func TestFindInstrumentalReadsTheCatalog(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `(() => {
	  const song = (id, name, type) => ({ id, type: type || 'songs', attributes: { name, artistName: 'Who', durationInMillis: 200000 } });
	  const mk = { storefrontId: 'de', api: { music: async (p, q) => {
	    if (p === '/v1/me/library/songs/i.1') return { data: { data: [{ relationships: { catalog: { data: [{ id: '10' }] } } }] } };
	    if (p === '/v1/catalog/de/songs/10') return { data: { data: [{ ...song('10', 'Ｓｏｎｇ'), relationships: { albums: { data: [{ id: '5' }] } } }] } };
	    if (p === '/v1/me/library/songs/i.2') return { data: { data: [{ relationships: { catalog: { data: [{ id: '30' }] } } }] } };
    if (p === '/v1/catalog/de/songs/30') return { data: { data: [song('30', 'Song (Instrumental)')] } };
    if (p === '/v1/catalog/de/songs/20') return { data: { data: [{ ...song('20', 'Other'), relationships: { albums: { data: [{ id: '6' }] } } }] } };
	    if (p === '/v1/catalog/de/albums/5') return { data: { data: [{ relationships: { tracks: { data: [song('10', 'Song')] } } }] } };
	    if (p === '/v1/catalog/de/albums/6') return { data: { data: [{ relationships: { tracks: { data: [
	      song('21', 'Other (Instrumental)'), song('22', 'Other (Instrumental)', 'music-videos')] } } }] } };
	    if (p === '/v1/catalog/de/search') return { data: { results: { songs: { data:
	      q.term.startsWith('Ｓｏｎｇ') ? [song('11', 'Song (Instrumental)')] : [] } } } };
	    throw new Error('not found ' + p);
	  } } };
	  window.MusicKit = { getInstance: () => mk };
	})()`, nil)
	e := &Engine{ctx: ctx}
	for id, want := range map[string]string{"10": "11", "i.1": "11", "30": "30", "i.2": "i.2", "20": "21", "404": "", "i.own": "", "a/b": ""} {
		got, err := e.FindInstrumental(id)
		if got != want || (err != nil) != (id == "404" || id == "i.own") {
			t.Errorf("instrumental of %s = %q, %v; want %q", id, got, err, want)
		}
	}
}

// swapMock is a player with the queue a, b, c on b, 42.5 s in. Its queue is
// like MusicKit 3's: items gives the songs, spliceQueueItems takes and gives the
// wrappers they are held in, a position outside the queue lands on the first
// song, changing songs stops the player first, and a start time left in
// playOptions is where the song begins.
const swapMock = `(() => {
  const item = (id) => ({ id, type: 'songs', attributes: { name: id, durationInMillis: 180000 } });
  const later = (ms) => new Promise((r) => setTimeout(r, ms));
  const q = { _at: 1, _queueItems: ['a', 'b', 'c'].map((id) => ({ item: item(id) })),
    get items() { return this._queueItems.map((w) => w.item); },
    get position() { return this._at; }, set position(i) { this._at = this._queueItems[i] ? i : 0; },
    spliceQueueItems(at, n, add) { return this._queueItems.splice(at, n, ...(add || []).filter((w) => w && w.item)); } };
  const playOptions = new Map();
  const mk = window.__mock = { queue: q, playbackState: 2, currentPlaybackTime: 42.5, _volume: 0.8,
    services: { mediaItemPlayback: { playOptions } },
    loads: 0, seeks: 0, heard: [], failLoad: false, failChange: '', deaf: false, slow: 30,
    get volume() { return this._volume; }, set volume(v) { this._volume = v; },
    get nowPlayingItem() { return this.loaded; },
    playNext({ songs }) { this.loads++; if (!this.failLoad) setTimeout(() => q._queueItems.splice(q.position + 1, 0, ...songs.map((id) => ({ item: item(id) }))), 20); return new Promise(() => {}); },
    async changeToMediaAtIndex(i) {
      this.loaded = undefined; this.playbackState = 4; this.currentPlaybackTime = 0;
      await later(this.slow);
      q.position = i;
      const next = q.items[q.position];
      if (next.id === this.failChange) throw new Error('no licence');
      const options = playOptions.get(next.id);
      playOptions.delete(next.id);
      this.loaded = next; this.currentPlaybackTime = (options && options.startTime) || 0;
      this.playbackState = this.deaf ? 3 : 2;
      this.heard.push(this.volume);
    },
    async seekToTime(t) { this.seeks++; this.currentPlaybackTime = t; },
    async pause() { this.playbackState = 3; },
    async play() { this.playbackState = 2; },
  };
  mk.loaded = q.items[1];
  window.MusicKit = { getInstance: () => mk };
})()`

const swapState = `[__mock.queue.items.map((i) => i.id + (i.__amtuiNext ? '+' : '')).join(''), __mock.queue.position, __mock.nowPlayingItem.id,
  Math.round(__mock.currentPlaybackTime * 10) / 10, __mock.playbackState, __mock.volume, !!window.__amtuiSeekRunning, !!window.__amtuiSeekSilent].join(' ')`

func swapPage(t *testing.T, setup string) (*Engine, func(string)) {
	ctx := testPage(t)
	eval(t, ctx, swapMock, nil)
	if setup != "" {
		eval(t, ctx, setup, nil)
	}
	return &Engine{ctx: ctx}, func(want string) {
		t.Helper()
		var got string
		eval(t, ctx, swapState, &got)
		if got != want {
			t.Errorf("player = %q, want %q", got, want)
		}
	}
}

func TestSwappingKeepsThePlaceTheQueueAndTheVolume(t *testing.T) {
	e, check := swapPage(t, `__mock.queue.items[1].__amtuiNext = true`)
	if err := e.SwapSong("b", "x"); err != nil {
		t.Fatal(err)
	}
	check("ax+c 1 x 42.5 2 0.8 false false")
	var heard float64
	eval(t, e.ctx, `__mock.heard[0]`, &heard)
	if heard != 0 {
		t.Errorf("the new song was loaded at volume %v", heard)
	}
	// and back, with the song that was there before and nothing loaded anew
	if err := e.SwapSong("x", "b"); err != nil {
		t.Fatal(err)
	}
	check("ab+c 1 b 42.5 2 0.8 false false")
	// again and again, from wherever it has got to
	for i, to := range []string{"x", "b", "x", "b"} {
		at := 50 + 10*i
		eval(t, e.ctx, fmt.Sprintf(`__mock.currentPlaybackTime = %d`, at), nil)
		from := "b"
		if to == "b" {
			from = "x"
		}
		if err := e.SwapSong(from, to); err != nil {
			t.Fatal(err)
		}
		queue := "a" + to + "+c"
		check(fmt.Sprintf("%s 1 %s %d 2 0.8 false false", queue, to, at))
	}
	var seeks int
	eval(t, e.ctx, `__mock.seeks`, &seeks)
	if seeks != 0 {
		t.Errorf("seeks after loading = %d: the song is to be loaded at its place", seeks)
	}
	var loads int
	eval(t, e.ctx, `__mock.loads`, &loads)
	if loads != 1 {
		t.Errorf("songs loaded = %d, want 1", loads)
	}
}

func TestSwappingBackAndForthWhilePaused(t *testing.T) {
	e, check := swapPage(t, `__mock.playbackState = 3`)
	for _, x := range [][2]string{{"b", "x"}, {"x", "b"}, {"b", "x"}} {
		if err := e.SwapSong(x[0], x[1]); err != nil {
			t.Fatal(err)
		}
		check("a" + x[1] + "c 1 " + x[1] + " 42.5 3 0.8 false false")
	}
}

// A player that loads a song and then does not start it is started again.
func TestASwapNeverLeavesThePlayerStopped(t *testing.T) {
	e, check := swapPage(t, `__mock.deaf = true`)
	if err := e.SwapSong("b", "x"); err != nil {
		t.Fatal(err)
	}
	check("axc 1 x 42.5 2 0.8 false false")
}

// A player that ignores the start time is sent there.
func TestASwapSeeksWhenTheStartTimeIsIgnored(t *testing.T) {
	e, check := swapPage(t, `__mock.services = {}`)
	if err := e.SwapSong("b", "x"); err != nil {
		t.Fatal(err)
	}
	check("axc 1 x 42.5 2 0.8 false false")
}

func TestSwappingWhilePausedStaysPaused(t *testing.T) {
	e, check := swapPage(t, `__mock.playbackState = 3`)
	if err := e.SwapSong("b", "x"); err != nil {
		t.Fatal(err)
	}
	check("axc 1 x 42.5 3 0.8 false false")
}

func TestASwapThatFailsLeavesThingsAsTheyWere(t *testing.T) {
	for name, c := range map[string]struct{ setup, from, want string }{
		"not that song": {"", "a", "abc 1 b 42.5 2 0.8 false false"},
		"no such song":  {`__mock.failLoad = true`, "b", "abc 1 b 42.5 2 0.8 false false"},
		"will not load": {`__mock.failChange = 'x'`, "b", "abc 1 b 42.5 2 0.8 false false"},
	} {
		t.Run(name, func(t *testing.T) {
			e, check := swapPage(t, c.setup)
			if err := e.SwapSong(c.from, "x"); err == nil {
				t.Fatal("no error")
			}
			check(c.want)
		})
	}
}

func TestNothingIsSeenToChangeUntilTheSwapIsDone(t *testing.T) {
	e, check := swapPage(t, `__mock.slow = 700`)
	done := make(chan error, 1)
	go func() { done <- e.SwapSong("b", "x") }()
	waitForJS(t, e.ctx, `__mock.queue.items.length === 4 && __mock.volume === 0`, 5*time.Second)
	st, err := e.State()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, x := range st.Queue {
		ids = append(ids, x.ID)
	}
	if st.Now.ID != "b" || strings.Join(ids, "") != "abc" || st.QueuePos != 1 || st.Volume != 80 || !st.Playing || st.Pos != 42500*time.Millisecond {
		t.Errorf("during: now %s queue %v at %d volume %d playing %v pos %v", st.Now.ID, ids, st.QueuePos, st.Volume, st.Playing, st.Pos)
	}
	// what is asked for meanwhile is what the new song is left with
	for _, err := range []error{e.SetVolume(30), e.PlayPause(), e.SeekTo(60 * time.Second)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	check("axc 1 x 60 3 0.3 false false")
}

func TestAChoiceMadeDuringASwapWins(t *testing.T) {
	e, _ := swapPage(t, `__mock.slow = 500`)
	done := make(chan error, 1)
	go func() { done <- e.SwapSong("b", "x") }()
	waitForJS(t, e.ctx, `__mock.queue.items.length === 4`, 5*time.Second)
	eval(t, e.ctx, `window.__amtuiPlayGeneration = 7`, nil)
	if err := <-done; err == nil {
		t.Fatal("no error")
	}
	var volume float64
	eval(t, e.ctx, `__mock.volume`, &volume)
	if volume != 0.8 {
		t.Errorf("volume = %v", volume)
	}
}

// The song put behind the playing one is not the next one to skip to.
func TestASkipDuringASwapGoesToTheNextSong(t *testing.T) {
	for name, when := range map[string]string{
		"while loading": `__mock.queue.items.length === 4 && __mock.queue.position === 1`,
		"once loaded":   `__mock.queue.position === 2`,
	} {
		t.Run(name, func(t *testing.T) {
			setup := `__mock.slow = 500`
			if name == "once loaded" {
				// no start time taken, and the seek never arrives
				setup = `__mock.services = {}; __mock.seekToTime = () => new Promise(() => {})`
			}
			e, check := swapPage(t, setup)
			done := make(chan error, 1)
			go func() { done <- e.SwapSong("b", "x") }()
			waitForJS(t, e.ctx, when, 5*time.Second)
			if err := e.Next(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err == nil {
				t.Fatal("no error")
			}
			waitForJS(t, e.ctx, `(__mock.nowPlayingItem || {}).id === 'c' && !window.__amtuiJumpRunning`, 5*time.Second)
			want := "abc 2 c 0 2 0.8 false false"
			if name == "once loaded" {
				want = "axc 2 c 0 2 0.8 false false"
			}
			check(want)
		})
	}
}

// The entry put in is marked with the song it stands for, so that it is told
// from others of its id wherever the queue has it.
func TestASwappedInEntryCarriesTheSongItStandsFor(t *testing.T) {
	// x is in the queue as itself too
	e, _ := swapPage(t, `__mock.queue._queueItems.push({ item: { id: 'x', type: 'songs', attributes: { name: 'x' } } })`)
	marks := func(want string) {
		t.Helper()
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, q := range st.Queue {
			got = append(got, q.ID+"="+q.Stands)
		}
		if s := st.Now.ID + "=" + st.Now.Stands + " | " + strings.Join(got, " "); s != want {
			t.Errorf("state %q, want %q", s, want)
		}
	}
	swap := func(from, to string) {
		t.Helper()
		if err := e.SwapSong(from, to); err != nil {
			t.Fatal(err)
		}
	}
	swap("b", "x")
	marks("x=b | a= x=b c= x=")
	// moved to the end, it takes the mark along
	eval(t, e.ctx, `(() => { const q = __mock.queue; q.spliceQueueItems(3, 0, q.spliceQueueItems(1, 1, []));
	  q.position = 3; })()`, nil)
	marks("x=b | a= c= x= x=b")
	swap("x", "b")
	marks("b= | a= c= x= b=")
	swap("b", "x")
	marks("x=b | a= c= x= x=b")
}
