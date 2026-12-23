package main

// The whole of an artist's biography, popped up from MORE on their page.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// moreRow is MORE, above the top songs: as the selection and as the entry of
// its line.
const moreRow = -2

const moreLabel = "[ MORE ]"

// bioWrapped is the biography as the page wraps it in w columns.
func bioWrapped(bio string, w int) []string {
	return strings.Split(ansi.Wrap(strings.TrimSpace(bio), max(1, w-6), ""), "\n")
}

// moreBio is whether the page has to cut the biography short.
func (m model) moreBio() bool {
	return m.artist != nil && len(bioWrapped(m.artist.page.Bio, m.layout().vw)) > artistBioLines
}

const bioMaxWidth = 72

// bioShape is the popup's text, its width, and how many lines of it show.
func (m model) bioShape() (lines []string, w, rows int) {
	w = max(10, min(m.w-8, bioMaxWidth))
	lines = strings.Split(ansi.Wrap(strings.TrimSpace(m.artist.page.Bio), w-2, ""), "\n")
	return lines, w, max(1, min(len(lines), m.h-8))
}

func (m model) bioBox() string {
	text, w, rows := m.bioShape()
	start := max(0, min(m.bioScroll, len(text)-rows))
	mark := func(shown bool, s string) string {
		if !shown {
			s = ""
		}
		return pad(strings.Repeat(" ", max(0, w-2))+colored(accentHi, false, s), w)
	}
	out := []string{
		pad(" "+colored(accentHi, true, ansi.Truncate(m.artist.page.Name, w-2, "…")), w),
		mark(start > 0, "▲"),
	}
	for _, line := range text[start : start+rows] {
		out = append(out, pad(" "+colored(fgDim, false, strings.TrimSpace(line)), w))
	}
	out = append(out, mark(start+rows < len(text), "▼"))
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).
		Render(strings.Join(out, "\n"))
}

func (m model) scrollBio(step int) model {
	text, _, rows := m.bioShape()
	m.bioScroll = max(0, min(m.bioScroll+step, len(text)-rows))
	return m
}

func (m model) bioMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.scrollBio(-1), nil
	case tea.MouseButtonWheelDown:
		return m.scrollBio(1), nil
	case tea.MouseButtonLeft:
		box := m.bioBox()
		left, top := dialogOrigin(m.w, m.h, box)
		if msg.X < left || msg.X >= left+lipgloss.Width(box) || msg.Y < top || msg.Y >= top+lipgloss.Height(box) {
			m.bioOpen = false
		}
	}
	return m, nil
}
