package main

// Music videos, with [ui] video = true. They play in the browser's window, so
// there is nothing of the picture to draw here.

import (
	"os"
	"slices"

	"github.com/YU08142010/applemusic-tui/engine"
	tea "github.com/charmbracelet/bubbletea"
)

const videoKind = "video"

// videosWanted is [ui] video, where there is a screen for the window they need:
// over SSH or on a bare terminal there is none, and the player runs without.
func videosWanted(cfg map[string]string) bool {
	return configBool(cfg, "ui.video", false) && haveDisplay()
}

func haveDisplay() bool { return os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != "" }

// withoutVideos is a list without its videos, which a queue of songs cannot
// hold, and where the entry at i has moved to.
func withoutVideos(list []libEntry, i int) ([]libEntry, int) {
	out := make([]libEntry, 0, len(list))
	at := 0
	for n, e := range list {
		if n == i {
			at = len(out)
		}
		if e.Kind != videoKind {
			out = append(out, e)
		}
	}
	return out, min(at, max(0, len(out)-1))
}

// playVideo replaces the queue with one video.
func (m model) playVideo(t engine.Track) (tea.Model, tea.Cmd) {
	if m.audioInitializing() {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	return m.replaceQueue(func(m model) (tea.Model, tea.Cmd) {
		eng := m.eng
		m.loading, m.loadSnap, m.loadStart = t.Title, snap(m.st), m.t
		m.loadHideQueue = true // the whole queue is being replaced
		m.source = ""
		m.beginAudioInitialization()
		return m, doCmd(func() error { return eng.Play(videoKind, t.ID) })
	})
}

// videoRoom is the part of the terminal amtui cannot give to a video, across
// and down: what keeps the layout on screen, else the least amtui runs in.
func (m model) videoRoom() (width, height float64) {
	if m.w <= 0 || m.h <= 0 {
		return 1, 1
	}
	fits := func(w, h int) bool {
		try := m
		try.w, try.h = w, h
		return !try.tooSmall()
	}
	if m.tile != nil && !m.lib.open && !m.tooSmall() && m.layout().tiled {
		plain := fits
		fits = func(w, h int) bool {
			try := m
			try.w, try.h = w, h
			return plain(w, h) && try.layout().tiled
		}
	}
	least := func(limit int, ok func(int) bool) int {
		for n := 1; n < limit; n++ {
			if ok(n) {
				return n
			}
		}
		return limit
	}
	w := least(m.w, func(n int) bool { return fits(n, m.h) })
	h := least(m.h, func(n int) bool { return fits(m.w, n) })
	return float64(w) / float64(m.w), float64(h) / float64(m.h)
}

// shownHistory is what was searched for and may be shown.
func (m model) shownHistory() []engine.Track {
	if m.videos {
		return m.history
	}
	return slices.DeleteFunc(slices.Clone(m.history), func(t engine.Track) bool { return t.Kind == videoKind })
}
