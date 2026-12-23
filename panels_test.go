package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

var newPanels = []string{"cover", "info", "artist", "album", "discography", "credits",
	"editorial", "equalizer", "key_tempo", "clock", "logo", "big_title", "big_lyric", "stats",
	"heatmap", "most_played", "favorites", "recently_added", "shuffle_pick", "rediscover"}

var removedPanels = []string{"mini_player", "up_next", "system", "genres", "similar_songs", "lastfm",
	"charts", "new_releases", "discover", "playlists", "history", "radio", "streak", "play_count", "top_artists"}

func TestRemovedPanelsAreNoLongerNames(t *testing.T) {
	for _, name := range removedPanels {
		if _, _, problem := layoutSpec(map[string]string{keyColumns: `[["` + name + `"]]`}); problem == "" {
			t.Errorf("%s is still a panel", name)
		}
	}
}

type fakeSource struct {
	calls *[]string
	err   error
}

func (f fakeSource) note(s string) { *f.calls = append(*f.calls, s) }

func item(kind, id, title string) engine.LibraryItem {
	return engine.LibraryItem{Track: engine.Track{ID: id, Kind: kind, Title: title, Artist: "米津玄師", Duration: 200 * time.Second}}
}

func (f fakeSource) LibrarySection(s string) ([]engine.LibraryItem, error) {
	f.note("section " + s)
	switch s {
	case "new":
		return []engine.LibraryItem{item("album", "20", "Brand New")}, f.err
	case "genres":
		return []engine.LibraryItem{item("genre", "14", "Pop"), item("genre", "27", "J-Pop")}, f.err
	case "added":
		return []engine.LibraryItem{item("album", "l.1", "Added Album")}, f.err
	case "playlists":
		return []engine.LibraryItem{item("playlist", "p.1", "Drive"), item("playlist", "p.2", "あさのうた")}, f.err
	case "radio":
		return []engine.LibraryItem{item("station", "ra.1", "Apple Music 1")}, f.err
	case "made":
		return []engine.LibraryItem{item("album", "7", "New Mix")}, f.err
	}
	return []engine.LibraryItem{item("song", "1", "Lemon"), item("song", "2", "Фонарь на улице"), item("album", "9", "An Album")}, f.err
}

func (f fakeSource) LibraryTracks(kind, id string) ([]engine.LibraryItem, error) {
	f.note(kind + " " + id)
	return []engine.LibraryItem{item("song", "1", "Lemon"), item("song", "3", "Orion")}, f.err
}

func (f fakeSource) SongLinks(id string) (engine.SongLinks, error) {
	f.note("links " + id)
	return engine.SongLinks{ArtistID: "a1", Album: engine.Track{ID: "al1", Title: "STRAY SHEEP"}}, f.err
}

func (f fakeSource) SongInfo(id string) (engine.SongInfo, error) {
	f.note("info " + id)
	return engine.SongInfo{Album: "STRAY SHEEP", Released: "2020-08-05", Genre: "J-Pop", Composer: "米津玄師"}, f.err
}

func (f fakeSource) Artist(id string) (engine.ArtistPage, error) {
	f.note("artist " + id)
	return engine.ArtistPage{ID: id, Name: "米津玄師", Bio: strings.Repeat("日本のシンガーソングライター。 ", 20),
		Albums:  []engine.Track{{ID: "40", Kind: "album", Title: "LOST CORNER", Album: "2024"}},
		Singles: []engine.Track{{ID: "41", Kind: "album", Title: "Plazma", Album: "2025"}}}, f.err
}

func (f fakeSource) Favorites(ids []string) ([]string, error) {
	f.note("favorites")
	return ids[1:2], f.err
}

func (f fakeSource) AudioAnalysis(id string) (engine.Analysis, error) {
	f.note("analysis " + id)
	if id != "1" {
		return engine.Analysis{}, f.err
	}
	a := engine.Analysis{BPM: 127.6, Key: "F♯ minor"}
	for at := 1000; at <= 8000; at += 500 {
		a.Beats = append(a.Beats, at)
		if at%2000 == 0 {
			a.Bars = append(a.Bars, at)
		}
	}
	return a, f.err
}

func (f fakeSource) Credits(id string) ([]engine.CreditGroup, error) {
	f.note("credits " + id)
	people := []engine.Credit{{Name: "米津玄師", Roles: []string{"Vocals", "Songwriter"}}}
	for i := range 20 {
		people = append(people, engine.Credit{Name: fmt.Sprintf("Player %02d", i)})
	}
	return []engine.CreditGroup{{Title: "PERFORMING ARTISTS", People: people}}, f.err
}

func (f fakeSource) Editorial(id string) (engine.Note, error) {
	f.note("editorial " + id)
	return engine.Note{Title: "STRAY SHEEP", Text: strings.Repeat("長いアルバムの解説です。", 30) + "\nThe end."}, f.err
}

// panelModel is a ready model playing a song, laid out with these panels in
// one column each.
func panelModel(t *testing.T, w, h int, names ...string) (model, fakeSource) {
	t.Helper()
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	var cols []string
	for _, n := range names {
		cols = append(cols, `["`+n+`"]`)
	}
	m := model{w: w, h: h, phase: phaseReady, marq: &marquee{}, viz: &vizState{}, cursor: &cursor{},
		cfg: parseConfig(strings.NewReader("[ui.layout]\ncolumns = [" + strings.Join(cols, ", ") + "]\n"))}
	m = m.applySettings()
	src := fakeSource{calls: &[]string{}}
	m.src = src
	m.st = engine.State{Authed: true, Playing: true, Dur: 250 * time.Second, Pos: 61 * time.Second,
		Now: engine.Track{ID: "1", Title: "Lemon", Artist: "米津玄師", Album: "STRAY SHEEP", Duration: 250 * time.Second}}
	m.st.Queue = []engine.Track{m.st.Now, {ID: "5", Title: "Kick Back", Artist: "米津玄師", Duration: time.Minute}}
	return m, src
}

// run is a command and what it leads to, without the ones that wait.
func follow(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = follow(t, m, c)
		}
	case panelMsg, panelPlayMsg:
		next, more := m.Update(msg)
		m = follow(t, next.(model), more)
	}
	return m
}

func fetched(t *testing.T, m model) model {
	t.Helper()
	cmd := m.panelFetch()
	return follow(t, m, cmd)
}

func TestEveryNewPanelCanBeNamed(t *testing.T) {
	for _, name := range newPanels {
		spec, _, problem := layoutSpec(map[string]string{keyColumns: `[["` + name + `"]]`})
		if problem != "" || !spec.has(name) {
			t.Errorf("%s: %s", name, problem)
		}
	}
}

func TestEveryPanelFitsFromItsMinimumUp(t *testing.T) {
	for _, name := range newPanels {
		m, _ := panelModel(t, 100, 30, name)
		m = fetched(t, m)
		m.ly.Lines = lyricLines("夢ならばどれほどよかったでしょう いまだにあなたのことを夢にみる")
		m.t = 5
		least := minPanel[name]
		for _, size := range [][2]int{{least.w, least.h}, {least.w + 1, least.h + 3}, {60, 20}, {206, 50}} {
			w, h := size[0]-2, size[1]-2
			out := m.panelBody(name, w, h)
			lines := strings.Split(out, "\n")
			if len(lines) != h-1 {
				t.Errorf("%s %dx%d: %d rows, want %d", name, w, h, len(lines), h-1)
			}
			for _, l := range lines {
				if width(l) > w {
					t.Errorf("%s %dx%d: a line is %d wide: %q", name, w, h, width(l), ansi.Strip(l))
					break
				}
			}
			if strings.TrimSpace(ansi.Strip(out)) == "" {
				t.Errorf("%s %dx%d: blank", name, w, h)
			}
		}
	}
}

func TestAWholeScreenWithPanelsFits(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "album", "big_title", "clock")
	m = fetched(t, m)
	view := ansi.Strip(m.View())
	for _, want := range []string{"QUEUE", "ALBUM", "CLOCK", "Orion"} {
		if !strings.Contains(view, want) {
			t.Errorf("no %q in\n%s", want, view)
		}
	}
	for _, l := range strings.Split(view, "\n") {
		if width(l) > 200 {
			t.Fatalf("a line is %d wide", width(l))
		}
	}
}

func TestPanelsFetchOnlyWhenShownAndOnce(t *testing.T) {
	m, src := panelModel(t, 160, 30, "queue", "lyrics")
	m = fetched(t, m)
	if len(*src.calls) != 0 {
		t.Errorf("asked without a panel: %v", *src.calls)
	}
	m, src = panelModel(t, 160, 30, "info", "recently_added")
	m = fetched(t, m)
	m = fetched(t, m)
	if got := strings.Join(*src.calls, ","); got != "info 1,section added" {
		t.Errorf("asked %s", got)
	}
	// the next song asks again for what is about the song only
	*src.calls = nil
	m.st.Now.ID = "2"
	m = fetched(t, m)
	if got := strings.Join(*src.calls, ","); got != "info 2" {
		t.Errorf("asked %s", got)
	}
}

func TestLiveRadioAsksNothingAboutTheSong(t *testing.T) {
	m, src := panelModel(t, 160, 30, "info", "artist", "album")
	m.st.Live = true
	m = fetched(t, m)
	if len(*src.calls) != 0 {
		t.Errorf("asked %v", *src.calls)
	}
	for _, name := range []string{"info", "artist", "album"} {
		if got := ansi.Strip(m.panelBody(name, 40, 10)); !strings.Contains(got, "LIVE") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestAStaleAnswerIsIgnored(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "info")
	old := m.panelFetch()
	m.st.Now.ID = "2"
	// the song changed before the answer came
	newer := m.panelFetch()
	msg := old().(panelMsg)
	next, _ := m.Update(msg)
	m = next.(model)
	if m.pn.slot("info").loaded {
		t.Error("took the answer for the song before")
	}
	_ = newer
	// and after signing out nothing from before lands
	msg2 := newer().(panelMsg)
	m.forgetAccount()
	next, _ = m.Update(msg2)
	if next.(model).pn.slot("info").loaded {
		t.Error("took an answer from the account before")
	}
}

func TestSigningOutClearsThePanelsAndStats(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "recently_added", "stats")
	m = fetched(t, m)
	m.listen(40 * time.Second)
	m.saveStats()
	if _, err := os.Stat(statsFile()); err != nil {
		t.Fatal(err)
	}
	// a reconnect drops what was read, not the day's listening
	m.forgetAccount()
	if len(m.pn.slot("recently_added").items) != 0 || int(m.pn.stats.Seconds) != 40 {
		t.Error("kept the lists, or lost the day")
	}
	next, _ := m.Update(signedOutMsg{})
	m = next.(model)
	if m.pn.stats.Seconds != 0 {
		t.Error("kept what was heard after signing out")
	}
	if _, err := os.Stat(statsFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stats file is still there: %v", err)
	}
}

func TestStatsAreTodaysAndPrivate(t *testing.T) {
	m, _ := panelModel(t, 160, 30, "stats")
	defer func(f func() time.Time) { timeNow = f }(timeNow)
	day := time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local)
	timeNow = func() time.Time { return day }
	for range 90 {
		m.listen(time.Second)
	}
	m.saveStats()
	info, err := os.Stat(statsFile())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stats file: %v %v", info, err)
	}
	again, _ := panelModel(t, 160, 30, "stats")
	_ = again
	if s := m.pn.stats; s.Songs != 1 || int(s.Seconds) != 90 {
		t.Errorf("counted %+v", s)
	}
	day = day.Add(24 * time.Hour)
	m.listen(time.Second)
	if int(m.pn.stats.Seconds) != 1 {
		t.Errorf("yesterday counted: %+v", m.pn.stats)
	}
	// without the panel nothing is written
	m, _ = panelModel(t, 160, 30, "queue")
	m.listen(time.Minute)
	m.saveStats()
	if _, err := os.Stat(statsFile()); err == nil {
		t.Error("wrote stats no one looks at")
	}
}

func TestErrorsAndEmptyListsAreSaid(t *testing.T) {
	m, src := panelModel(t, 160, 30, "recently_added")
	src.err = errors.New("no network")
	m.src = src
	m = fetched(t, m)
	if got := ansi.Strip(m.panelBody("recently_added", 40, 10)); !strings.Contains(got, "no network") {
		t.Errorf("%q", got)
	}
}

func hit(t *testing.T, m model, key string) model {
	t.Helper()
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	}
	next, _ := m.Update(msg)
	return next.(model)
}

func TestTabReachesTheListPanels(t *testing.T) {
	m, _ := panelModel(t, 200, 30, "queue", "recently_added", "clock", "favorites")
	m = fetched(t, m)
	var seen []string
	for range 4 {
		m = hit(t, m, "tab")
		switch m.focus {
		case focusPanel:
			seen = append(seen, m.panelAt)
		case focusQueue:
			seen = append(seen, "queue")
		case focusPlayer:
			seen = append(seen, "player")
		}
	}
	if got := strings.Join(seen, " "); got != "recently_added favorites player queue" {
		t.Errorf("tab went %s", got)
	}
}

func TestListPanelsWorkByKeys(t *testing.T) {
	m, _ := panelModel(t, 200, 30, "queue", "discography")
	m = fetched(t, m)
	m = hit(t, m, "tab")
	m = hit(t, m, "down")
	got, _ := m.selected()
	if got.ID != "40" {
		t.Fatalf("m is about %+v", got)
	}
	m, src := panelModel(t, 200, 30, "queue", "album")
	m = fetched(t, m)
	m = hit(t, hit(t, m, "tab"), "down")
	if got, _ := m.selected(); got.ID != "3" {
		t.Fatalf("chose %+v", got)
	}
	*src.calls = nil
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.loading != "Orion" || cmd == nil || m.source != "STRAY SHEEP" {
		t.Errorf("enter: loading %q from %q", m.loading, m.source)
	}
}

func TestClickingAPanelRowChoosesIt(t *testing.T) {
	m, _ := panelModel(t, 200, 30, "queue", "album")
	m = fetched(t, m)
	r := m.layout().extra["album"]
	next, _ := m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = next.(model)
	if m.focus != focusPanel || m.loading != "Orion" {
		t.Errorf("focus %d, loading %q", m.focus, m.loading)
	}
}

func TestEqualizerPanelTurnsItsBands(t *testing.T) {
	m, _ := panelModel(t, 200, 30, "queue", "equalizer")
	m = hit(t, m, "tab")
	m = hit(t, hit(t, m, "right"), "k")
	if m.eqSel != 1 || m.eqGains[1] != 1 {
		t.Errorf("band %d, gains %v", m.eqSel, m.eqGains)
	}
}

func TestPagePanelsGiveWayToAnOpenedPage(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "lyrics", "clock")
	m.page.open = true
	if l := m.layout(); l.extra["clock"].w > 0 && l.extra["clock"].overlaps(l.side) {
		t.Errorf("the clock stands on the page: %+v %+v", l.extra, l.side)
	}
}

func TestEqualizerPanelSaysItsMode(t *testing.T) {
	m, _ := panelModel(t, 200, 30, "queue", "equalizer")
	title := func(w int) string { return m.panelTitle("equalizer", w) }
	for _, c := range []struct {
		gains     [10]int
		auto, off bool
		want      string
	}{
		{gainsOf(t, "Flat"), false, false, "EQUALIZER · FLAT"},
		{gainsOf(t, "Rock"), true, false, "EQUALIZER · AUTO · ROCK"},
		{[10]int{1}, false, false, "EQUALIZER · CUSTOM"},
		{gainsOf(t, "Rock"), false, true, "EQUALIZER · OFF · ROCK"},
	} {
		m.eqGains, m.eqAuto, m.eqOff = c.gains, c.auto, c.off
		if got := title(60); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
		expect(t, ansi.Strip(m.View()), c.want)
	}
	// the narrowest panel still shows all of the longest
	m.eqGains, m.eqAuto, m.eqOff = gainsOf(t, "Bass Reducer"), true, true
	if got := title(panelKinds["equalizer"].w - 2); got != "EQ · OFF · AUTO · BASS REDUCER" {
		t.Errorf("narrow: %q", got)
	}
}
