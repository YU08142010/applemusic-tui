package engine

import (
	"fmt"
	"testing"
	"time"
)

// While the end of a song is still coming out of the voice cut, the state stays
// on that song.
func TestStateStaysOnTheSongStillBeingHeard(t *testing.T) {
	page := testPage(t)
	installLifecyclePlayer(t, page, "visible", 2, false, "open", 1, true, 2, false)
	e := &Engine{ctx: page}
	eval(t, page, `(() => {
		const mk = MusicKit.getInstance();
		const song = (id, s) => ({ id, type: 'songs', attributes: { name: id, durationInMillis: s * 1000 } });
		mk.queue = { position: 0, items: [song('a', 180), song('b', 200)] };
		window.__tail = null;
		window.__amtuiVocal = { heard: () => window.__tail, choose: () => {} };
		window.__on = (i, at) => {
			mk.queue.position = i;
			mk.nowPlayingItem = mk.queue.items[i];
			mk.currentPlaybackDuration = mk.nowPlayingItem.attributes.durationInMillis / 1000;
			mk.currentPlaybackTime = at;
		};
		__on(0, 179);
		return true;
	})()`, nil)
	poll := func() State {
		t.Helper()
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	check := func(what, id string, pos int, at time.Duration, playing bool) {
		t.Helper()
		st := poll()
		if st.Now.ID != id || st.QueuePos != pos || st.Pos != at || st.Playing != playing {
			t.Errorf("%s: %q at %d, %v, playing %v; want %q at %d, %v, %v",
				what, st.Now.ID, st.QueuePos, st.Pos, st.Playing, id, pos, at, playing)
		}
	}
	check("before", "a", 0, 179*time.Second, true)

	eval(t, page, `(() => { __on(1, 0); window.__tail = { left: 0.75, held: false }; return true; })()`, nil)
	check("tail", "a", 0, 179250*time.Millisecond, true)
	if st := poll(); st.Dur != 180*time.Second || st.Initializing || !st.Fine || len(st.Queue) != 2 {
		t.Errorf("tail: dur %v, initializing %v, fine %v, %d queued", st.Dur, st.Initializing, st.Fine, len(st.Queue))
	}
	eval(t, page, `(window.__tail = { left: 0.25, held: true })`, nil)
	check("paused", "a", 0, 179750*time.Millisecond, false)
	eval(t, page, `(window.__tail = null, true)`, nil)
	check("heard", "b", 1, 0, true)

	// the queue has run out: the player has stopped while the end still sounds
	eval(t, page, `(() => { __on(1, 199); return true; })()`, nil)
	check("last", "b", 1, 199*time.Second, true)
	eval(t, page, `(() => { const mk = MusicKit.getInstance(); mk.nowPlayingItem = null; mk.playbackState = 10;
		mk.currentPlaybackTime = 0; window.__tail = { left: 0.5, held: false }; return true; })()`, nil)
	check("end of queue", "b", 1, 199500*time.Millisecond, true)
	eval(t, page, `(() => { window.__tail = null; MusicKit.getInstance().playbackState = 2; return true; })()`, nil)

	// a video is heard as soon as it starts
	eval(t, page, `(() => { __on(0, 179); return true; })()`, nil)
	poll()
	eval(t, page, `(() => { const q = MusicKit.getInstance().queue;
		window.__amtuiVideo = true; q.items[1].type = 'music-videos'; __on(1, 0);
		window.__tail = { left: 0.5, held: false }; return true; })()`, nil)
	if st := poll(); st.Now.ID != "b" {
		t.Errorf("video following: %q", st.Now.ID)
	}

	// a song left in its middle did not run out: nothing is held
	eval(t, page, `(() => { window.__tail = null; MusicKit.getInstance().queue.items[1].type = 'songs'; __on(0, 90); return true; })()`, nil)
	poll()
	eval(t, page, `(() => { __on(1, 0); window.__tail = { left: 0.5, held: false }; return true; })()`, nil)
	check("left in the middle", "b", 1, 0, true)
}

// What the listener chooses shows at once, whatever is still sounding.
func TestChoosingForgetsTheSongStillBeingHeard(t *testing.T) {
	page := testPage(t)
	installLifecyclePlayer(t, page, "visible", 2, false, "open", 1, true, 2, false)
	e := &Engine{ctx: page}
	eval(t, page, `(window.__amtuiVocal = { heard: () => null, choose: () => { window.__chosen++; } }, true)`, nil)
	for name, act := range map[string]func() error{
		"jump": func() error { return e.JumpTo(0) },
		"next": e.Next,
		"play": func() error { return e.Play("song", "1") },
	} {
		eval(t, page, `(window.__chosen = 0)`, nil)
		_ = act() // the mock has not all a jump needs
		var n int
		eval(t, page, `window.__chosen`, &n)
		if n != 1 {
			t.Errorf("%s: chose %d times", name, n)
		}
	}
}

// The voice cut tells how much of a song that ran out is yet to be heard.
func TestVocalCutTellsWhatIsStillToBeHeard(t *testing.T) {
	page, _ := vocalModelPage(t, "keep")
	var ok bool
	await(t, page, startTones, &ok)
	setCut(t, page, 1)
	const none = `window.__amtuiVocal.heard() === null`
	full := fmt.Sprintf(`Math.abs(window.cut.behind - %v) < 1e-6`, vocalDelay/44100.0)
	ready := func() {
		t.Helper()
		fire(t, page, "playing", false, false)
		setCut(t, page, 1)
		var ok bool
		await(t, page, `(async () => {
			const until = Date.now() + 30000;
			while (Date.now() < until) {
				if (window.cut.err) await window.cut.set(1);
				if (`+full+`) return true;
				await new Promise((r) => setTimeout(r, 20));
			}
			return false;
		})()`, &ok)
		if !ok {
			t.Fatal("what is kept back never filled up")
		}
	}
	runOut := func() {
		t.Helper()
		ready()
		var left float64
		// read in the same task as the event: no poll can come between
		eval(t, page, `(() => { const e = window.element; e.paused = e.ended = true;
			e.dispatchEvent(new Event('ended'));
			const h = window.__amtuiVocal.heard();
			e.dispatchEvent(new Event('emptied'));
			e.dispatchEvent(new Event('loadstart'));
			return h ? h.left : -1; })()`, &left)
		if left < vocalDelay/44100.0-1e-6 {
			t.Fatalf("just ran out: %v left", left)
		}
	}

	runOut()
	fire(t, page, "playing", false, false)
	waitForJS(t, page, `(() => { const h = window.__amtuiVocal.heard(); return !!h && h.left < 0.6 && !h.held; })() || `+none, 30*time.Second)
	waitForJS(t, page, none, 30*time.Second)

	// a pause holds it
	runOut()
	fire(t, page, "playing", false, false)
	fire(t, page, "pause", true, false)
	waitForJS(t, page, `(() => { const h = window.__amtuiVocal.heard(); return !!h && h.held; })()`, 30*time.Second)
	var before, after float64
	hearFor(t, page, 0.2)
	eval(t, page, `window.__amtuiVocal.heard().left`, &before)
	hearFor(t, page, 1.2)
	eval(t, page, `window.__amtuiVocal.heard().left`, &after)
	if before != after || before <= 0 {
		t.Errorf("paused: %v left, then %v", before, after)
	}
	fire(t, page, "playing", false, false)
	waitForJS(t, page, none, 30*time.Second)

	// a seek, another choice and switching off leave nothing to wait for
	for name, drop := range map[string]func(){
		"seek":   func() { fire(t, page, "seeking", false, false) },
		"choose": func() { eval(t, page, `(window.__amtuiVocal.choose(), true)`, nil) },
		"off":    func() { setCut(t, page, 0) },
	} {
		runOut()
		drop()
		var gone bool
		eval(t, page, none, &gone)
		if !gone {
			t.Errorf("%s: still held", name)
		}
		hearFor(t, page, 0.2)
		eval(t, page, none, &gone)
		if !gone {
			t.Errorf("%s: held again", name)
		}
	}
}

// A seek made while the end of a song is still being heard is meant for that
// song, which the player has already left: it must not move the next one.
func TestSeekIsIgnoredWhileTheSongBeforeIsStillHeard(t *testing.T) {
	page := testPage(t)
	installLifecyclePlayer(t, page, "visible", 2, false, "open", 1, true, 2, false)
	e := &Engine{ctx: page}
	eval(t, page, `(() => {
		const mk = MusicKit.getInstance();
		const song = (id, s) => ({ id, type: 'songs', attributes: { name: id, durationInMillis: s * 1000 } });
		mk.queue = { position: 0, items: [song('a', 180), song('b', 200)] };
		window.__tail = null;
		window.__amtuiVocal = { heard: () => window.__tail, choose: () => {} };
		window.__on = (i, at) => {
			mk.queue.position = i;
			mk.nowPlayingItem = mk.queue.items[i];
			mk.currentPlaybackDuration = mk.nowPlayingItem.attributes.durationInMillis / 1000;
			mk.currentPlaybackTime = at;
		};
		__on(0, 179);
		return true;
	})()`, nil)
	poll := func() State {
		t.Helper()
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	seeks := func() bool {
		t.Helper()
		var asked bool
		eval(t, page, `(() => { delete window.__amtuiSeekTarget; window.__amtuiSeekRunning = true; return true; })()`, nil)
		if err := e.SeekTo(5 * time.Second); err != nil {
			t.Fatal(err)
		}
		eval(t, page, `window.__amtuiSeekTarget !== undefined`, &asked)
		eval(t, page, `(window.__amtuiSeekRunning = false, true)`, nil)
		return asked
	}
	if poll().Trailing {
		t.Error("trailing while the song plays")
	}

	eval(t, page, `(() => { __on(1, 0); window.__tail = { left: 0.75, held: false }; return true; })()`, nil)
	if seeks() {
		t.Error("the next song was moved before a poll had seen the tail")
	}
	if !poll().Trailing {
		t.Error("the tail is not marked")
	}

	eval(t, page, `(window.__tail = null, true)`, nil)
	if poll().Trailing {
		t.Error("still trailing once heard")
	}
	if !seeks() {
		t.Error("no seek once the song before had been heard")
	}
}
