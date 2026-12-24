package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestALongBiographyCanBeReadToItsEnd(t *testing.T) {
	m, _ := panelModel(t, 100, 30, "artist")
	m.panelData()
	m = fetched(t, m)
	s := m.pn.slot("artist")
	s.artist.Name, s.artist.Bio = "米津玄師", strings.Repeat("長い紹介文です。", 200)+"\nThe end."
	r := m.shownPanels()["artist"]
	body := func() string { return ansi.Strip(m.panelBody("artist", r.w-2, r.h-2)) }

	if !panelKinds["artist"].keys {
		t.Fatal("Tab does not reach the artist panel")
	}
	if got := body(); !strings.Contains(got, "米津玄師") || strings.Contains(got, "…") || strings.Contains(got, "The end.") {
		t.Fatalf("at the top:\n%s", got)
	}
	m.focus, m.panelAt = focusPanel, "artist"
	for range 300 {
		m, _ = keys(t, m, "down")
	}
	if got := body(); !strings.Contains(got, "The end.") {
		t.Fatalf("at the end:\n%s", got)
	}

	// another song, perhaps of another artist, starts at the top
	m.st.Now.ID = "9"
	m = fetched(t, m)
	if got := m.pn.slot("artist").sel; got != 0 {
		t.Errorf("stayed scrolled at %d", got)
	}
}
