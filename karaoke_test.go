package main

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/separator"
)

type karFake struct {
	mu    sync.Mutex
	inst  map[string]string
	calls []string
	find  error
	swap  error

	models   []string // what SetVocalModel was given
	modelErr error
	cutErr   error
}

func (f *karFake) SetVocalModel(model, js, wasm string) error {
	f.models = append(f.models, model+" "+js+" "+wasm)
	return f.modelErr
}

func (f *karFake) log(s string) { f.mu.Lock(); f.calls = append(f.calls, s); f.mu.Unlock() }
func (f *karFake) FindInstrumental(id string) (string, error) {
	f.log("find " + id)
	return f.inst[id], f.find
}
func (f *karFake) SwapSong(from, to string) error { f.log("swap " + from + " " + to); return f.swap }
func (f *karFake) SetVocalCut(a float64) error {
	f.log("cut " + strconv.FormatFloat(a, 'g', -1, 64))
	return f.cutErr
}
func (f *karFake) took() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := strings.Join(f.calls, ", ")
	f.calls = nil
	return s
}

// karSettle runs what a command leads to and feeds karaoke's answers back.
func karSettle(m model, cmd tea.Cmd) model {
	if cmd == nil {
		return m
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	select {
	case msg := <-got:
		switch msg := msg.(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				m = karSettle(m, c)
			}
		case karFoundMsg, karSwappedMsg, karCutMsg, karFilesMsg:
			next, c := m.Update(msg)
			m = karSettle(next.(model), c)
		}
	case <-time.After(100 * time.Millisecond): // the next poll
	}
	return m
}

func karModel(t *testing.T) (model, *karFake) {
	t.Helper()
	oldApple, oldLrc := appleTTML, lrclibLyrics
	appleTTML = func(lyricsSource, string) (string, error) { return "", nil }
	lrclibLyrics = noLyrics
	t.Cleanup(func() { appleTTML, lrclibLyrics = oldApple, oldLrc })
	m := featModel(t)
	f := &karFake{inst: map[string]string{}}
	m.kar.player = f
	m.kar.fetch = func(context.Context) (separator.Files, error) {
		return separator.Files{Model: "m", OrtJS: "j", OrtWasm: "w"}, nil
	}
	m.favWait = 1e12 // the stars are not this test's
	return m, f
}

// poll is the player saying that it plays the queue's song at.
func (f *karFake) poll(m model, at int, ids ...string) model {
	st := m.st
	st.Authed, st.Playing = true, true
	st.Queue = nil
	for _, id := range ids {
		id, stands, _ := strings.Cut(id, "@")
		tr := engine.Track{Stands: stands, ID: id, Title: "Song" + id, Artist: "A", Kind: "song", Duration: 3 * time.Minute}
		if strings.HasPrefix(id, "inst") {
			tr.Title += " (Instrumental)"
		}
		st.Queue = append(st.Queue, tr)
	}
	st.QueuePos, st.Now, st.Dur = at, st.Queue[at], 3*time.Minute
	next, cmd := m.Update(stateMsg{st: st})
	return karSettle(next.(model), cmd)
}

func karKey(t *testing.T, m model) model {
	t.Helper()
	m, cmd := typeKeys(t, m, "K")
	return karSettle(m, cmd)
}

func karWant(t *testing.T, f *karFake, m model, calls, label string) {
	t.Helper()
	if got := f.took(); got != calls {
		t.Fatalf("asked %q, want %q", got, calls)
	}
	v := screen(m)
	for _, l := range []string{"instrumental  ", "vocal cut  "} {
		if has := strings.Contains(v, l); has != (strings.TrimSpace(l) == label) {
			t.Fatalf("want the label %q:\n%s", label, v)
		}
	}
}

func TestKaraokeSwapsToTheInstrumentalAndBack(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m = karKey(t, m)
	if got := f.took(); got != "find 1, swap 1 inst1" {
		t.Fatalf("asked %q", got)
	}
	m = f.poll(m, 0, "1", "2") // an answer from before the swap
	m = f.poll(m, 0, "inst1@1", "2")
	karWant(t, f, m, "", "instrumental")
	if m.st.Now.ID != "1" || m.st.Now.Title != "Song1" || m.st.Queue[0].ID != "1" || m.lyFor != "1" {
		t.Fatalf("not counted as the original: %+v, lyrics for %s", m.st.Now, m.lyFor)
	}
	m = karKey(t, m)
	karWant(t, f, m, "swap inst1 1", "")
	m = f.poll(m, 0, "1", "2")
	karWant(t, f, m, "", "")
}

func TestKaraokeCutsTheVoiceWhereThereIsNoInstrumental(t *testing.T) {
	m, f := karModel(t)
	f.inst["2"] = "inst2"
	m = f.poll(m, 0, "1", "2")
	m = karKey(t, m)
	karWant(t, f, m, "find 1, cut 1", "vocal cut")
	// stays on for the next song, and never both
	m = f.poll(m, 1, "1", "2")
	if got := f.took(); got != "find 2, cut 0, swap 2 inst2" {
		t.Fatalf("asked %q", got)
	}
	m = f.poll(m, 1, "1", "inst2@2")
	m = f.poll(m, 0, "1", "inst2@2")
	karWant(t, f, m, "cut 1", "vocal cut")
	m = karKey(t, m)
	karWant(t, f, m, "cut 0", "")
}

func TestKaraokeOffRestoresAnInstrumentalMetLater(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1", "2")
	m = f.poll(m, 1, "inst1@1", "2")
	m = karKey(t, m)
	f.took()
	m = f.poll(m, 0, "inst1@1", "2")
	karWant(t, f, m, "swap inst1 1", "")
}

func TestKaraokeFallsBackOnErrors(t *testing.T) {
	for _, what := range []string{"find", "swap"} {
		m, f := karModel(t)
		f.inst["1"] = "inst1"
		if what == "find" {
			f.find = errors.New("no")
		} else {
			f.swap = errors.New("no")
		}
		m = f.poll(m, 0, "1")
		m = karKey(t, m)
		calls := map[string]string{"find": "find 1, cut 1", "swap": "find 1, swap 1 inst1, cut 1"}[what]
		karWant(t, f, m, calls, "vocal cut")
		m = f.poll(m, 0, "1")
		karWant(t, f, m, "", "vocal cut")
	}
}

func TestKaraokeIgnoresALateAnswer(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m, cmd := typeKeys(t, m, "K") // not answered yet
	m = f.poll(m, 1, "1", "2")
	f.took()
	m = karSettle(m, cmd) // the answer about song 1
	if got := f.took(); strings.Contains(got, "swap") {
		t.Fatalf("asked %q", got)
	}
}

func TestKaraokeLeavesVideosAlone(t *testing.T) {
	m, f := karModel(t)
	st := m.st
	st.Authed = true
	st.Now = engine.Track{ID: "v", Title: "Video", Kind: videoKind}
	st.Queue, st.QueuePos = []engine.Track{st.Now}, 0
	next, _ := m.Update(stateMsg{st: st})
	m = karKey(t, next.(model))
	karWant(t, f, m, "", "")
}

func TestKaraokeStrengthFollowsTheConfig(t *testing.T) {
	m, f := karModel(t)
	m.cfg = map[string]string{"playback.vocal_cut": "40"}
	m = f.poll(m, 0, "1")
	m = karKey(t, m)
	karWant(t, f, m, "find 1, cut 0.4", "vocal cut")
	m.cfg = map[string]string{"playback.vocal_cut": "70"}
	m = f.poll(m, 0, "1")
	karWant(t, f, m, "cut 0.7", "vocal cut")
}

func TestKaraokeQueueEditsNameWhatThePlayerHolds(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1", "2")
	m = f.poll(m, 1, "inst1@1", "2")
	if got := m.kar.engineID(0, "1"); got != "inst1" {
		t.Fatalf("the player holds %q", got)
	}
	if got := m.kar.engineID(1, "2"); got != "2" {
		t.Fatalf("the player holds %q", got)
	}
}

func TestKaraokeKeepsTheLyricsAndForgetsWithANewQueue(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m.ly, m.lyBusy = lyrics.Lyrics{Lines: []lyrics.Line{{At: -1, Text: "words"}}}, false
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1", "2")
	m = f.poll(m, 1, "inst1@1", "2")
	m = f.poll(m, 0, "inst1@1", "2")
	if len(m.ly.Lines) != 1 || m.ly.Lines[0].Text != "words" {
		t.Fatalf("the original's lyrics are gone: %+v", m.ly)
	}
	m = karKey(t, m)
	f.took()
	m = f.poll(m, 0, "3") // another queue
	m = f.poll(m, 0, "inst1")
	if m.st.Now.ID != "inst1" || slices.Contains(f.calls, "swap inst1 1") {
		t.Fatalf("a chosen instrumental is shown as %q", m.st.Now.ID)
	}
}

func TestKaraokeIsInThePaletteAndHelp(t *testing.T) {
	m, f := karModel(t)
	m = f.poll(m, 0, "1")
	m = runNamed(t, m, "Karaoke")
	if !m.kar.on || m.stateOf("Karaoke") != "on" || !knownCommand(nil, "karaoke") {
		t.Fatal("not turned on by name")
	}
}

func noLyrics(context.Context, string, string, time.Duration) (lyrics.Lyrics, error) {
	return lyrics.Lyrics{}, nil
}

// A skip or another choice gives a swap up, which is no failure.
func TestKaraokeAGivenUpSwapIsNoError(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	f.swap = errors.New("something else was chosen")
	m = f.poll(m, 0, "1")
	m = karKey(t, m)
	karWant(t, f, m, "find 1, swap 1 inst1", "")
	if m.note != "" || len(m.kar.stands) != 0 {
		t.Fatalf("note %q, stands %v", m.note, m.kar.stands)
	}
	f.swap = nil
	m = f.poll(m, 0, "1") // asked for again
	if got := f.took(); got != "swap 1 inst1" {
		t.Fatalf("asked %q", got)
	}
	m = f.poll(m, 0, "inst1@1")
	f.swap = errors.New("the player is busy")
	m.note = ""
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1")
	if got := f.took(); got != "swap inst1 1, swap inst1 1" || m.note != "" {
		t.Fatalf("asked %q, note %q", got, m.note)
	}
}

func TestKaraokeByCommand(t *testing.T) {
	m, f := karModel(t)
	m = f.poll(m, 0, "1")
	run := func(text string) {
		t.Helper()
		m.palette = &palette{query: text}
		found := m.paletteMatches()
		if len(found) != 1 {
			t.Fatalf("%q gives %d entries", text, len(found))
		}
		next, cmd := m.runPalette(0)
		m = karSettle(next.(model), cmd)
	}
	run("karaoke on")
	run("karaoke on")
	karWant(t, f, m, "find 1, cut 1", "vocal cut")
	run("karaoke 60")
	karWant(t, f, m, "cut 0.6", "vocal cut")
	run("karaoke off")
	run("karaoke off")
	karWant(t, f, m, "cut 0", "")
	run("karaoke toggle")
	karWant(t, f, m, "cut 0.6", "vocal cut")
	for _, bad := range []string{"karaoke 0", "karaoke 101", "karaoke -5"} {
		if _, valid, ok := valueCommand(bad); !ok || valid {
			t.Fatalf("%q is taken", bad)
		}
	}
	cfg := map[string]string{"commands.sing": `["karaoke on", "karaoke 40"]`, "commands.k": "karaoke"}
	if steps, problems := resolveCommands(cfg); len(problems) != 0 || len(steps) != 2 {
		t.Fatalf("aliases: %v %v", steps, problems)
	}
}

func TestKaraokeDownloadsTheModelOnlyWhenTheVoiceIsToBeCut(t *testing.T) {
	m, f := karModel(t)
	fetched := 0
	m.kar.fetch = func(context.Context) (separator.Files, error) {
		fetched++
		return separator.Files{Model: "m", OrtJS: "j", OrtWasm: "w"}, nil
	}
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1", "2")
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1", "2")
	if fetched != 0 || len(f.models) != 0 {
		t.Fatalf("fetched %d, models %v for an instrumental", fetched, f.models)
	}
	m = f.poll(m, 1, "inst1@1", "2")
	m = f.poll(m, 1, "inst1@1", "2")
	if fetched != 1 || len(f.models) != 1 || f.models[0] != "m j w" {
		t.Fatalf("fetched %d, models %v", fetched, f.models)
	}
	m = karKey(t, m)
	m = karKey(t, m)
	if fetched != 1 || len(f.models) != 1 {
		t.Fatalf("again: fetched %d, models %v", fetched, f.models)
	}
}

func TestKaraokeSaysItIsDownloadingAndLeavesTheSound(t *testing.T) {
	m, f := karModel(t)
	gate := make(chan struct{})
	m.kar.fetch = func(context.Context) (separator.Files, error) {
		<-gate
		return separator.Files{Model: "m", OrtJS: "j", OrtWasm: "w"}, nil
	}
	m = f.poll(m, 0, "1")
	m, cmd := typeKeys(t, m, "K")
	m = karSettle(m, cmd) // the search; the download stays under way
	karWant(t, f, m, "find 1", "")
	if !strings.Contains(screen(m), "downloading voice model") {
		t.Fatalf("no status:\n%s", screen(m))
	}
	m = f.poll(m, 0, "1")
	karWant(t, f, m, "", "")
	close(gate)
}

func TestKaraokeKeepsTheSoundWhenTheModelFails(t *testing.T) {
	for _, what := range []string{"fetch", "model", "cut", "state"} {
		m, f := karModel(t)
		fetch := m.kar.fetch
		switch what {
		case "fetch":
			m.kar.fetch = func(context.Context) (separator.Files, error) {
				return separator.Files{}, errors.New("offline")
			}
		case "model":
			f.modelErr = errors.New("no model")
		case "cut":
			f.cutErr = errors.New("no cut")
		}
		m = f.poll(m, 0, "1")
		m = karKey(t, m)
		if what == "state" {
			st := m.st
			st.VocalErr = "fell behind"
			next, cmd := m.Update(stateMsg{st: st})
			m = karSettle(next.(model), cmd)
		}
		calls := f.took()
		if want := map[string]string{"fetch": "find 1", "model": "find 1, cut 0", "cut": "find 1, cut 1, cut 0", "state": "find 1, cut 1, cut 0"}[what]; calls != want {
			t.Fatalf("%s: asked %q, want %q", what, calls, want)
		}
		if v := screen(m); !strings.Contains(v, "vocal cut failed") || strings.Contains(v, "vocal cut  ") {
			t.Fatalf("%s:\n%s", what, v)
		}
		m = f.poll(m, 0, "1")
		if got := f.took(); got != "" {
			t.Fatalf("%s: asked again %q", what, got)
		}
		// turning it on again tries again
		m.kar.fetch, f.modelErr, f.cutErr = fetch, nil, nil
		m = karKey(t, m)
		m = karKey(t, m)
		f.took()
		if !strings.Contains(screen(m), "vocal cut  ") {
			t.Fatalf("%s: not tried again:\n%s", what, screen(m))
		}
	}
}

func TestKaraokeOffWhileTheModelLoadsNeverCuts(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = ""
	m = f.poll(m, 0, "1")
	m, cmd := typeKeys(t, m, "K")
	next, cmd := m.Update(cmd().(karFoundMsg))
	m, loading := next.(model), cmd // fetch not run yet
	m = karSettle(m, loading)
	f.took()
	m, on := m.setVocalCut(50) // not sent yet
	m, off := typeKeys(t, m, "K")
	m = karSettle(m, off)
	m = karSettle(m, on)
	if got := f.took(); got != "cut 0" {
		t.Fatalf("asked %q", got)
	}
}

// A single often carries its own instrumental behind it.
func TestKaraokeAnInstrumentalOfTheQueueStaysItself(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"], f.inst["inst1"] = "inst1", "inst1"
	m = f.poll(m, 0, "1", "inst1")
	m = karKey(t, m)
	ids := func() string { return strings.Join(queueIDs(m.st.Queue), " ") }
	if ids() != "1 inst1" { // the swap has not shown yet
		t.Fatalf("listed as %q", ids())
	}
	m = f.poll(m, 0, "inst1@1", "inst1")
	if ids() != "1 inst1" || m.st.Now.ID != "1" || m.kar.engineID(0, "1") != "inst1" {
		t.Fatalf("listed as %q, playing %q", ids(), m.st.Now.ID)
	}
	m = f.poll(m, 1, "inst1@1", "inst1")
	if ids() != "1 inst1" || m.st.Now.ID != "inst1" {
		t.Fatalf("listed as %q, playing %q", ids(), m.st.Now.ID)
	}
	f.took()
	m = karKey(t, m) // off: nothing to put back
	if got := f.took(); got != "" {
		t.Fatalf("asked %q of an instrumental that is itself", got)
	}
	m = f.poll(m, 0, "inst1@1", "inst1")
	if got := f.took(); got != "swap inst1 1" {
		t.Fatalf("asked %q for the swapped one", got)
	}
	m = f.poll(m, 0, "1", "inst1")
	m = f.poll(m, 1, "1", "inst1")
	if ids() != "1 inst1" || m.st.Now.ID != "inst1" {
		t.Fatalf("after the way back: %q, playing %q", ids(), m.st.Now.ID)
	}
}

// The entry that stands is told by its mark, however the queue is rearranged.
func TestKaraokeTheStandingEntryIsFollowedThroughTheQueue(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"], f.inst["inst1"] = "inst1", "inst1"
	m = f.poll(m, 0, "1", "inst1", "2")
	m = karKey(t, m)
	for _, c := range []struct {
		at     int
		queue  []string
		listed string
	}{
		{0, []string{"inst1@1", "inst1", "2"}, "1 inst1 2"},
		{1, []string{"inst1", "inst1@1", "2"}, "inst1 1 2"}, // moved down
		{0, []string{"2", "inst1@1", "inst1"}, "2 1 inst1"}, // shuffled
		{0, []string{"2", "inst1"}, "2 inst1"},              // taken out
		{0, []string{"inst1", "2", "inst1@1"}, "inst1 2 1"}, // and back
	} {
		m = f.poll(m, c.at, c.queue...)
		if got := strings.Join(queueIDs(m.st.Queue), " "); got != c.listed {
			t.Fatalf("%v listed as %q, want %q", c.queue, got, c.listed)
		}
		for i, tr := range m.st.Queue {
			held, _, _ := strings.Cut(c.queue[i], "@")
			if got := m.kar.engineID(i, tr.ID); got != held {
				t.Fatalf("%v entry %d is held as %q, want %q", c.queue, i, got, held)
			}
		}
	}
}

// The queue of one song swapped, then the instrumental chosen alone: another
// entry, which is itself.
func TestKaraokeAnInstrumentalChosenAloneAfterASwapIsItself(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"], f.inst["inst1"] = "inst1", "inst1"
	m = f.poll(m, 0, "1")
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1@1")
	m = f.poll(m, 0, "inst1")
	if m.st.Now.ID != "inst1" || m.st.Queue[0].ID != "inst1" {
		t.Fatalf("listed as %q, playing %q", queueIDs(m.st.Queue), m.st.Now.ID)
	}
}

func TestKaraokeANewQueueWithBothIsAsItIs(t *testing.T) {
	m, f := karModel(t)
	f.inst["1"] = "inst1"
	m = f.poll(m, 0, "1")
	m = karKey(t, m)
	m = f.poll(m, 0, "inst1")
	m = f.poll(m, 0, "1", "inst1")
	if got := strings.Join(queueIDs(m.st.Queue), " "); got != "1 inst1" {
		t.Fatalf("listed as %q", got)
	}
}

func TestKaraokeLeavesAnInstrumentalAlone(t *testing.T) {
	m, f := karModel(t)
	f.inst["inst1"] = "inst1" // what is already one is its own
	m = f.poll(m, 0, "inst1")
	m = karKey(t, m)
	karWant(t, f, m, "find inst1", "instrumental")
	if len(f.models) != 0 {
		t.Fatal("the model was loaded")
	}
}
