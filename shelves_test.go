package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func body(m model, name string, w, h int) string { return ansi.Strip(m.panelBody(name, w, h)) }

func expect(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestPanelsAboutTheSong(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "credits", "editorial", "discography")
	m = fetched(t, m)
	expect(t, body(m, "credits", 60, 12), "PERFORMING ARTISTS", "米津玄師", "Vocals, Songwriter")
	expect(t, body(m, "editorial", 60, 30), "STRAY SHEEP", "解説", "The end.")
	expect(t, body(m, "discography", 60, 12), "LOST CORNER", "2024", "Plazma", "2025")
	// nothing of the song before is left for the next one
	m.st.Now.ID = "2"
	m.panelFetch()
	for _, name := range []string{"credits", "editorial", "discography"} {
		if got := body(m, name, 60, 12); !strings.Contains(got, "loading") {
			t.Errorf("%s kept:\n%s", name, got)
		}
	}
	m.st.Live = true
	for _, name := range []string{"credits", "editorial", "discography"} {
		expect(t, body(m, name, 60, 12), "LIVE")
	}
}

func TestLongTextScrolls(t *testing.T) {
	m, _ := panelModel(t, 200, 26, "queue", "credits")
	m = fetched(t, m)
	m = hit(t, m, "tab")
	r := m.layout().extra["credits"]
	before := body(m, "credits", r.w-2, r.h-2)
	m = hit(t, m, "down")
	m = hit(t, m, "down")
	if body(m, "credits", r.w-2, r.h-2) == before {
		t.Error("↓ did not scroll")
	}
	for range 60 {
		m = hit(t, m, "down")
	}
	expect(t, body(m, "credits", r.w-2, r.h-2), "Player 19")
	m = hit(t, m, "k")
	if strings.Contains(body(m, "credits", r.w-2, r.h-2), "Player 19") {
		t.Error("held past the end")
	}
	m = hit(t, m, "enter") // nothing to play
	if m.loading != "" {
		t.Errorf("loading %q", m.loading)
	}
}

func TestRecentlyAddedPanel(t *testing.T) {
	m, src := panelModel(t, 200, 40, "queue", "recently_added")
	m = fetched(t, m)
	expect(t, body(m, "recently_added", 50, 10), "Added Album")
	*src.calls = nil
	_, cmd := m.activate("recently_added", 0)
	cmd()
	if got := strings.Join(*src.calls, ","); got != "album l.1" {
		t.Errorf("asked %s", got)
	}
}

func TestShufflePickAnotherAndPlay(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "shuffle_pick")
	m = fetched(t, m)
	m = hit(t, m, "tab")
	first, ok := m.panelTrack()
	if !ok {
		t.Fatal("nothing picked")
	}
	m = hit(t, m, "down")
	second, _ := m.panelTrack()
	if first.ID == second.ID {
		t.Errorf("picked %s again", first.Title)
	}
	expect(t, body(m, "shuffle_pick", 50, 10), second.Title)
	r := m.layout().extra["shuffle_pick"]
	next, _ := m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + r.h - 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := next.(model).loading; got != second.Title {
		t.Errorf("click plays %q, want %q", got, second.Title)
	}
}

// hear plays a song for a time, one second at a time.
func hear(m *model, id, title, artist string, seconds int) {
	m.st.Now = engine.Track{ID: id, Title: title, Artist: artist, Duration: time.Hour}
	for range seconds {
		m.listen(time.Second)
	}
}

func clockAt(t *testing.T, day time.Time) func(int) {
	old := timeNow
	t.Cleanup(func() { timeNow = old })
	at := day
	timeNow = func() time.Time { return at }
	return func(days int) { at = at.AddDate(0, 0, days) }
}

func TestTheRecordOverDays(t *testing.T) {
	pass := clockAt(t, time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local))
	m, _ := panelModel(t, 200, 40, "heatmap", "most_played", "stats", "rediscover")
	hear(&m, "1", "Lemon", "米津玄師", 100)
	hear(&m, "2", "Фонарь", "Кино", 40)
	pass(1)
	hear(&m, "1", "Lemon", "米津玄師", 7200)
	hear(&m, "3", "skipped", "nobody", 5)
	m.saveStats()
	info, err := os.Stat(statsFile())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stats file %v %v", info, err)
	}
	// read again, as after a restart
	m.pn = nil
	m.panelFetch()
	expect(t, body(m, "most_played", 50, 12), "2× Lemon", "1× Фонарь")
	if strings.Contains(body(m, "most_played", 50, 12), "skipped") {
		t.Error("counted a skipped song")
	}
	top := body(m, "most_played", 50, 12)
	expect(t, top, "米津玄師", "2h 01m", "Кино")
	if strings.LastIndex(top, "米津玄師") > strings.LastIndex(top, "Кино") {
		t.Errorf("order:\n%s", top)
	}
	expect(t, body(m, "stats", 40, 10), "2 days", "best 2", "listened", "songs")
	expect(t, body(m, "heatmap", 60, 10), "Mar", "Mon")
	if got := m.pn.stats; int(got.Seconds) != 7205 || got.Songs != 1 {
		t.Errorf("today %+v", got)
	}
	// a day with nothing keeps the streak until it is over
	pass(1)
	m.pn = nil
	expect(t, body(m, "stats", 40, 10), "2 days")
	pass(1)
	expect(t, body(m, "stats", 40, 10), "0 days", "best 2")
	// not heard for a month: worth another listen
	m.panelFetch()
	expect(t, body(m, "rediscover", 50, 10), "nothing")
	pass(40)
	m.panelFetch()
	expect(t, body(m, "rediscover", 50, 10), "Lemon")
	if strings.Contains(body(m, "rediscover", 50, 10), "Фонарь") {
		t.Error("heard once is not a favourite")
	}
	next, _ := m.activate("rediscover", 0)
	if got := next.(model).loading; got != "Lemon" {
		t.Errorf("enter plays %q", got)
	}
	next, _ = m.Update(signedOutMsg{})
	if s := next.(model).pn.stats; len(s.Played) != 0 || len(s.Days) != 0 || len(s.Totals) != 0 {
		t.Errorf("kept after signing out: %+v", s)
	}
}

func TestTheRecordIsBounded(t *testing.T) {
	clockAt(t, time.Date(2026, 3, 1, 12, 0, 0, 0, time.Local))
	s := dayStats{Days: map[string]float64{}, Totals: map[string]float64{}, Played: map[string]*playedSong{}}
	for i := range 5000 {
		s.Days[time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, i).Format(time.DateOnly)] = 60
		s.Totals[fmt.Sprint("artist", i)] = float64(i)
		s.Played[fmt.Sprint(i)] = &playedSong{Count: i, Last: "2026-01-01"}
	}
	s.trim()
	if len(s.Days) > keptDays || len(s.Totals) > keptArtists || len(s.Played) > keptSongs {
		t.Errorf("%d days, %d artists, %d songs", len(s.Days), len(s.Totals), len(s.Played))
	}
	if s.Totals["artist4999"] == 0 || s.Played["4999"] == nil {
		t.Error("dropped the most heard")
	}
}

func TestLogoPanelIsTheBannerArt(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "logo")
	const whole = `__ _ _ __  _ __ | | ___ _ __ ___  _   _  ___(_) ___`
	const short = `__ _ _ __ ___ | |_ _   _(_)`
	wide := body(m, "logo", 90, 9)
	expect(t, wide, whole, `_____ | __| | | | |`)
	stacked := body(m, "logo", 60, 14)
	expect(t, stacked, whole, `|_____|| |_| |_| | |`)
	for _, l := range strings.Split(stacked, "\n") {
		if strings.Contains(l, whole) && strings.Contains(l, "_____") {
			t.Error("not stacked")
		}
	}
	expect(t, body(m, "logo", 40, 9), short, `\__,_|_| |_| |_|\__|\__,_|_|`)
	// too low for two parts, so the short name
	expect(t, body(m, "logo", 60, 9), short)
	for _, size := range [][2]int{{16, 5}, {20, 9}, {40, 4}} {
		if got := body(m, "logo", size[0], size[1]); !strings.Contains(got, "amtui") {
			t.Errorf("%v: no plain name in:\n%s", size, got)
		}
	}
	for _, size := range [][2]int{{16, 5}, {29, 6}, {40, 9}, {60, 14}, {90, 9}} {
		for _, l := range strings.Split(body(m, "logo", size[0], size[1]), "\n") {
			if width(l) > size[0] {
				t.Errorf("%v: %q is too wide", size, l)
			}
		}
	}
}

func TestMostPlayedHasSongsAndArtistsAndItsRowsPlay(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "most_played")
	hear(&m, "1", "Lemon", "米津玄師", 100)
	hear(&m, "2", "Фонарь", "Кино", 40)
	m.st.Now = engine.Track{}
	m.panelFetch()
	r := m.layout().extra["most_played"]
	got := body(m, "most_played", r.w-2, r.h-2)
	expect(t, got, "1× Lemon", "1× Фонарь", "Кино", "1m")
	// a click below the songs, on the artists, plays nothing
	next, _ := m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + r.h - 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if l := next.(model).loading; l != "" {
		t.Errorf("an artist row plays %q", l)
	}
	next, _ = m.Update(tea.MouseMsg{X: r.x + 3, Y: r.y + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if l := next.(model).loading; l == "" {
		t.Error("the first song does not play")
	}
}
