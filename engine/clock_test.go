package engine

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// MusicKit counts whole seconds; the element that plays has the position.
func TestStatePositionComesFromThePlayingElement(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => { window.fake = { currentPlaybackTime: 140, playbackState: 2, queue: null,
		nowPlayingItem: { id: '1', type: 'songs', attributes: {} } };
	window.MusicKit = { getInstance: () => window.fake };
	for (const [paused, at] of [[true, 3], [false, 140.32]]) {
		const a = document.createElement('audio');
		Object.defineProperty(a, 'paused', { get: () => paused });
		Object.defineProperty(a, 'currentTime', { get: () => window.at && !paused ? window.at : at });
		document.body.appendChild(a);
	}
	return true })()`, &ok)
	read := func() string {
		var got string
		if err := chromedp.Run(ctx, chromedp.Evaluate(stateJS+`.then((s) => { const x = JSON.parse(s); return x.pos + ' ' + x.fine })`, &got, awaitPromise)); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read(); got != "140.32 true" {
		t.Errorf("playing: %q", got)
	}
	// an element that says something else altogether is not believed
	eval(t, ctx, `(() => { window.at = 900; return true })()`, &ok)
	if got := read(); got != "140 false" {
		t.Errorf("another timeline: %q", got)
	}
	// MusicKit's buffer may place the song further along the element's time
	eval(t, ctx, `(() => { window.at = 900.5; window.fake._mediaItemPlayback = { _currentPlayer: { _buffer: { currentTimestampOffset: 760 } } }; return true })()`, &ok)
	if got := read(); got != "140.5 true" {
		t.Errorf("with an offset: %q", got)
	}
}
