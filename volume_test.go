package main

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

type fakeSystem struct {
	level int
	muted bool
	err   error
	sets  []int
}

func (f *fakeSystem) Get() (int, bool, error) { return f.level, f.muted, f.err }
func (f *fakeSystem) Set(v int) error {
	f.sets = append(f.sets, v)
	f.level, f.muted = v, false
	return f.err
}

// drain executes a command and everything batched inside it.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, drain(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func update(m model, msg tea.Msg) (model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(model), cmd
}

// volumeModel has the player focused and has read the system volume once.
func volumeModel(f *fakeSystem) model {
	m := tabModel(100, 34)
	m.focus, m.sys = focusPlayer, newSystemVolume(f)
	m, _ = update(m, m.readVolume()())
	return m
}

func webVolumes(t *testing.T) *[]int {
	var got []int
	old := setWebVolume
	t.Cleanup(func() { setWebVolume = old })
	setWebVolume = func(_ *engine.Engine, v int) error { got = append(got, v); return nil }
	return &got
}

func TestVolumeShownAndChangedIsTheSystems(t *testing.T) {
	webVolumes(t)
	f := &fakeSystem{level: 40}
	m := volumeModel(f)
	if m.st.Volume != 40 {
		t.Fatalf("shown = %d", m.st.Volume)
	}
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyUp})
	drain(cmd)
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyDown})
	drain(cmd)
	_, cmd = update(m, tea.KeyMsg{Type: tea.KeyDown})
	drain(cmd)
	if len(f.sets) != 3 || f.sets[0] != 45 || f.sets[2] != 35 {
		t.Fatalf("system was set to %v", f.sets)
	}
}

func TestPlayerIsHeldAtFullOnlyOnceTheSystemAnswers(t *testing.T) {
	for _, test := range []struct {
		name string
		sys  *fakeSystem
		want int
	}{
		{"system volume works", &fakeSystem{level: 5}, 100},
		{"no system volume", &fakeSystem{err: errors.New("no server")}, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			web := webVolumes(t)
			m := volumeModel(test.sys)
			m, cmd := update(m, stateMsg{st: engine.State{Authed: true, Volume: 30}})
			drain(cmd)
			if test.want < 0 {
				if len(*web) != 0 || m.st.Volume != 30 {
					t.Fatalf("web set to %v, shown %d; want the player's own volume left alone", *web, m.st.Volume)
				}
				return
			}
			if len(*web) != 1 || (*web)[0] != 100 || m.st.Volume != 5 {
				t.Fatalf("web set to %v, shown %d", *web, m.st.Volume)
			}
		})
	}
}

func TestLoudAndMutedSystemVolumes(t *testing.T) {
	webVolumes(t)
	ascii(t)
	f := &fakeSystem{level: 140}
	m := volumeModel(f)
	if view := m.View(); !strings.Contains(view, "▮▮▮▮▮▮ 140%") {
		t.Fatal("140% is not drawn as a full meter")
	}
	_, cmd := update(m, tea.KeyMsg{Type: tea.KeyUp})
	drain(cmd)
	if len(f.sets) != 0 {
		t.Fatalf("up above 100%% changed the volume to %v", f.sets)
	}

	f = &fakeSystem{level: 60, muted: true}
	m = volumeModel(f)
	if m.st.Volume != 0 {
		t.Fatalf("muted shows %d%%", m.st.Volume)
	}
	_, cmd = update(m, tea.KeyMsg{Type: tea.KeyDown})
	drain(cmd)
	if len(f.sets) != 0 {
		t.Fatalf("down while muted set %v", f.sets)
	}
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyUp})
	drain(cmd)
	if len(f.sets) != 1 || f.sets[0] != 60 || m.st.Volume != 60 {
		t.Fatalf("up while muted: set %v, shown %d; want the old level back", f.sets, m.st.Volume)
	}
}

func TestMediaKeyVolumeControlsUseTheSystem(t *testing.T) {
	f := &fakeSystem{level: 40}
	c := mprisControls{volume: newSystemVolume(f)}
	if err := c.SetVolume(70); err != nil || len(f.sets) != 1 || f.sets[0] != 70 {
		t.Fatalf("err=%v sets=%v", err, f.sets)
	}
}
