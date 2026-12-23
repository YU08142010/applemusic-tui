package mpris

import (
	"testing"
	"time"
)

type counting struct {
	Controls
	toggles, seeks int
}

func (c *counting) PlayPause() error           { c.toggles++; return nil }
func (c *counting) SeekTo(time.Duration) error { c.seeks++; return nil }

func TestTwoPausesInARowPauseOnce(t *testing.T) {
	c := &counting{}
	s := &Server{ctl: c}
	s.remember(State{Playing: true})
	playerHandler{s}.Pause()
	playerHandler{s}.Pause()
	if c.toggles != 1 {
		t.Errorf("toggled %d times", c.toggles)
	}
}

func TestALiveStationIsNotSeeked(t *testing.T) {
	c := &counting{}
	s := &Server{ctl: c}
	s.remember(State{Live: true, Duration: time.Hour})
	playerHandler{s}.SeekBy(1e6)
	playerHandler{s}.SetPosition("/", 1e6)
	if c.seeks != 0 {
		t.Errorf("seeked %d times", c.seeks)
	}
}

func TestTheFirstStateIsPublishedWhole(t *testing.T) {
	if got := changed(State{}, State{Volume: 0}, false); !got.status || !got.volume || !got.loop || !got.shuffle || !got.metadata {
		t.Errorf("%+v", got)
	}
	if got := changed(State{}, State{}, true); got.status || got.volume || got.metadata {
		t.Errorf("%+v", got)
	}
}

func TestAPlayPauseKeyIsCountedBetweenTwoPauses(t *testing.T) {
	c := &counting{}
	s := &Server{ctl: c}
	s.remember(State{Playing: true})
	h := playerHandler{s}
	h.Pause()
	h.PlayPause()
	h.Pause()
	if c.toggles != 3 {
		t.Errorf("toggled %d times", c.toggles)
	}
}

// Play was pressed in amtui itself: a Pause right after is a new request.
func TestAPauseAfterPlayingElsewherePauses(t *testing.T) {
	c := &counting{}
	s := &Server{ctl: c}
	s.remember(State{Playing: true})
	h := playerHandler{s}
	h.Pause()
	s.remember(State{Playing: false})
	s.remember(State{Playing: true})
	h.Pause()
	if c.toggles != 2 {
		t.Errorf("toggled %d times", c.toggles)
	}
}

// The state a player starts with is published though nothing has changed yet.
func TestTheServerTakesItsFirstStateWhole(t *testing.T) {
	s := &Server{}
	if c := s.take(State{}); !c.status || !c.volume || !c.metadata {
		t.Errorf("first: %+v", c)
	}
	s.remember(State{})
	if c := s.take(State{}); c.status || c.volume || c.metadata {
		t.Errorf("then: %+v", c)
	}
}
