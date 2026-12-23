package main

// The volume shown and changed in amtui is the system's. The web player is held
// at full volume so that the two do not multiply. Where the system volume
// cannot be read, the web player's own volume is used as before.

import (
	"sync"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

// volumeControl is sysvolume.System, or a fake in tests.
type volumeControl interface {
	Get() (level int, muted bool, err error)
	Set(level int) error
}

// systemVolume orders the writes: commands run concurrently, and only the
// latest choice may win.
type systemVolume struct {
	ctl  volumeControl
	want atomic.Int32
	mu   sync.Mutex
}

func newSystemVolume(ctl volumeControl) *systemVolume { return &systemVolume{ctl: ctl} }

// set chooses a level and returns the call that applies it.
func (s *systemVolume) set(level int) func() error {
	s.want.Store(int32(level))
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.ctl.Set(int(s.want.Load()))
	}
}

type sysVolumeMsg struct {
	level int
	muted bool
	err   error
}

// setWebVolume is a var so tests can see what the web player is told.
var setWebVolume = func(eng *engine.Engine, v int) error { return eng.SetVolume(v) }

func (m model) readVolume() tea.Cmd {
	if m.sys == nil {
		return nil
	}
	ctl := m.sys.ctl
	return func() tea.Msg {
		level, muted, err := ctl.Get()
		return sysVolumeMsg{level, muted, err}
	}
}

// applyVolume puts the system volume on screen in place of the web player's.
func (m *model) applyVolume() {
	if !m.sysOK {
		return
	}
	m.st.Volume = m.sysLevel
	if m.sysMuted {
		m.st.Volume = 0
	}
}

func (m model) changeVolume(delta int) (model, tea.Cmd) {
	level := m.st.Volume
	if m.sysOK {
		level = m.sysLevel
		if m.sysMuted {
			if delta < 0 {
				return m, nil
			}
			delta = 0 // unmute to the level it had
		}
	}
	switch {
	case delta > 0 && level >= 100:
		return m, nil // louder than 100% is left to the system's own controls
	case delta > 0:
		level = min(level+delta, 100)
	default:
		level = max(level+delta, 0)
	}
	return m.setVolume(level)
}

func (m model) setVolume(level int) (model, tea.Cmd) {
	if m.sysOK {
		m.sysLevel, m.sysMuted = level, false
		m.applyVolume()
		return m, doCmd(m.sys.set(level))
	}
	m.st.Volume = level
	eng := m.eng
	return m, doCmd(func() error { return eng.SetVolume(level) })
}
