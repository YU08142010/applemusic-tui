package main

// The equalizer's actions, the list P opens, and the pointer on the panel.

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// eqChoices are Auto, the presets, and the mix made by hand if there is one.
func (m model) eqChoices() []eqPreset {
	out := append([]eqPreset{{name: autoName}}, eqPresets...)
	if eqPresetName(m.eqCustom) == "Custom" {
		out = append(out, eqPreset{"Custom", m.eqCustom})
	}
	return out
}

// eqApplied is what the player is given: flat while switched off.
func (m model) eqApplied() [10]int {
	if m.eqOff {
		return [10]int{}
	}
	return m.eqGains
}

// commitEQ saves the equalizer and gives it to the player.
func (m model) commitEQ() (model, tea.Cmd) {
	saveEQ(eqSaved{gains: m.eqGains, custom: m.eqCustom, off: m.eqOff, auto: m.eqAuto})
	return m, sendEQ(m.eng.SetEQ, m.eqApplied())
}

// eqLatest keeps changes made faster than the player takes them in order.
var eqLatest struct {
	sync.Mutex
	want atomic.Pointer[[10]int]
}

// sendEQ is the command that gives the player these gains, or any chosen since.
func sendEQ(set func([10]int) error, gains [10]int) tea.Cmd {
	eqLatest.want.Store(&gains)
	return doCmd(func() error {
		eqLatest.Lock()
		defer eqLatest.Unlock()
		return set(*eqLatest.want.Load())
	})
}

// useEQ switches to these gains, turning the equalizer on.
func (m model) useEQ(gains [10]int) (model, tea.Cmd) {
	m.eqGains, m.eqOff, m.eqAuto = gains, false, false
	return m.commitEQ()
}

// choose takes a line of the preset list.
func (m model) choose(i int) (model, tea.Cmd) {
	if i == 0 {
		return m.useAuto()
	}
	return m.useEQ(m.eqChoices()[i].gains)
}

// setBand is a change by hand, which is what Custom remembers.
func (m model) setBand(band, gain int) (model, tea.Cmd) {
	gains := m.eqGains
	gains[band] = clampEQGain(gain)
	m.eqSel, m.eqCustom = band, gains
	return m.useEQ(gains)
}

func (m model) openEQList() model {
	sel := 0
	for i, p := range m.eqChoices() {
		if i > 0 && p.gains == m.eqGains && !m.eqAuto {
			sel = i
		}
	}
	m.eqPick = &sel
	return m
}

func (m model) updateEQList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	sel, n := *m.eqPick, len(m.eqChoices())
	switch m.keys.inEQ(msg.String()) {
	case "ctrl+c":
		return m.quit()
	case "esc", "P", "q":
		m.eqPick = nil
	case "up", "k":
		sel = max(0, sel-1)
		m.eqPick = &sel
	case "down", "j":
		sel = min(n-1, sel+1)
		m.eqPick = &sel
	case "enter":
		m.eqPick = nil
		return m.choose(sel)
	}
	return m, nil
}

const eqListWidth = 20

func (m model) eqList() string {
	lines := []string{colored(fgFaint, true, " PRESETS")}
	for i, p := range m.eqChoices() {
		line := colored(fgDim, false, "   "+p.name)
		if i == *m.eqPick {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(colored(accentHi, false, " ▸ ")+colored(fgBright, false, p.name), eqListWidth))
		}
		lines = append(lines, line)
	}
	for i := range lines {
		lines[i] = pad(lines[i], eqListWidth)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// The largest the equalizer's popup gets, inside its border.
const (
	eqMaxWidth  = 72
	eqMaxHeight = 18
)

func (m model) eqSize() (w, h int) { return min(m.w-4, eqMaxWidth), min(m.h-4, eqMaxHeight) }

// eqBox is the equalizer, popped up over whichever screen is shown.
func (m model) eqBox() string {
	w, h := m.eqSize()
	return panel(eqTitle(m.eqGains, m.eqSel, m.eqOff, m.eqAuto), eqPanel(w, h, m.eqGains, m.eqSel), w, h, true, accent)
}

func (m model) eqListOrigin() (x, y int) { return dialogOrigin(m.w, m.h, m.eqList()) }

// eqListMouse chooses the preset clicked; a click elsewhere closes the list.
func (m model) eqListMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	sel, n := *m.eqPick, len(m.eqChoices())
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		sel = max(0, sel-1)
		m.eqPick = &sel
	case tea.MouseButtonWheelDown:
		sel = min(n-1, sel+1)
		m.eqPick = &sel
	case tea.MouseButtonLeft:
		x, y := m.eqListOrigin()
		m.eqPick = nil
		// below the border and the heading
		if row := msg.Y - y - 2; msg.X > x && msg.X <= x+eqListWidth && row >= 0 && row < n {
			return m.choose(row)
		}
	}
	return m, nil
}

// eqMouse is the pointer while the equalizer is up: a click in the bars sets a
// band, on its label chooses it, and the wheel moves it. A click outside closes.
func (m model) eqMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	box := m.eqBox()
	left, top := dialogOrigin(m.w, m.h, box)
	if msg.X < left || msg.X >= left+lipgloss.Width(box) || msg.Y < top || msg.Y >= top+lipgloss.Height(box) {
		if msg.Button == tea.MouseButtonLeft {
			m.eqOpen = false
		}
		return m, nil
	}
	w, h := m.eqSize()
	colW, barRows, _ := eqShape(w, h)
	// inside the border, after the leading space; below the border and title
	x, row := msg.X-left-2, msg.Y-top-2
	band := x / (colW + 1)
	if x < 0 || band >= len(eqFreqs) || row < 0 {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.setBand(band, m.eqGains[band]+1)
	case tea.MouseButtonWheelDown:
		return m.setBand(band, m.eqGains[band]-1)
	case tea.MouseButtonLeft:
		if row >= barRows {
			m.eqSel = band
			return m, nil
		}
		z := barRows / 2
		ref, span := barRows-z-1, z
		if row < ref {
			span = ref
		}
		if span == 0 {
			return m, nil
		}
		return m.setBand(band, int(math.Round(float64(ref-row)*12/float64(span))))
	}
	return m, nil
}
