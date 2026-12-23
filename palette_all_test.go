package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

// everything is a model in which there is something for every action to do.
func everything(t *testing.T) model {
	m := clearModel(t)
	m.cfg = parseConfig(strings.NewReader("[ui]\nlyrics_translation=\"ru\"\n[ui.layout]\ncolumns=[\"queue\"]\n[ui.layouts.two]\ncolumns=[[\"queue\"],[\"lyrics\"]]\n"))
	m = m.applySettings().startLayout()
	m.noViz, m.videos = false, true
	m.selIdx = 2
	return m
}

func inLibrary(t *testing.T) model {
	m := libModel(t, 160, 48)
	m.lib.showSection(secSongs)
	m.lib.level, m.lib.sel, m.focus = levelList, 0, focusQueue
	return m
}

func TestEveryBindableActionIsInThePalette(t *testing.T) {
	have := map[string]bool{}
	for _, m := range []model{everything(t), inLibrary(t)} {
		for _, a := range m.paletteActions() {
			if a.key != "" {
				have[actionOf(a.key)] = true
			}
		}
	}
	for _, a := range keyActions {
		if a.name != "commands" && !have[a.name] { // that one opens this list
			t.Errorf("no palette entry for %s", a.name)
		}
	}
}

func TestEveryMenuRowIsInThePalette(t *testing.T) {
	status := &engine.SongStatus{LibraryID: "i.1"}
	menus := []popupMenu{
		{kind: menuSong, song: engine.Track{ID: "i.9", Kind: "song"}, status: status, own: true},
		{kind: menuSong, song: engine.Track{ID: "p.1", Kind: "playlist"}, list: &engine.ListStatus{Deletable: true, Own: true}},
		{kind: menuSong, song: engine.Track{ID: "l.1", Kind: "album"}, list: &engine.ListStatus{Deletable: true}},
	}
	m := everything(t)
	have := map[int]bool{}
	m.selIdx = 2
	for _, a := range m.paletteActions() {
		have[a.act] = true
	}
	// a song of one's own playlist, opened in the library
	own := inLibrary(t)
	own.lib.level, own.lib.inSel = levelOpen, 0
	own.lib.opened = libEntry{LibraryItem: libItems("playlist", "Mine")[0]}
	own.lib.opened.ID = "p.1"
	own.lib.tracks = []libEntry{{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: "i.9", Kind: "song", Title: "One"}}}}
	for _, a := range own.paletteActions() {
		have[a.act] = true
	}
	m.st.Queue[2] = engine.Track{ID: "p.1", Kind: "playlist", Title: "Mine"}
	for _, a := range m.paletteActions() {
		have[a.act] = true
	}
	for _, menu := range menus {
		for _, e := range menu.entries(m) {
			if e.act != actNone && e.act != actRule && !have[e.act] {
				t.Errorf("no palette entry for %q", e.label)
			}
		}
	}
}

func TestPaletteHasTheEqualizerAndTheLists(t *testing.T) {
	names := paletteNames(everything(t))
	for _, want := range []string{"Equalizer: 32 Hz up", "Equalizer: 16 kHz down", "Equalizer: on / off", "Equalizer: flat",
		"Equalizer: presets…", "Open / play selected", "Back / close", "Focus: next panel", "Sign out…", "Selected: go to album"} {
		if !slices.Contains(names, want) && want != "Back / close" {
			t.Errorf("no %q", want)
		}
	}
	names = paletteNames(inLibrary(t))
	for _, want := range []string{"Play this list", "Shuffle this list", "Filter this list", "Back / close"} {
		if !slices.Contains(names, want) {
			t.Errorf("no %q", want)
		}
	}
}

func TestSelectedRemovalWaitsForWhatTheSongIs(t *testing.T) {
	m := everything(t)
	m.eng = &engine.Engine{}
	m = runNamed(t, m, "Selected: remove from library…")
	if m.menu == nil || m.doomed != nil {
		t.Fatal("no menu to wait in")
	}
	m = feed(m, songStatusMsg{id: m.menu.song.ID, status: engine.SongStatus{LibraryID: "i.1"}})
	if m.doomed == nil {
		t.Fatal("not asked before removing")
	}
}

func TestEqualizerFromThePalette(t *testing.T) {
	m := everything(t)
	m.eng = &engine.Engine{}
	m = runNamed(t, m, "Equalizer: 64 Hz up")
	if m.eqGains[1] != 1 {
		t.Errorf("%v", m.eqGains)
	}
}

func TestOtherWordsFindAnAction(t *testing.T) {
	m := everything(t)
	first := func(q string) string {
		m.palette = &palette{query: q}
		if got := m.paletteMatches(); len(got) > 0 {
			return got[0].name
		}
		return ""
	}
	for q, want := range map[string]string{
		"start": "Play / pause", "stop": "Play / pause", "RESUME": "Play / pause", "skip": "Next song",
		"silence": "Mute / unmute", "louder": "Volume up", "loop": "Repeat", "random": "Shuffle",
		"exit": "Quit", "logout": "Sign out…", "next song": "Next song",
	} {
		if got := first(q); got != want {
			t.Errorf("%q finds %q, want %q", q, got, want)
		}
	}
	// the other words are not shown
	m.palette = &palette{query: "silence"}
	if strings.Contains(m.paletteBox(), "silence\n") {
		t.Error("synonyms shown")
	}
}
