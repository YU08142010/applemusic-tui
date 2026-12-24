package engine

import "testing"

func TestQualityIsOfTheLoadedAsset(t *testing.T) {
	for flavor, want := range map[string]string{
		"28:ctrp256": "256kbps AAC",
		"28:CTRP256": "256kbps AAC",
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
		// the assets of the item, one of them at the address that was loaded
		{`{ id: 'd', type: 'songs', assetURL: 'u256', attributes: {},
			assets: [{ flavor: '32:ctrp64', URL: 'u64' }, { flavor: '28:ctrp256', URL: 'u256' }] }`, "256kbps AAC"},
		// none of them at it: which is loaded is not told
		{`{ id: 'e', type: 'songs', assetURL: 'playlist', attributes: {},
			assets: [{ flavor: '28:ctrp256', URL: 'u256' }] }`, ""},
		{`{ id: 'f', type: 'songs', assets: [{ flavor: '28:ctrp256' }], attributes: {} }`, ""},
		{`{ id: 'g', type: 'songs', playbackData: { flavor: '28:ctrp256' }, attributes: {} }`, "256kbps AAC"},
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
