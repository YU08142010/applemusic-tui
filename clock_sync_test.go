package main

import (
	"testing"
	"time"
)

func playingAt(pos time.Duration) model {
	m := mouseModel(120, 40, 5)
	m.st.Playing, m.st.Pos, m.st.Dur = true, pos, 4*time.Minute
	return m
}

// polled feeds what the player said when it was asked, age ago.
func polled(m model, pos, age time.Duration, fine bool) model {
	st := m.st
	st.Authed, st.Pos, st.Fine, st.At = true, pos, fine, time.Now().Add(-age)
	return feed(m, stateMsg{st: st})
}

// run ticks the clock for d, every step, and fails if it ever goes back.
func runClock(t *testing.T, m model, from time.Time, d, step time.Duration) (model, time.Time) {
	t.Helper()
	for end := from.Add(d); from.Before(end); {
		from = from.Add(step)
		before := m.st.Pos
		m = feed(m, tickMsg(from))
		if m.st.Pos < before {
			t.Fatalf("went back from %v to %v", before, m.st.Pos)
		}
	}
	return m, from
}

func off(a, b time.Duration) time.Duration { return (a - b).Abs() }

func TestClockRunsByTheTimeThatPassed(t *testing.T) {
	m := playingAt(10 * time.Second)
	start := time.Now()
	m = feed(m, tickMsg(start))
	at := m.st.Pos
	// ticks come late: 40 ms apart, not a thirtieth of a second
	m, _ = runClock(t, m, start, 2*time.Second, 40*time.Millisecond)
	if got := m.st.Pos - at; off(got, 2*time.Second) > time.Millisecond {
		t.Errorf("2 s became %v", got)
	}
}

func TestClockClosesASmallErrorWithoutGoingBack(t *testing.T) {
	for _, error := range []time.Duration{900 * time.Millisecond, -900 * time.Millisecond} {
		m := playingAt(60 * time.Second)
		now := time.Now()
		m = feed(m, tickMsg(now))
		truth := m.st.Pos + error
		m = polled(m, truth, 0, true)
		m, _ = runClock(t, m, now, 3*time.Second, time.Second/30)
		if got := m.st.Pos; off(got, truth+3*time.Second) > 50*time.Millisecond {
			t.Errorf("error %v left %v", error, got-truth-3*time.Second)
		}
	}
}

func TestClockCountsHowOldAnAnswerIs(t *testing.T) {
	m := playingAt(60 * time.Second)
	m = polled(m, 90*time.Second, 300*time.Millisecond, true) // far off: taken at once
	if off(m.st.Pos, 90300*time.Millisecond) > 50*time.Millisecond {
		t.Errorf("%v", m.st.Pos)
	}
}

// A position in whole seconds is no reason to drag the clock about.
func TestClockKeepsItsOwnAgainstACoarseAnswer(t *testing.T) {
	m := playingAt(60700 * time.Millisecond)
	now := time.Now()
	m = feed(m, tickMsg(now))
	at := m.st.Pos
	m = polled(m, 60*time.Second, 0, false)
	m, _ = runClock(t, m, now, time.Second, 50*time.Millisecond)
	if off(m.st.Pos, at+time.Second) > time.Millisecond {
		t.Errorf("%v", m.st.Pos-at)
	}
}

func TestClockStandsWherePaused(t *testing.T) {
	m := playingAt(60 * time.Second)
	m.st.Playing = false
	st := m.st
	st.Authed, st.Pos, st.Fine, st.At = true, 59600*time.Millisecond, true, time.Now().Add(-time.Second)
	m = feed(m, stateMsg{st: st})
	if m.st.Pos != 59600*time.Millisecond {
		t.Errorf("%v", m.st.Pos)
	}
}
