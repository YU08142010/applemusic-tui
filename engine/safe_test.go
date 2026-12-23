package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoteTextIsMadeSafe(t *testing.T) {
	var got struct {
		Tracks []jsTrack `json:"tracks"`
	}
	if err := decode([]byte(`{"tracks":[{"title":"a\u001b]0;x\u0007\nb","artist":"c\td"}]}`), &got); err != nil {
		t.Fatal(err)
	}
	if tr := got.Tracks[0].track(); tr.Title != "a]0;x b" || tr.Artist != "c d" {
		t.Errorf("%q %q", tr.Title, tr.Artist)
	}
	if got := plainBio("a&#27;]0;x"); got != "a]0;x" {
		t.Errorf("bio %q", got)
	}
	if got := plainNote("a&#27;[2J<br>b"); got != "a[2J\nb" {
		t.Errorf("note %q", got)
	}
}

func TestRemoteTextIsMadeSafeThroughAnEmbeddedTrack(t *testing.T) {
	var got []struct {
		jsTrack
		Group string `json:"group"`
	}
	if err := decode([]byte(`[{"art":"a\u001b","group":"g\u0007"}]`), &got); err != nil {
		t.Fatal(err)
	}
	if got[0].Art != "a" || got[0].Group != "g" {
		t.Errorf("%+v", got[0])
	}
}

// With videos off, going back over one must not end on it.
func TestPreviousPassesAVideoEveryTime(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => {
	  const item = (id, type) => ({ id, type, attributes: { name: 'n' + id } });
	  const items = [item('1', 'songs'), item('2', 'musicVideo'), item('3', 'songs')];
	  const q = { items, position: 2 };
	  window.fake = { queue: q, playbackState: 2, isAuthorized: true,
	    get nowPlayingItem() { return items[q.position]; },
	    skipToNextItem: async () => { q.position++; },
	    skipToPreviousItem: async () => { q.position--; },
	    pause: async () => {} };
	  window.MusicKit = { getInstance: () => window.fake };
	  return true;
	})()`, &ok)
	look := func() { eval(t, ctx, stateJS+`.then(() => true)`, nil) }
	at := func() (n int) { eval(t, ctx, `window.fake.queue.position`, &n); return n }
	for round := range 2 {
		look()
		eval(t, ctx, `window.fake.queue.position = 1; true`, &ok) // previous, onto the video
		look()
		if got := at(); got != 0 {
			t.Fatalf("round %d: at %d, want 0", round, got)
		}
		look()
		eval(t, ctx, `window.fake.queue.position = 1; true`, &ok) // next, onto the video
		look()
		if got := at(); got != 2 {
			t.Fatalf("round %d: at %d, want 2", round, got)
		}
	}
}

func TestTheProfileIsTheUsersAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := filepath.Join(home, ".config", "amtui", "chrome")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := profileDir()
	info, serr := os.Stat(d)
	if err != nil || serr != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("%v %v %v", info.Mode(), err, serr)
	}
}
