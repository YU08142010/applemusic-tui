package sysvolume

import "testing"

// A paused stream is taken down, or left on no output: the volume stays that of
// the output amtui was on, not the default's.
func TestThePausedVolumeIsOfTheOutputAmtuiWasOn(t *testing.T) {
	for _, idle := range []string{"", "nowhere"} {
		s, f := twoOutputs()
		f.stream = "phones" // put there by something else
		if level, _, _ := s.Get(); level != 50 {
			t.Fatalf("playing: %d", level)
		}
		f.stream = idle
		if level, _, err := s.Get(); err != nil || level != 50 {
			t.Errorf("stream %q: level %d, %v", idle, level, err)
		}
		delete(f.volumes, "phones") // unplugged
		if level, _, err := s.Get(); err != nil || level != 100 {
			t.Errorf("stream %q, unplugged: level %d, %v", idle, level, err)
		}
	}
}

func TestBackOnTheDefaultTheOldOutputIsForgotten(t *testing.T) {
	s, f := twoOutputs()
	f.stream = "phones"
	s.Get()
	f.stream = "speakers"
	s.Get()
	f.stream = ""
	if level, _, _ := s.Get(); level != 100 {
		t.Errorf("level %d", level)
	}
}
