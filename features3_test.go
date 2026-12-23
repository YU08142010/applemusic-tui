package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/sysvolume"
)

func trueColor(t *testing.T) {
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	lipgloss.SetColorProfile(termenv.TrueColor)
}

func typeText(t *testing.T, m model, s string) model {
	t.Helper()
	for _, r := range s {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(model)
	}
	return m
}

func wordsModel(t *testing.T) model {
	m, _ := panelModel(t, 200, 40, "queue", "lyrics")
	m.ly = lyrics.ParseTTML(`<tt><body><p begin="60"><span begin="60">first</span> <span begin="62">second</span></p><p begin="70">later</p></body></tt>`)
	m.lyFor = m.st.Now.ID
	return m
}

func TestSungWordsAreColouredApart(t *testing.T) {
	trueColor(t)
	m := wordsModel(t) // at 61 s
	row := func(m model) string {
		for _, l := range strings.Split(m.lyricsText(60, 10), "\n") {
			if strings.Contains(ansi.Strip(l), "first") {
				return l
			}
		}
		t.Fatal("line not shown")
		return ""
	}
	half := row(m)
	if ansi.Strip(half) != pad(" first second", 60) || !strings.Contains(half, colored(accentHi, true, " first")) ||
		!strings.Contains(half, colored(fgBright, true, " second")) {
		t.Fatalf("%q", half)
	}
	m.st.Pos = 63 * time.Second
	if all := row(m); !strings.Contains(all, colored(accentHi, true, " first second")) {
		t.Fatalf("%q", all)
	}
}

func TestTimingOffsetMovesLyricsAndIsKept(t *testing.T) {
	m := wordsModel(t)
	m.st.Pos = 69800 * time.Millisecond
	m.keys = nil // the handlers, whatever is bound
	if m.lyCurrent() != 0 {
		t.Fatal("first line expected")
	}
	for range 3 {
		m = typeText(t, m, "]")
	}
	if m.lyOffset != 300*time.Millisecond || m.lyCurrent() != 1 {
		t.Fatalf("offset %v line %d", m.lyOffset, m.lyCurrent())
	}
	if !strings.Contains(ansi.Strip(m.View()), "LYRICS · offset +0.3s") {
		t.Error("offset not shown")
	}
	if got := loadOffset(); got != 300*time.Millisecond {
		t.Errorf("saved %v", got)
	}
	m = typeText(t, m, "[[[[[[")
	if m.lyOffset != -300*time.Millisecond || m.lyCurrent() != 0 {
		t.Fatalf("offset %v line %d", m.lyOffset, m.lyCurrent())
	}
	m = typeText(t, m, strings.Repeat("[", 100))
	if m.lyOffset != -maxOffset {
		t.Errorf("offset %v", m.lyOffset)
	}
}

func TestPaletteFiltersAndRuns(t *testing.T) {
	m := wordsModel(t)
	m = typeText(t, m, ":")
	if m.palette == nil || !strings.Contains(ansi.Strip(m.View()), "COMMAND") {
		t.Fatal("no palette")
	}
	m = typeText(t, m, "sleep end")
	got := m.paletteMatches()
	if len(got) != 1 || got[0].name != "Sleep timer: end of song" {
		t.Fatalf("%v", got)
	}
	m = hit(t, m, "enter")
	if m.palette != nil || m.sleepSong != m.st.Now.ID {
		t.Fatalf("not run: %q", m.sleepSong)
	}
	// an action with a key does what the key does; keys typed are not actions
	m = typeText(t, m, ":help")
	m = hit(t, m, "enter")
	if !m.helpOpen {
		t.Fatal("help not opened")
	}
	m.helpOpen = false
	m = typeText(t, m, ":qqq")
	if len(m.paletteMatches()) != 0 || m.quitOpen {
		t.Fatal("typed letters acted")
	}
	m = hit(t, m, "esc")
	if m.palette != nil {
		t.Fatal("esc")
	}
}

func TestPaletteOffersLayoutsByName(t *testing.T) {
	m := wordsModel(t)
	m.cfg = parseConfig(strings.NewReader("[ui.layout]\ncolumns=[\"queue\"]\n[ui.layouts.ночь]\ncolumns=[[\"queue\"],[\"lyrics\"]]\n"))
	m = m.applySettings().startLayout()
	m = typeText(t, m, ":НОЧЬ")
	m = hit(t, m, "enter")
	if m.layoutName() != "ночь" {
		t.Errorf("layout %q", m.layoutName())
	}
}

type fakeOutputs struct {
	*fakeSystem
	list  []sysvolume.Output
	moved *string
}

func (f fakeOutputs) Outputs() ([]sysvolume.Output, error) { return f.list, nil }
func (f fakeOutputs) Move(name string) error               { *f.moved = name; return nil }

func TestOutputPickerMovesTheSound(t *testing.T) {
	m := wordsModel(t)
	m.keys = nil // the handler, whatever is bound
	moved := ""
	m.sys = newSystemVolume(fakeOutputs{fakeSystem: &fakeSystem{}, moved: &moved, list: []sysvolume.Output{
		{Name: "a", Label: "Speakers", Current: true}, {Name: "b", Label: "Наушники"}}})
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("O")})
	m = next.(model)
	next, _ = m.Update(cmd())
	m = next.(model)
	view := ansi.Strip(m.View())
	for _, want := range []string{"OUTPUT", "● Speakers", "○ Наушники"} {
		if !strings.Contains(view, want) {
			t.Errorf("no %q", want)
		}
	}
	m = hit(t, m, "down")
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if cmd == nil || m.outputs != nil {
		t.Fatal("not chosen")
	}
	cmd()
	if moved != "b" {
		t.Errorf("moved to %q", moved)
	}
}
