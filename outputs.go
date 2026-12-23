package main

// The list "O" opens: where amtui's sound goes.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/sysvolume"
)

type outputControl interface {
	Outputs() ([]sysvolume.Output, error)
	Move(name string) error
}

type outputPicker struct {
	list []sysvolume.Output
	sel  int
}

type outputsMsg struct {
	list []sysvolume.Output
	err  error
}

func (m model) askOutputs() (model, tea.Cmd) {
	if m.sys == nil {
		return m, nil
	}
	ctl, ok := m.sys.ctl.(outputControl)
	if !ok {
		return m, nil
	}
	return m, func() tea.Msg {
		list, err := ctl.Outputs()
		return outputsMsg{list, err}
	}
}

func (m *model) gotOutputs(msg outputsMsg) {
	if msg.err != nil || len(msg.list) == 0 {
		m.note, m.noteAt = "no outputs found", m.t
		return
	}
	// asked for before something else was opened
	if m.searchOpen || m.palette != nil || m.menu != nil || m.helpOpen || m.acctOpen || m.quitOpen || m.eqPick != nil || m.layoutPick != nil || m.confirm != nil || m.doomed != nil {
		return
	}
	// "Default" gives the choosing back to the system
	p := &outputPicker{list: append([]sysvolume.Output{{Label: "Default"}}, msg.list...)}
	for i, o := range p.list {
		if o.Current {
			p.sel = i
		}
	}
	m.outputs = p
}

func (m model) chooseOutput(i int) (model, tea.Cmd) {
	name := m.outputs.list[i].Name
	ctl := m.sys.ctl.(outputControl)
	m.outputs = nil
	// a mute ends with the output it was for, which gets its level back
	m.muteFrom = 0
	return m, doCmd(func() error { return ctl.Move(name) })
}

func (m model) updateOutputs(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := *m.outputs
	switch m.keys.pressed(msg.String()) {
	case "ctrl+c":
		return m.quit()
	case "esc", "O", "q":
		m.outputs = nil
		return m, nil
	case "up", "k":
		p.sel = max(0, p.sel-1)
	case "down", "j":
		p.sel = min(len(p.list)-1, p.sel+1)
	case "enter":
		return m.chooseOutput(p.sel)
	}
	m.outputs = &p
	return m, nil
}

const outputsWidth = 40

func (m model) outputsBox() string {
	lines := []string{colored(fgFaint, true, " OUTPUT")}
	for i, o := range m.outputs.list {
		dot := "○ "
		if o.Current {
			dot = "● "
		}
		label := dot + ansi.Truncate(o.Label, outputsWidth-6, "…")
		line := colored(fgDim, false, "   "+label)
		if i == m.outputs.sel {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, label), outputsWidth))
		}
		lines = append(lines, line)
	}
	for i := range lines {
		lines[i] = pad(lines[i], outputsWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// outputsMouse chooses the output clicked; a click elsewhere closes the list.
func (m model) outputsMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	p, n := *m.outputs, len(m.outputs.list)
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		p.sel = max(0, p.sel-1)
		m.outputs = &p
	case tea.MouseButtonWheelDown:
		p.sel = min(n-1, p.sel+1)
		m.outputs = &p
	case tea.MouseButtonLeft:
		x, y := dialogOrigin(m.w, m.h, m.outputsBox())
		// below the border and the heading
		if row := msg.Y - y - 2; msg.X > x && msg.X <= x+outputsWidth && row >= 0 && row < n {
			return m.chooseOutput(row)
		}
		m.outputs = nil
	}
	return m, nil
}
