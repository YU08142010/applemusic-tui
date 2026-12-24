package engine

import "testing"

func TestQualityIsOfTheLoadedAsset(t *testing.T) {
	for flavor, want := range map[string]string{
		"28:ctrp256": "256kbps AAC",
		"30:cbcp256": "256kbps AAC",
		"32:ctrp64":  "64kbps AAC",
		"":           "",
		"audio":      "",
		"28:ctrp":    "",
	} {
		if got := qualityLabel(flavor); got != want {
			t.Errorf("%q: %q, want %q", flavor, got, want)
		}
	}
}

func TestStateReportsTheQualityLoaded(t *testing.T) {
	page := testPage(t)
	installLifecyclePlayer(t, page, "visible", 2, false, "open", 1, true, 2, false)
	e := &Engine{ctx: page}
	for _, c := range []struct{ item, want string }{
		{`{ id: 'a', type: 'songs', flavor: '28:ctrp256', attributes: {} }`, "256kbps AAC"},
		{`{ id: 'b', type: 'songs', attributes: {} }`, ""},
		{`{ id: 'c', type: 'music-videos', flavor: '28:ctrp256', attributes: {} }`, ""},
	} {
		eval(t, page, `(() => { const mk = MusicKit.getInstance(); mk.bitrate = 256;
			mk.queue = { position: 0, items: [`+c.item+`] }; mk.nowPlayingItem = mk.queue.items[0];
			window.__amtuiVideo = true; return true; })()`, nil)
		st, err := e.State()
		if err != nil {
			t.Fatal(err)
		}
		if st.Quality != c.want {
			t.Errorf("%s: %q, want %q", c.item, st.Quality, c.want)
		}
	}
}
