package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// uiModel is a ready player with the config applied; the settings that are
// global are put back afterwards.
func uiModel(t *testing.T, w, h int, toml string) model {
	t.Helper()
	t.Cleanup(func() { model{}.applySettings() })
	m := withConfig(mouseModel(w, h, 3), toml)
	m.eng, m.marq = &engine.Engine{}, &marquee{}
	m.st.Now = engine.Track{ID: "1", Title: "Now", Artist: "A"}
	return m
}

func uiScreen(m model) string { return ansi.Strip(m.view()) }

func uiUpdate(t *testing.T, m model, msg any) model {
	t.Helper()
	next, _ := m.Update(msg)
	return next.(model)
}

func TestHidingPanels(t *testing.T) {
	for _, size := range [][2]int{{70, 22}, {200, 54}} {
		for toml, want := range map[string]struct{ queue, viz, lyrics bool }{
			"":                                {true, true, true},
			"[ui]\nshow_queue = false\n":      {false, true, true},
			"[ui]\nshow_lyrics = false\n":     {true, true, false},
			"[visualizer]\nenabled = false\n": {true, false, true},
			"[ui]\nshow_lyrics = false\n[visualizer]\nenabled = false\n":                     {true, false, false},
			"[ui]\nshow_queue = false\nshow_lyrics = false\n[visualizer]\nenabled = false\n": {true, false, false},
			"[ui]\nshow_queue = false\nshow_lyrics = false\n":                                {false, true, false},
		} {
			m := uiModel(t, size[0], size[1], toml)
			out := uiScreen(m)
			got := struct{ queue, viz, lyrics bool }{strings.Contains(out, "QUEUE"),
				strings.Contains(out, m.visualizerTitle()), strings.Contains(out, "LYRICS")}
			if got != want {
				t.Errorf("%v %q: %+v\n%s", size, toml, got, out)
			}
			lines := strings.Split(out, "\n")
			if len(lines) != size[1] {
				t.Errorf("%v %q: %d rows", size, toml, len(lines))
			}
			for _, l := range lines {
				if width(l) != size[0] {
					t.Errorf("%v %q: row %d wide: %q", size, toml, width(l), l)
					break
				}
			}
		}
	}
}

func TestHiddenQueueKeysGoToThePlayer(t *testing.T) {
	m := uiModel(t, 120, 30, "[ui]\nshow_queue = false\n")
	m = uiUpdate(t, m, favoritesMsg{})
	if m.focus != focusPlayer {
		t.Fatal("focus stayed on the hidden queue")
	}
	press := func(msg tea.KeyMsg) { m = uiUpdate(t, m, msg) }
	for _, want := range []int{focusLyrics, focusPlayer} {
		if press(tea.KeyMsg{Type: tea.KeyTab}); m.focus != want {
			t.Errorf("tab: focus %d, want %d", m.focus, want)
		}
	}
	tab := func(n string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(n)} }
	if press(tab("2")); m.focus != focusQueue {
		t.Error("the library keeps its panels")
	}
	if press(tab("1")); m.focus != focusPlayer {
		t.Error("back on the player the queue is still hidden")
	}
}

func TestQueueWidth(t *testing.T) {
	for toml, want := range map[string]int{"": 42, "[ui]\nqueue_width = 30\n": 30, "[ui]\nqueue_width = 90\n": 42} {
		if got := uiModel(t, 100, 30, toml).layout().leftW; got != want {
			t.Errorf("%q: %d", toml, got)
		}
	}
}

func TestBorders(t *testing.T) {
	for name, corner := range map[string]string{"rounded": "╭", "square": "┌", "double": "╔", "none": ""} {
		m := uiModel(t, 100, 30, "[ui]\nborder = \""+name+"\"\n")
		out := uiScreen(m)
		m.helpOpen = true
		for _, s := range []string{out, uiScreen(m)} {
			if corner != "" && !strings.Contains(s, corner) {
				t.Errorf("%s: no %s\n%s", name, corner, s)
			}
			if name != "rounded" && strings.Contains(s, "╭") {
				t.Errorf("%s: still rounded\n%s", name, s)
			}
		}
		if got := len(strings.Split(out, "\n")); got != 30 {
			t.Errorf("%s: %d rows", name, got)
		}
	}
}

func TestRemainingTime(t *testing.T) {
	m := uiModel(t, 100, 30, "[ui]\ntime = \"remaining\"\n")
	if out := uiScreen(m); !strings.Contains(out, "-3:00") {
		t.Error(out)
	}
	m.st.Live = true
	if out := uiScreen(m); !strings.Contains(out, "LIVE") {
		t.Error(out)
	}
}

func TestHidingHints(t *testing.T) {
	if out := uiScreen(uiModel(t, 200, 40, "")); !strings.Contains(out, "? keys") {
		t.Fatal(out)
	}
	m := uiModel(t, 200, 40, "[ui]\nshow_hints = false\n")
	if out := uiScreen(m); strings.Contains(out, "? keys") {
		t.Error(out)
	}
	m.note = "a note"
	if out := uiScreen(m); !strings.Contains(out, "a note") {
		t.Error("notes still show")
	}
}

func TestLibrarySectionsAndOrder(t *testing.T) {
	m := uiModel(t, 120, 30, "[ui]\nlibrary = [\"Radio\", \"albums\", \"Songs\"]\n")
	m, _ = typeKeys(t, m, "2")
	menu := ansi.Strip(m.menuPanel(40, 20))
	if strings.Contains(menu, "Playlists") || strings.Contains(menu, "Charts") ||
		!(strings.Index(menu, "Radio") < strings.Index(menu, "Albums") && strings.Index(menu, "Albums") < strings.Index(menu, "Songs")) {
		t.Fatal(menu)
	}
	if m.lib.sec != secRadio {
		t.Fatal("the first listed section is where it starts")
	}
	for _, want := range []int{secAlbums, secSongs, secSongs} {
		if m, _ = typeKeys(t, m, "j"); m.lib.sec != want {
			t.Fatalf("down: %d, want %d", m.lib.sec, want)
		}
	}
	lay := m.layout()
	if m = click(m, 3, lay.queueTop()+1); m.lib.sec != secAlbums {
		t.Errorf("click: %d", m.lib.sec)
	}
}

func TestStartSection(t *testing.T) {
	for toml, want := range map[string]int{
		"": secPlaylists, "[ui]\nstart_section = \"Albums\"\n": secAlbums,
		"[ui]\nstart_section = \"made for you\"\n":                       secMade,
		"[ui]\nlibrary = \"Songs, Radio\"\nstart_section = \"Albums\"\n": secSongs,
		"[ui]\nlibrary = \"Songs, Radio\"\nstart_section = \"Radio\"\n":  secRadio,
	} {
		if got := uiModel(t, 120, 30, toml).lib.sec; got != want {
			t.Errorf("%q: %d", toml, got)
		}
	}
}

func TestScrollSpeed(t *testing.T) {
	long := strings.Repeat("abcdefghij ", 30)
	at := func(toml string) string {
		m := uiModel(t, 80, 24, toml)
		view := func(s float64) string {
			m.t = s
			a, _, b, _ := m.rowName("x", "1", true, long, "", "", 20)
			return a + b
		}
		view(0)
		return view(marqueePause + 2)
	}
	slow, normal, fast := at("[ui]\nscroll_speed = \"slow\"\n"), at(""), at("[ui]\nscroll_speed = \"fast\"\n")
	if slow == normal || normal == fast || slow == fast {
		t.Errorf("%q %q %q", slow, normal, fast)
	}
}

func TestVolumeStep(t *testing.T) {
	for toml, want := range map[string]int{"": 55, "[ui]\nvolume_step = 10\n": 60, "[ui]\nvolume_step = 0\n": 55} {
		m := uiModel(t, 120, 30, toml)
		m.focus, m.st.Volume = focusPlayer, 50
		if m, _ = typeKeys(t, m, "up"); m.st.Volume != want {
			t.Errorf("%q: %d", toml, m.st.Volume)
		}
	}
}

func TestPlainExplicitMark(t *testing.T) {
	m := uiModel(t, 120, 30, "[ui]\nnerd_icons = false\n")
	m.st.Queue[1].Explicit = true
	if out := uiScreen(m); strings.Contains(out, explicitMark) || !strings.Contains(out, "Track01 E") {
		t.Error(out)
	}
}

func TestMouseCanBeOff(t *testing.T) {
	m := uiModel(t, 120, 30, "[ui]\nmouse = false\n")
	if len(m.programOptions()) != 1 {
		t.Error("the mouse is still captured")
	}
	if got := click(m, 3, m.layout().queueTop()+2); got.selIdx != 0 {
		t.Error("a click did something")
	}
	if len(uiModel(t, 120, 30, "").programOptions()) != 2 {
		t.Error("the mouse is on by default")
	}
}

func TestUIConfigMistakes(t *testing.T) {
	good := `[ui]
show_queue = false
show_lyrics = false
queue_width = 30
border = "double"
time = "remaining"
show_hints = false
library = ["Playlists", "Made for You"]
start_section = "Made for You"
scroll_speed = "fast"
volume_step = 2
nerd_icons = false
mouse = false
[visualizer]
enabled = false
`
	if got := configMistakes(strings.NewReader(good)); len(got) != 0 {
		t.Error(got)
	}
	bad := `[ui]
show_queue = no
queue_width = 90
border = "wavy"
time = "left"
library = ["Playlists", "Podcasts"]
start_section = "Home"
scroll_speed = "warp"
volume_step = 0
mouse = off
`
	if got := configMistakes(strings.NewReader(bad)); len(got) != 9 {
		t.Error(len(got), got)
	}
}
