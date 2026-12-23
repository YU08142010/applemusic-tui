package main

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
)

const sideLayout = `[ui.layout]
columns = [["space"], ["visualizer 60", "lyrics 40"], ["space"], ["queue"]]
widths = [0, 40, 0, 30]
`

func TestLayoutArraysMaySpanLines(t *testing.T) {
	cfg := parseConfig(strings.NewReader(`[ui.layout]
columns = [
  ["queue"],   # left
  ["visualizer 60", "lyrics 40"],
]
widths = [30, 70]
[ui]
time = "remaining"
`))
	spec, _, problem := layoutSpec(cfg)
	if problem != "" || spec == nil || len(spec.groups) != 2 || len(spec.groups[1]) != 2 {
		t.Fatalf("spec=%+v problem=%q cfg=%v", spec, problem, cfg)
	}
	if cfg["ui.time"] != "remaining" {
		t.Errorf("the settings after the array are lost: %v", cfg)
	}
}

func TestAnUnclosedArrayDoesNotSwallowTheFile(t *testing.T) {
	cfg := parseConfig(strings.NewReader("[ui.layout]\ncolumns = [[\"queue\"]\n[ui]\ntime = \"remaining\"\n"))
	if cfg["ui.time"] != "remaining" {
		t.Errorf("cfg=%v", cfg)
	}
}

func TestLayoutSpacesShareWhatIsLeft(t *testing.T) {
	spec, _, problem := layoutSpec(parseConfig(strings.NewReader(sideLayout)))
	if problem != "" {
		t.Fatal(problem)
	}
	got := spec.place(200, 40)
	want := map[string]rect{
		"visualizer": {30, 0, 80, 24},
		"lyrics":     {30, 24, 80, 16},
		"queue":      {140, 0, 60, 40},
	}
	for name, r := range want {
		if got[name] != r {
			t.Errorf("%s = %+v, want %+v", name, got[name], r)
		}
	}
	if len(got) != 3 {
		t.Errorf("got %v", got)
	}
}

func TestLayoutRows(t *testing.T) {
	spec, _, problem := layoutSpec(parseConfig(strings.NewReader(`[ui.layout]
rows = [["visualizer"], ["queue 30", "lyrics"]]
heights = [40, 60]
`)))
	if problem != "" {
		t.Fatal(problem)
	}
	got := spec.place(100, 20)
	if got["visualizer"] != (rect{0, 0, 100, 8}) || got["queue"] != (rect{0, 8, 30, 12}) || got["lyrics"] != (rect{30, 8, 70, 12}) {
		t.Errorf("got %v", got)
	}
}

func TestLayoutMistakes(t *testing.T) {
	for _, c := range []struct{ toml, want string }{
		{`columns = [["queue"], ["lyric"]]`, `unknown panel "lyric"`},
		{`columns = [["queue"], ["queue"]]`, "twice"},
		{`columns = [["queue 60", "lyrics 50"]]`, "more than 100"},
		{"columns = [[\"queue\"], [\"lyrics\"]]\nwidths = [60, 50]", "more than 100"},
		{"columns = [[\"queue\"], [\"lyrics\"]]\nwidths = [60]", "2 numbers"},
		{"columns = [[\"queue\"]]\nrows = [[\"lyrics\"]]", "not both"},
		{"columns = [[\"queue\"]]\nheights = [100]", "heights goes with rows"},
		{`widths = [100]`, "widths goes with columns"},
		{`columns = "queue"`, "not a list of lists"},
		{`columns = [["space"]]`, "no panel"},
	} {
		got := configMistakes(strings.NewReader("[ui.layout]\n" + c.toml + "\n"))
		if len(got) != 1 || !strings.Contains(got[0].problem, c.want) || !strings.Contains(got[0].problem, "standard layout") {
			t.Errorf("%s: got %+v, want %q", c.toml, got, c.want)
		}
		m := uiModel(t, 208, 54, "[ui.layout]\n"+c.toml+"\n")
		if m.tile != nil || !reflect.DeepEqual(m.layout(), uiModel(t, 208, 54, "").layout()) {
			t.Errorf("%s: the standard layout should stand", c.toml)
		}
	}
}

func TestLayoutOverridesAreReported(t *testing.T) {
	got := configMistakes(strings.NewReader("[ui]\nshow_queue = false\nqueue_width = 30\n[visualizer]\nenabled = false\n" + sideLayout))
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, g := range got {
		if !strings.Contains(g.problem, "[ui.layout]") {
			t.Errorf("got %+v", g)
		}
	}
	if got := configMistakes(strings.NewReader(sideLayout)); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	lib := uiModel(t, 208, 54, "[ui]\nqueue_width = 30\n"+sideLayout)
	lib.lib.open = true
	if got := lib.layout().leftW; got != 208*30/100 {
		t.Errorf("the Library keeps queue_width: %d", got)
	}
	m := uiModel(t, 208, 54, "[ui]\nshow_queue = false\n"+sideLayout)
	if m.layout().queue.w == 0 {
		t.Error("the layout takes the place of show_queue")
	}
}

var manyLayouts = []string{
	sideLayout,
	nestedLayout,
	"[ui.layout]\nrows = [[\"visualizer 50\", [\"queue 40\", [\"lyrics 50 height=50 bottom\", \"space\"]]]]\n",
	"[ui.layout]\ncolumns = [[\"queue width=80 right\"], [\"visualizer 60 width=50 right\", \"lyrics 40 width=70 left\"]]\n",
	"[ui.layout]\nrows = [[\"visualizer height=60 bottom\", \"lyrics\"], [\"queue 40 height=80\"]]\n",
	"[ui.layout]\ncolumns = [[\"queue\"], [\"lyrics\"], [\"visualizer\"]]\n",
	"[ui.layout]\nrows = [[\"visualizer\"], [\"queue\", \"lyrics\"]]\nheights = [40, 60]\n",
	"[ui.layout]\ncolumns = [[\"lyrics\", \"visualizer\"], [\"queue\"]]\nwidths = [65, 35]\n",
	"[ui.layout]\ncolumns = [[\"space\"], [\"lyrics\"], [\"space\"]]\nwidths = [0, 50, 0]\n",
	"[ui.layout]\ncolumns = [[\"space\", \"queue 50\"], [\"lyrics\"]]\n",
	"[ui.layout]\nrows = [[\"lyrics\"]]\n",
	"[ui.layout]\ncolumns = [[\"queue\"]]\n",
	"[ui.layout]\ncolumns = [[\"visualizer\"]]\n",
	"[ui.layout]\nrows = [[\"queue\", \"space\", \"visualizer\"], [\"space\", \"lyrics\", \"space\"]]\n",
	"[ui.layout]\ncolumns = [[\"queue 10\"], [\"lyrics\"]]\nwidths = [10, 90]\n",
}

func wholeScreen(t *testing.T, m model, name string) {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) != m.h {
		t.Errorf("%s %dx%d: %d lines", name, m.w, m.h, len(lines))
	}
	for i, line := range lines {
		if n := ansi.StringWidth(line); n != m.w {
			t.Errorf("%s %dx%d: line %d is %d wide: %q", name, m.w, m.h, i, n, ansi.Strip(line))
			return
		}
	}
	// and no panel is cut off at the bottom
	l := m.layout()
	shown := []rect{l.queue, l.lyr, l.viz}
	if m.rightOpen() {
		shown = []rect{l.queue, l.side}
	}
	for _, r := range shown {
		if r.w == 0 {
			continue
		}
		row := ansi.Strip(lines[r.y+r.h-1])
		if got := ansi.Cut(row, r.x+r.w-1, r.x+r.w); got != "╯" {
			t.Errorf("%s %dx%d: panel %+v ends in %q", name, m.w, m.h, r, got)
		}
	}
}

func TestEveryLayoutFillsTheScreen(t *testing.T) {
	for _, size := range [][2]int{{208, 54}, {100, 30}, {70, 22}} {
		for _, toml := range manyLayouts {
			m := uiModel(t, size[0], size[1], toml)
			wholeScreen(t, m, toml)
			m.st.Now = engine.Track{}
			wholeScreen(t, m, "nothing playing "+toml)
			m.st.Now = engine.Track{ID: "1", Title: "Station"}
			m.st.Live = true
			wholeScreen(t, m, "radio "+toml)
			m.st.Live = false
			m.artist = &artistView{}
			m.artist.page.Name = "Someone"
			wholeScreen(t, m, "artist page "+toml)
			m.artist = nil
			m.page = libraryView{open: true, level: levelOpen}
			wholeScreen(t, m, "album page "+toml)
		}
	}
}

func TestPanelsStandWhereTheLayoutPutsThem(t *testing.T) {
	m := uiModel(t, 200, 50, sideLayout)
	screen := strings.Split(uiScreen(m), "\n")
	row := []rune(screen[tabBarH+1]) // the titles
	at := func(word string) int {
		i := strings.Index(string(row), word)
		if i < 0 {
			return -1
		}
		return len([]rune(string(row)[:i]))
	}
	if at("VISUALIZER") != 32 || at("QUEUE") != 142 {
		t.Errorf("visualizer at %d, queue at %d in %q", at("VISUALIZER"), at("QUEUE"), string(row))
	}
	if !slices.ContainsFunc(screen, func(s string) bool { return strings.Contains(s, "LYRICS") }) {
		t.Error("no lyrics panel")
	}
}

func TestSmallTerminalFallsBack(t *testing.T) {
	toml := "[ui.layout]\ncolumns = [[\"queue 10\"], [\"lyrics\"]]\nwidths = [10, 90]\n"
	if uiModel(t, 208, 54, toml).layout().tiled {
		t.Error("a queue of 10% of the width and height is too small anywhere")
	}
	side := "[ui.layout]\ncolumns = [[\"queue\"], [\"lyrics\"]]\nwidths = [15, 85]\n"
	if !uiModel(t, 208, 54, side).layout().tiled {
		t.Error("fits at 208")
	}
	m := uiModel(t, 70, 22, side)
	l := m.layout()
	if l.tiled || l.queue.w == 0 || l.lyr.w == 0 || l.viz.w != 0 {
		t.Errorf("the standard layout with the panels named: %+v", l)
	}
}

func TestNoLayoutIsUnchanged(t *testing.T) {
	m := uiModel(t, 208, 54, "")
	l := m.layout()
	if l.tiled || l.queue != (rect{0, tabBarH, l.leftW, l.topH}) || l.lyr.y != tabBarH+l.vh || l.viz.h != l.vh {
		t.Errorf("%+v", l)
	}
}

func TestMouseFollowsTheLayout(t *testing.T) {
	m := uiModel(t, 200, 50, sideLayout)
	l := m.layout()
	row := slices.IndexFunc(m.queueWindow(l.queueRows()), func(q queueLine) bool { return q.i == 1 })
	got := click(m, 150, l.queueTop()+row)
	if got.selIdx != 1 || got.focus != focusQueue {
		t.Errorf("selIdx=%d focus=%d", got.selIdx, got.focus)
	}
	got = click(m, 20, l.queue.y+3) // blank space
	if got.selIdx != 0 || got.loading != "" {
		t.Errorf("a click on blank space did something: %+v", got.loading)
	}

	m.ly = lyricsOf(60)
	l = m.layout()
	next, _ := m.updateMouse(tea.MouseMsg{X: l.lyr.x + 5, Y: l.lyr.y + 3, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if !next.(model).lyBrowsing() {
		t.Error("the wheel over the lyrics should browse them")
	}
	next, _ = m.updateMouse(tea.MouseMsg{X: l.viz.x + 5, Y: l.viz.y + 3, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if next.(model).lyBrowsing() {
		t.Error("the wheel over the visualizer is not on the lyrics")
	}
}

func TestTabSkipsWhatTheLayoutHides(t *testing.T) {
	m := uiModel(t, 200, 50, "[ui.layout]\nrows = [[\"lyrics\"]]\n")
	m.ly = lyricsOf(60)
	m = uiUpdate(t, m, nil)
	if m.focus == focusQueue {
		t.Fatal("no queue to focus")
	}
	for range 4 {
		m.focus = m.nextFocus()
		if m.focus == focusQueue {
			t.Fatal("tab reached the hidden queue")
		}
	}
	v := uiModel(t, 200, 50, "[ui.layout]\ncolumns = [[\"queue\"]]\n")
	if v.lyricsShown() || !v.noViz || !v.noLyrics {
		t.Errorf("lyrics=%v noViz=%v", v.lyricsShown(), v.noViz)
	}
}

func TestPageTakesLyricsAndVisualizer(t *testing.T) {
	m := uiModel(t, 200, 50, sideLayout)
	m.artist = &artistView{}
	l := m.layout()
	if l.side != (rect{30, tabBarH, 80, l.topH}) || l.queue.x != 140 {
		t.Errorf("beside the queue: %+v", l)
	}
	// lyrics and visualizer apart: the whole area, and no queue under it
	m = uiModel(t, 200, 50, "[ui.layout]\ncolumns = [[\"lyrics\"], [\"queue\"], [\"visualizer\"]]\n")
	m.artist = &artistView{}
	l = m.layout()
	if l.side != (rect{0, tabBarH, 200, l.topH}) || l.queue.w != 0 {
		t.Errorf("whole area: %+v", l)
	}
}

func lyricsOf(n int) lyrics.Lyrics {
	l := lyrics.Lyrics{Synced: true}
	for i := range n {
		l.Lines = append(l.Lines, lyrics.Line{At: time.Duration(i) * time.Second, Text: "a line"})
	}
	return l
}

func TestLayoutCrossSizeAndPosition(t *testing.T) {
	spec, _, problem := layoutSpec(parseConfig(strings.NewReader(`[ui.layout]
columns = [
  ["visualizer 60 width=50 right",
   "lyrics 40 width=50"],
  ["queue width=40 left"],
]
widths = [60, 40]
`)))
	if problem != "" {
		t.Fatal(problem)
	}
	got := spec.place(200, 40)
	if got["visualizer"] != (rect{60, 0, 60, 24}) || got["lyrics"] != (rect{30, 24, 60, 16}) || got["queue"] != (rect{120, 0, 32, 40}) {
		t.Errorf("columns: %v", got)
	}
	spec, _, problem = layoutSpec(parseConfig(strings.NewReader(`[ui.layout]
rows = [["queue 40 height=50 bottom", "lyrics height=50 top", "visualizer height=50"]]
`)))
	if problem != "" {
		t.Fatal(problem)
	}
	got = spec.place(100, 40)
	if got["queue"] != (rect{0, 20, 40, 20}) || got["lyrics"] != (rect{40, 0, 30, 20}) || got["visualizer"] != (rect{70, 10, 30, 20}) {
		t.Errorf("rows: %v", got)
	}
}

func TestLayoutCrossMistakes(t *testing.T) {
	for _, c := range []struct{ toml, want string }{
		{`columns = [["queue height=50"]]`, "width="},
		{`rows = [["queue width=50"]]`, "height="},
		{`columns = [["queue right"]]`, "needs width="},
		{`rows = [["queue bottom"]]`, "needs height="},
		{`columns = [["queue width=50 top"]]`, "left, center or right"},
		{`rows = [["queue height=50 left"]]`, "top, center or bottom"},
		{`columns = [["queue width=0"]]`, "from 1 to 100"},
		{`columns = [["queue width=101"]]`, "from 1 to 100"},
		{`columns = [["queue width=50 width=60"]]`, "twice"},
		{`columns = [["queue 50 60"]]`, "twice"},
		{`columns = [["space width=50"], ["queue"]]`, "space"},
		{`columns = [["queue x"]]`, `"x"`},
	} {
		got := configMistakes(strings.NewReader("[ui.layout]\n" + c.toml + "\n"))
		if len(got) != 1 || !strings.Contains(got[0].problem, c.want) || !strings.Contains(got[0].problem, "standard layout") {
			t.Errorf("%s: got %+v, want %q", c.toml, got, c.want)
		}
	}
}

func TestMouseFollowsACrossSizedPanel(t *testing.T) {
	m := uiModel(t, 200, 50, "[ui.layout]\ncolumns = [[\"queue width=50 right\"], [\"lyrics width=60\"]]\n")
	l := m.layout()
	if l.queue.x != 50 || l.queue.w != 50 || l.lyr.x != 120 || l.lyr.w != 60 {
		t.Fatalf("%+v", l)
	}
	row := slices.IndexFunc(m.queueWindow(l.queueRows()), func(q queueLine) bool { return q.i == 1 })
	if got := click(m, 60, l.queueTop()+row); got.selIdx != 1 {
		t.Errorf("selIdx=%d", got.selIdx)
	}
	if got := click(m, 20, l.queueTop()+row); got.selIdx != 0 {
		t.Error("a click beside the queue chose a track")
	}
}

// The layouts the example config shows, written with ## so that switching on
// every setting does not switch on three at once.
func TestExampleLayoutsAreValid(t *testing.T) {
	example, err := os.ReadFile("docs/config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	block := ""
	for _, line := range append(strings.Split(string(example), "\n"), "") {
		if rest, ok := strings.CutPrefix(line, "##"); ok && strings.TrimSpace(rest) != "" {
			block += strings.TrimPrefix(rest, " ") + "\n"
		} else if block != "" {
			blocks, block = append(blocks, block), ""
		}
	}
	if len(blocks) != 6 {
		t.Fatalf("%d examples: %q", len(blocks), blocks)
	}
	for _, b := range blocks {
		if strings.HasPrefix(b, "[ui.layouts.") {
			if got := configMistakes(strings.NewReader(b)); len(got) != 0 {
				t.Errorf("%q: %+v", b, got)
			}
			continue
		}
		if !strings.HasPrefix(b, "[ui.layout]") {
			b = "[ui.layout]\n" + b
		}
		if spec, _, problem := layoutSpec(parseConfig(strings.NewReader(b))); spec == nil || problem != "" {
			t.Errorf("%q: %s", b, problem)
		}
	}
}

const nestedLayout = `[ui.layout]
columns = [
  ["queue"],
  [
    "visualizer 60",
    ["lyrics", "space 25"],
  ],
]
widths = [30, 70]
`

func TestNestedGroupsSplitTheOtherWay(t *testing.T) {
	spec, _, problem := layoutSpec(parseConfig(strings.NewReader(nestedLayout)))
	if problem != "" {
		t.Fatal(problem)
	}
	got := spec.place(200, 40)
	// numbers inside are of the group: 25% of the 140 wide lower part
	if got["queue"] != (rect{0, 0, 60, 40}) || got["visualizer"] != (rect{60, 0, 140, 24}) || got["lyrics"] != (rect{60, 24, 105, 16}) {
		t.Errorf("got %v", got)
	}
}

func TestNestedCrossSizeFollowsItsOwnGroup(t *testing.T) {
	spec, _, problem := layoutSpec(parseConfig(strings.NewReader(`[ui.layout]
rows = [["visualizer 50", ["queue 40", ["lyrics 50 height=50 bottom", "space"]]]]
`)))
	if problem != "" {
		t.Fatal(problem)
	}
	got := spec.place(100, 40)
	// a row: visualizer 50 wide; beside it a stack: queue 16 rows; under it a
	// row of 24, where lyrics are 25 wide and half as high, at the bottom
	want := map[string]rect{"visualizer": {0, 0, 50, 40}, "queue": {50, 0, 50, 16}, "lyrics": {50, 28, 25, 12}}
	for name, r := range want {
		if got[name] != r {
			t.Errorf("%s = %+v, want %+v", name, got[name], r)
		}
	}
}

func TestNestedMistakes(t *testing.T) {
	for _, c := range []struct{ toml, want string }{
		{`columns = [["queue", ["queue"]]]`, "twice"},
		{`columns = [["queue", []]]`, "not a list"},
		{`columns = [["queue", ["lyrics 60", "visualizer 50"]]]`, "more than 100"},
		{`columns = [["queue", ["lyrics width=50"]]]`, "height="},
		{`columns = [["queue", ["lyric"]]]`, `unknown panel "lyric"`},
		{`columns = [["queue", ["lyrics"]]`, "not a list"},
		{`columns = [["queue", ` + strings.Repeat("[", 100) + `"lyrics"` + strings.Repeat("]", 100) + `]]`, "not a list"},
	} {
		got := configMistakes(strings.NewReader("[ui.layout]\n" + c.toml + "\n"))
		if len(got) != 1 || !strings.Contains(got[0].problem, c.want) || !strings.Contains(got[0].problem, "standard layout") {
			t.Errorf("%s: got %+v, want %q", c.toml, got, c.want)
		}
	}
}
