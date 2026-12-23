package engine

import (
	"testing"
	"time"
)

const resumeMock = `(() => {
  window.__log = [];
  const q = { position: -1, items: [] };
  const mk = { isAuthorized: true, queue: q, playbackState: 0, currentPlaybackTime: 0, shuffleMode: 1,
    api: { music: async (path) => ({ data: { data: [{ id: '1', attributes: {
      albumName: 'Views', releaseDate: '2015-07-31', genreNames: ['Hip-Hop/Rap', 'Music'], composerName: 'A. Graham' } }] } }) },
    setQueue: async (o) => {
      __log.push(['setQueue', o.songs.join(','), o.startWith, o.startPlaying, mk.shuffleMode].join(' '));
      q.items = o.songs.map((id) => ({ id, attributes: { name: id, durationInMillis: 200000 } }));
      q.position = o.startWith;
    },
    changeToMediaAtIndex: async (i) => { __log.push('play ' + i); q.position = i; mk.nowPlayingItem = q.items[i]; mk.playbackState = 2;
      const a = document.querySelector('audio') || document.body.appendChild(document.createElement('audio'));
      Object.defineProperty(a, 'paused', { value: false, configurable: true });
      Object.defineProperty(a, 'readyState', { value: 4, configurable: true }); },
    seekToTime: async (t) => { __log.push('seek ' + t); },
  };
  window.MusicKit = { getInstance: () => mk };
})()`

func TestResumeLoadsStoppedAndPlaysFromThere(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, resumeMock, nil)
	e := &Engine{ctx: ctx}
	if err := e.ResumeQueue([]string{"a", "b", "c"}, 1, 42*time.Second); err != nil {
		t.Fatal(err)
	}
	st, err := e.State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Playing || st.QueuePos != 1 || st.Now.ID != "b" || st.Pos != 42*time.Second || st.Dur != 200*time.Second {
		t.Fatalf("stopped state: %+v", st)
	}
	// seeking before it plays moves where it will start
	if err := e.SeekTo(50 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := e.PlayPause(); err != nil {
		t.Fatal(err)
	}
	var log []string
	for range 100 {
		eval(t, ctx, `__log`, &log)
		if len(log) == 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	want := []string{"setQueue a,b,c 1 false 0", "play 1", "seek 50"}
	if len(log) != 3 || log[0] != want[0] || log[1] != want[1] || log[2] != want[2] {
		t.Fatalf("%q", log)
	}
}

func TestSongInfo(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, resumeMock, nil)
	got, err := (&Engine{ctx: ctx}).SongInfo("1")
	want := SongInfo{Album: "Views", Released: "2015-07-31", Genre: "Hip-Hop/Rap", Composer: "A. Graham"}
	if err != nil || got != want {
		t.Fatalf("%+v %v", got, err)
	}
}
