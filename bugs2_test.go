package main

import (
	"errors"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/sysvolume"
)

// A cover is kilobytes: it is not sent again while nothing under it changed.
func TestACoverIsNotResentWhileOnlyItsNeighboursChange(t *testing.T) {
	g := &graphics{cellW: 10, cellH: 20}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	sent, frames := 0, 90
	var last string
	for i := range frames {
		g.reset()
		cover := g.place(img, 6, 1)
		last = g.paint("|" + cover[0] + "|" + strings.Repeat("#", i%7+1))
		sent += strings.Count(last, "\x1bP")
		if i == 0 && sent != 1 {
			t.Fatalf("not drawn at first: %d", sent)
		}
	}
	if sent > frames/4 {
		t.Errorf("sent %d times in %d frames", sent, frames)
	}
	// what something else drew over is drawn again
	g.reset()
	g.place(img, 6, 1)
	g.paint("|popup!|")
	g.reset()
	cover := g.place(img, 6, 1)
	if got := g.paint("|" + cover[0] + "|#"); !strings.Contains(got, "\x1bP") {
		t.Errorf("not drawn again: %q", got)
	}
	if strings.Contains(last, "|      |") {
		t.Errorf("spaces would wipe the picture: %q", last)
	}
}

func syncedModel(at ...time.Duration) model {
	m := model{w: 120, h: 40, phase: phaseReady, marq: &marquee{}, viz: &vizState{}, cursor: &cursor{}}
	m.ly.Synced = true
	for i, a := range at {
		m.ly.Lines = append(m.ly.Lines, lyrics.Line{At: a, Text: "line " + string(rune('a'+i))})
	}
	m.st.Dur = time.Hour
	m.st.Now = engine.Track{ID: "1", Kind: "song", Title: "s"}
	return m
}

func TestSeekingToALineAllowsForTheTimingOffset(t *testing.T) {
	for offset, want := range map[time.Duration]time.Duration{2 * time.Second: 8 * time.Second, -2 * time.Second: 12 * time.Second} {
		m := syncedModel(0, 10*time.Second, 11*time.Second)
		m.lyOffset = offset
		next, _ := m.seekLyric(1)
		if got := next.(model).seekPos; got != want {
			t.Errorf("offset %v: seeks to %v, want %v", offset, got, want)
		}
	}
}

func TestTheHelpFitsTheSmallestScreen(t *testing.T) {
	m := model{w: 70, h: 22, videos: true, cfg: map[string]string{"ui.lyrics_translation": "ja"}}
	got := m.helpView()
	lines := strings.Split(got, "\n")
	if len(lines) != 22 || !strings.Contains(got, borderStyle.TopLeft) || !strings.Contains(got, borderStyle.BottomLeft) {
		t.Errorf("%d lines:\n%s", len(lines), ansi.Strip(got))
	}
	for _, l := range lines {
		if width(l) > 70 {
			t.Errorf("too wide: %q", ansi.Strip(l))
		}
	}
}

func TestLettingGoOfTheButtonDoesNotEndTheScreensaver(t *testing.T) {
	m := model{w: 120, h: 40, phase: phaseReady, saver: true, t: 100, idleAt: 1}
	next, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
	if got := next.(model); !got.saver || got.idleAt != 1 {
		t.Errorf("saver %v, idle since %v", got.saver, got.idleAt)
	}
}

func TestNothingOpensUnseenInATooSmallTerminal(t *testing.T) {
	m := model{w: 40, h: 10, phase: phaseReady, marq: &marquee{}, viz: &vizState{}, cursor: &cursor{}}
	for _, key := range []string{":"} {
		got := hit(t, m, key)
		if got.palette != nil {
			t.Errorf("%q opened something", key)
		}
	}
}

func TestAListOfOutputsDoesNotOpenOverAnotherBox(t *testing.T) {
	m := model{searchOpen: true}
	m.gotOutputs(outputsMsg{list: nil})
	m.gotOutputs(outputsMsg{list: testOutputs()})
	if m.outputs != nil {
		t.Error("opened over the search")
	}
}

func TestNextLayoutInThePaletteWorksFromTheLibrary(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "clock")
	m.layouts = []namedLayout{{name: standardLayout, spec: m.tile}, {name: "two", spec: m.tile}}
	m.lib.open = true
	m.palette = &palette{query: "next layout"}
	next, _ := m.runPalette(0)
	if got := next.(model); got.lib.open || got.layoutName() != "two" {
		t.Errorf("library %v, layout %s", got.lib.open, got.layoutName())
	}
}

func TestTheHintsAreThePanelsOwnKeys(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "equalizer", "credits", "shuffle_pick")
	m.focus = focusPanel
	for name, no := range map[string]string{"equalizer": "m menu", "credits": "↵ play", "shuffle_pick": "select"} {
		m.panelAt = name
		if got := ansi.Strip(m.transportPanel(200)); strings.Contains(got, no) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestNoHiddenRowIsPlayedFromAPanelDuringAStation(t *testing.T) {
	m, src := panelModel(t, 200, 40, "queue", "discography", "album")
	m = fetched(t, m)
	m.st.Live = true
	for _, name := range []string{"discography", "album"} {
		m.focus, m.panelAt = focusPanel, name
		if tr, ok := m.panelTrack(); ok {
			t.Errorf("%s: %q can be chosen", name, tr.Title)
		}
		*src.calls = nil
		next, cmd := m.activate(name, 0)
		if cmd != nil || next.(model).loading != "" {
			t.Errorf("%s: something is opened", name)
		}
	}
}

func TestNothingOfASongIsAskedAboutAVideo(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "credits")
	m.st.Now.Kind = videoKind
	for _, name := range []string{"info", "artist", "album", "credits", "editorial", "discography", "key_tempo"} {
		if key := m.panelWants(name); key != "" {
			t.Errorf("%s asks about %q", name, key)
		}
	}
	if got := ansi.Strip(body(m, "credits", 40, 10)); !strings.Contains(got, "music video") {
		t.Errorf("%s", got)
	}
}

func TestALongLyricLineWraps(t *testing.T) {
	m := syncedModel(time.Second)
	for _, text := range []string{
		"one two three four five six seven eight nine ten eleven twelve",
		"一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十",
	} {
		m.ly.Lines[0].Text = text
		m.st.Pos = 2 * time.Second
		got := strings.ReplaceAll(ansi.Strip(m.lyricsText(24, 10)), " ", "")
		if want := strings.ReplaceAll(text, " ", ""); !strings.Contains(strings.ReplaceAll(got, "\n", ""), want) {
			t.Errorf("cut off:\n%s", got)
		}
		for _, l := range strings.Split(m.lyricsText(24, 10), "\n") {
			if width(l) != 24 {
				t.Errorf("width %d: %q", width(l), ansi.Strip(l))
			}
		}
	}
}

func TestHalfBlockCoversAreDrawnOnce(t *testing.T) {
	m := model{}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	m.cover(img, 40, 20)
	if n := testing.AllocsPerRun(20, func() { m.cover(img, 40, 20) }); n > 10 {
		t.Errorf("%v allocations for a cover already drawn", n)
	}
}

func TestChangingLayoutDoesNotReadTheLibraryAgainAtOnce(t *testing.T) {
	m, src := panelModel(t, 200, 40, "queue", "favorites", "shuffle_pick")
	m = fetched(t, m)
	m.layouts = []namedLayout{{name: standardLayout, spec: m.tile}, {name: "two", spec: m.tile}}
	*src.calls = nil
	m, _ = m.showLayout(len(m.layouts) - 1)
	m = fetched(t, m)
	if len(*src.calls) != 0 {
		t.Errorf("read again: %v", *src.calls)
	}
}

// After a change to the library the panels read it again, and keep their place.
func TestAReadAgainKeepsThePickAndTheCursor(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "shuffle_pick")
	m = fetched(t, m)
	for range 20 {
		s := m.panelData().slot("shuffle_pick")
		picked := s.items[s.sel].ID
		m.readLibraryAgain()
		m = fetched(t, m)
		s = m.panelData().slot("shuffle_pick")
		if got := s.items[s.sel].ID; got != picked {
			t.Fatalf("pick went from %s to %s", picked, got)
		}
	}
}

func TestAVideoOnlyListSaysWhyNothingPlays(t *testing.T) {
	m := libraryOpen(secPlaylists)
	list := rows("1")
	list[0].Kind = videoKind
	off := false
	next, _ := m.playSongs(list, 0, "x", "x", &off)
	if next.(model).note == "" {
		t.Error("nothing is said")
	}
}

func TestAShortSeekStillArrivesWhenTheAnswerIsLate(t *testing.T) {
	m := syncedModel()
	m.st.Playing, m.st.Pos = true, 30*time.Second
	m, _ = m.seek(29 * time.Second)
	m.t += 2
	m.st.Pos = 31 * time.Second
	st := m.st
	st.Pos, st.At = 31*time.Second, time.Time{}
	next, _ := m.Update(stateMsg{st: st})
	if next.(model).seeking {
		t.Error("the player's answer is not taken")
	}
}

func TestNoDisplayMeansNoVideos(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	m := model{cfg: map[string]string{"ui.video": "true", "browser.headless": "true"}, statusCh: make(chan string, 1)}
	m = m.applyUI()
	if m.videos {
		t.Error("videos without a screen")
	}
	var headless bool
	defer func(f func(bool, bool, string, string, func(string), engine.Asker) (*engine.Engine, error), v bool) {
		engineConnect, engine.Video = f, v
	}(engineConnect, engine.Video)
	engineConnect = func(_, h bool, _, _ string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
		headless = h
		return nil, errors.New("stop here")
	}
	m.connectCmd()()
	if !headless || engine.Video {
		t.Errorf("headless %v, video %v", headless, engine.Video)
	}
}

func testOutputs() []sysvolume.Output {
	return []sysvolume.Output{{Name: "a", Label: "A", Current: true}, {Name: "b", Label: "B"}}
}

func TestTheOutputListCanGiveBackTheDefault(t *testing.T) {
	m := model{w: 120, h: 40}
	m.gotOutputs(outputsMsg{list: testOutputs()})
	if m.outputs == nil || m.outputs.list[0].Name != "" || m.outputs.list[0].Label != "Default" || m.outputs.sel != 1 {
		t.Errorf("%+v", m.outputs)
	}
}

func TestTheLastEqualizerChangeIsTheOneThatStays(t *testing.T) {
	var heard [][10]int
	set := func(g [10]int) error { heard = append(heard, g); return nil }
	first, second := sendEQ(set, [10]int{1}), sendEQ(set, [10]int{2})
	second()
	first() // runs late
	if heard[len(heard)-1] != ([10]int{2}) {
		t.Errorf("%v", heard)
	}
}

// Signing out closes the old browser in the background: quitting waits for it,
// or the sign-out may not reach the disk.
func TestQuittingWaitsForTheBrowserBeingClosed(t *testing.T) {
	gone := make(chan struct{})
	m := model{closing: gone}
	done := make(chan struct{})
	go func() { m.shutdown(); close(done) }()
	select {
	case <-done:
		t.Fatal("did not wait")
	case <-time.After(100 * time.Millisecond):
	}
	close(gone)
	<-done
}

// The first signal ends amtui; a second one, if that hangs, kills it.
func TestASecondSignalIsNotSwallowed(t *testing.T) {
	signals := make(chan os.Signal, 1)
	signals <- os.Interrupt
	var order []string
	endOnSignal(signals, func() { order = append(order, "stop") }, func() { order = append(order, "send") })
	if strings.Join(order, " ") != "stop send" {
		t.Errorf("%v", order)
	}
}

// The renderer erases to the end of a line it measures as short of the screen,
// which would take the last column with it.
func TestALineSteppingOverACoverStillMeasuresWhole(t *testing.T) {
	g := &graphics{cellW: 10, cellH: 20}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range coverHold + 3 {
		g.reset()
		a, b := g.place(img, 6, 1), g.place(img, 4, 1)
		c := g.place(img, 4, 1)
		lines := []string{"|" + a[0] + "| text |", b[0] + " " + c[0] + "|"}
		for n, got := range strings.Split(g.paint(strings.Join(lines, "\n")), "\n") {
			if ansi.StringWidth(got) != ansi.StringWidth(lines[n]) {
				t.Fatalf("frame %d: %d cells of %d", i, ansi.StringWidth(got), ansi.StringWidth(lines[n]))
			}
			if i >= coverHold && strings.Contains(got, "\x1bP") {
				t.Fatalf("frame %d still draws", i)
			}
		}
	}
}
