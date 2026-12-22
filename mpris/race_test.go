package mpris

import (
	"testing"
	"time"
)

type quiet struct{}

func (quiet) PlayPause() error           { return nil }
func (quiet) Next() error                { return nil }
func (quiet) Prev() error                { return nil }
func (quiet) SeekTo(time.Duration) error { return nil }
func (quiet) SetVolume(int) error        { return nil }
func (quiet) Quit()                      {}

// The UI records each state while D-Bus calls read it. Run with -race.
func TestControlsMayBeUsedWhileTheStateChanges(t *testing.T) {
	s := &Server{ctl: quiet{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h := playerHandler{s}
		for range 100 {
			h.Play()
			h.Pause()
			h.SeekBy(1)
			h.SetPosition("/", 1)
		}
	}()
	for i := range 100 {
		s.remember(State{Playing: i%2 == 0, Position: time.Duration(i), Duration: time.Hour})
	}
	<-done
}
