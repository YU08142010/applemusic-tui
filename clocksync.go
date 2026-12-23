package main

// The position shown runs on amtui's own clock and is set right by the player's
// answers, without going back where that can be helped: lyrics would flick.

import (
	"time"

	"github.com/YU08142010/applemusic-tui/engine"
)

const (
	clockStep  = time.Second / 30
	clockNoise = 30 * time.Millisecond   // not worth correcting
	clockLost  = 1500 * time.Millisecond // further off, the player is taken at its word
)

// advancePos moves the position on by the time since the last tick, and makes
// up some of the drift: half again as fast or half as fast, never backwards.
func (m *model) advancePos(now time.Time) {
	step := clockStep
	if d := now.Sub(m.clockAt); !m.clockAt.IsZero() && d >= 0 && d <= time.Second {
		step = d
	}
	fix := max(-step/2, min(step/2, m.drift))
	m.drift -= fix
	m.st.Pos += step + fix
}

// reconcile is the position to show on an answer about the same song.
func (m *model) reconcile(st engine.State) time.Duration {
	d := st.Pos - m.st.Pos
	switch {
	case d <= -clockLost || d >= clockLost:
		return st.Pos
	case !st.Fine: // whole seconds say less than the clock does
		return m.st.Pos
	case !st.Playing:
		return st.Pos
	case d.Abs() > clockNoise:
		m.drift = d
	}
	return m.st.Pos
}
