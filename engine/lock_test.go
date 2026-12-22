package engine

import (
	"testing"
	"time"
)

// Lyrics and searches wait on Apple for seconds. A skip must not queue up
// behind them.
func TestSkippingDoesNotWaitForLyricsOrSearch(t *testing.T) {
	for name, ask := range map[string]func(*Engine){
		"lyrics": func(e *Engine) { _, _ = e.LyricsTTML("11") },
		"search": func(e *Engine) { _, _ = e.Search("song") },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testPage(t)
			eval(t, ctx, skipMock, nil)
			eval(t, ctx, `__mock.asked = 0;
			  __mock.mk.storefrontId = 'jp';
			  __mock.mk.api = { music: () => { __mock.asked++; return new Promise(() => {}); } };`, nil)
			e := &Engine{ctx: ctx}
			go ask(e)
			waitForJS(t, ctx, `__mock.asked > 0`, 5*time.Second)

			done := make(chan error, 1)
			go func() { done <- e.Next() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("the skip waited for a request to Apple")
			}
		})
	}
}
