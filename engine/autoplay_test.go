package engine

import (
	"fmt"
	"testing"
)

// Apple's autoplay appends recommended tracks behind a playlist. It is off
// unless asked for, and has to be written as false: MusicKit keeps the last
// value it was given.
func TestAutoplayFollowsTheSettingBeforeTheQueueIsBuilt(t *testing.T) {
	for _, on := range []bool{false, true} {
		t.Run(fmt.Sprint(on), func(t *testing.T) {
			ctx := testPage(t)
			eval(t, ctx, fmt.Sprintf(`(() => {
			  const mk = window.__mockMK = {
			    autoplayEnabled: %t,
			    playbackState: 2,
			    setQueue() {
			      window.__atSetQueue = mk.autoplayEnabled;
			      return new Promise(() => {});
			    },
			  };
			  window.MusicKit = { getInstance: () => mk };
			})()`, !on), nil)

			var ok, got bool
			eval(t, ctx, autoplayScript(on), &ok)
			eval(t, ctx, `window.__mockMK.autoplayEnabled`, &got)
			if got != on {
				t.Fatalf("after startup autoplayEnabled = %t, want %t", got, on)
			}

			eval(t, ctx, `window.__mockMK.autoplayEnabled = !window.__mockMK.autoplayEnabled`, nil)
			eval(t, ctx, fmt.Sprintf(playItemJS, "playlist", jsStr("p.1")), &ok)
			eval(t, ctx, `window.__atSetQueue`, &got)
			if got != on {
				t.Fatalf("at setQueue autoplayEnabled = %t, want %t", got, on)
			}
		})
	}
}
