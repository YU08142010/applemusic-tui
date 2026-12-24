package main

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// smooth_progress = false draws the bar in whole cells, also after a reload.
func TestSmoothProgressSwitch(t *testing.T) {
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(was)

	var m model
	m.cfg = map[string]string{}
	m = m.applySettings()
	if m.progressBar(10, 3.5) == m.progressBar(10, 3) {
		t.Error("by default the cell at the playhead should fade in")
	}
	m.cfg = map[string]string{"ui.smooth_progress": "false"}
	m = m.applySettings()
	if m.progressBar(10, 3.5) != m.progressBar(10, 3) {
		t.Error("switched off, the bar should move by whole cells")
	}
	if _, ok := configKeys["ui.smooth_progress"]; !ok {
		t.Error("the settings check does not know ui.smooth_progress")
	}
}
