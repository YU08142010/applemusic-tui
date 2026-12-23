package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// The transport highlights volume only while it has the focus.
func TestVolumeHighlightFollowsPlayerOnly(t *testing.T) {
	// Styles are no-ops without a color profile, which would make every focus
	// render identically.
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.TrueColor)

	volSegs := (demoState().Volume + 9) / 17
	lit := lipgloss.NewStyle().Foreground(accentHi).
		Render(strings.Repeat("▮", volSegs) + strings.Repeat("▯", 6-volSegs))

	for focus, want := range map[int]bool{focusQueue: false, focusPlayer: true} {
		m := model{w: 120, h: 35, phase: phaseReady, st: demoState(), focus: focus}
		if got := strings.Contains(m.transportPanel(m.w-2), lit); got != want {
			t.Errorf("focus %d: volume highlighted = %v, want %v", focus, got, want)
		}
	}
}
