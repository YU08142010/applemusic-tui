package engine

import "testing"

// Overlapping boosts add up, so the preamp has to go by what the filters do
// together, not by the largest band.
func TestEQPreampCoversTheFiltersTogether(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `(() => { document.body.appendChild(document.createElement('audio')); return true; })()`, nil)
	e := &Engine{ctx: ctx}
	for _, c := range []struct {
		gains    [10]int
		min, max float64 // of the preamp, in dB
	}{
		{[10]int{}, 0, 0},
		{[10]int{-12, -12, -12, -12, -12, -12, -12, -12, -12, -12}, 0, 0},
		{[10]int{0, 0, 0, 8, 8, 8, 0, 0, 0, 0}, -11.6, -10.6},
		{[10]int{12, 12, 12, 12, 0, 0, 0, 0, 0, 0}, -18, -16.8},
	} {
		if err := e.SetEQ(c.gains); err != nil {
			t.Fatal(err)
		}
		var db float64
		eval(t, ctx, `20 * Math.log10(window.__amtuiEQ.graphs.get(document.querySelector('audio')).preamp.gain.value)`, &db)
		if db < c.min-0.01 || db > c.max+0.01 {
			t.Errorf("%v: preamp %.2f dB, want %v..%v", c.gains, db, c.min, c.max)
		}
	}
}
