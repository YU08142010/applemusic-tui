package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func featModel(t *testing.T) model {
	ascii(t)
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	m := mouseModel(100, 34, 6)
	m.eng = &engine.Engine{}
	for i := range m.st.Queue {
		m.st.Queue[i].ID = string(rune('1' + i))
	}
	m.st.Now, m.st.Playing, m.st.Volume = m.st.Queue[0], true, 60
	return m
}

func pressType(m model, t tea.KeyType) (model, tea.Cmd) {
	next, cmd := m.Update(tea.KeyMsg{Type: t})
	return next.(model), cmd
}

func screen(m model) string { return ansi.Strip(m.View()) }

func has(t *testing.T, m model, want ...string) {
	t.Helper()
	v := screen(m)
	for _, w := range want {
		if !strings.Contains(v, w) {
			t.Fatalf("no %q on\n%s", w, v)
		}
	}
}

func TestSongMenu(t *testing.T) {
	m := featModel(t)
	m.selIdx = 2
	m, cmd := typeKeys(t, m, "m")
	if cmd == nil {
		t.Fatal("the song's state was not asked for")
	}
	has(t, m, "Track02", "Add to Library", "★ Favorite", "Add to Playlist…", "Start Station")
	m = feed(m, songStatusMsg{id: "3", status: engine.SongStatus{InLibrary: true, Favorite: true}})
	has(t, m, "✓ In Library", "Unfavorite")
	if !m.favs["3"] {
		t.Error("the star was not remembered")
	}
	m, cmd = typeKeys(t, m, "down", "enter")
	if m.menu != nil || cmd == nil || m.favs["3"] {
		t.Errorf("unfavorite: menu %v, star %v", m.menu, m.favs["3"])
	}
	// adding what is there already does nothing
	m, _ = typeKeys(t, m, "m")
	m = feed(m, songStatusMsg{id: "3", status: engine.SongStatus{InLibrary: true}})
	if m, cmd = typeKeys(t, m, "enter"); cmd != nil || m.menu == nil {
		t.Error("added again")
	}
	if m, _ = typeKeys(t, m, "esc"); m.menu != nil {
		t.Error("esc should close")
	}
}

func TestAddToPlaylistAndNameANewOne(t *testing.T) {
	m := featModel(t)
	m, cmd := typeKeys(t, m, "m", "down", "down", "enter")
	if cmd == nil {
		t.Fatal("playlists were not asked for")
	}
	m = feed(m, playlistsMsg{items: []engine.Track{{ID: "p.1", Title: "Night Drive", Kind: "playlist"}}})
	has(t, m, "+ New Playlist", "Night Drive")
	n, cmd := typeKeys(t, m, "down", "enter")
	if n.menu != nil || cmd == nil || !strings.Contains(n.note, "Night Drive") {
		t.Errorf("add: %v %q", n.menu, n.note)
	}
	m, _ = typeKeys(t, m, "enter")
	// an input method sends several characters at once, and q and m are text here
	for _, s := range []string{"夜の", "q", "m"} {
		m = feed(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	}
	m = feed(m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	m, _ = pressType(m, tea.KeyBackspace)
	has(t, m, "夜の")
	if m.menu == nil || m.menu.name != "夜のqm" || m.quitOpen {
		t.Fatalf("name %+v", m.menu)
	}
	m.View()
	if on, x, y := m.menuCursor(); !on || x <= 0 || y <= 0 {
		t.Error("no cursor for the input method")
	}
	m, cmd = typeKeys(t, m, "enter")
	if m.menu != nil || cmd == nil || !strings.Contains(m.note, "夜のqm") {
		t.Errorf("create: %v %q", m.menu, m.note)
	}
}

func TestMenuTakesClicks(t *testing.T) {
	m := featModel(t)
	m, _ = typeKeys(t, m, "m")
	x, y := find(t, m, "Add to Playlist")
	if m = click(m, x, y); m.menu == nil || m.menu.kind != menuPlaylists {
		t.Fatalf("click: %+v", m.menu)
	}
	if m = click(m, 0, 0); m.menu != nil {
		t.Error("a click outside should close")
	}
}

func TestStars(t *testing.T) {
	m := featModel(t)
	cmd := m.askFavorites()
	if cmd == nil {
		t.Fatal("nothing asked")
	}
	if m.askFavorites() != nil {
		t.Error("asked twice")
	}
	m = feed(m, favoritesMsg{ids: []string{"1", "2"}})
	m.st.Queue[1].Explicit = true
	has(t, m, "Track00 ★", "Track01 "+explicitMark+" ★")
	if strings.Contains(screen(m), "Track02 ★") {
		t.Error("starred too many")
	}
	m.st.Queue[0].Title = strings.Repeat("long title ", 9)
	m.st.Now = m.st.Queue[0]
	m.stillTitles = true
	frameFits(t, m)
	has(t, m, "… ★")
	m.stillTitles = false
	has(t, m, "★")
}

func TestShiftArrowsMoveTheUpcomingSong(t *testing.T) {
	m := featModel(t)
	m.st.QueuePos, m.selIdx = 1, 3
	m.st.Queue[2].Next = true
	ids := func() (s string) {
		for _, q := range m.st.Queue {
			s += q.ID
			if q.Next {
				s += "+"
			}
		}
		return s
	}
	// at the edge of a part it changes parts first, and then places
	m, cmd := pressType(m, tea.KeyShiftUp)
	if cmd == nil || ids() != "123+4+56" || m.selIdx != 3 {
		t.Fatalf("into Playing Next: %s sel %d", ids(), m.selIdx)
	}
	if m, cmd = pressType(m, tea.KeyShiftUp); cmd == nil || ids() != "124+3+56" || m.selIdx != 2 {
		t.Fatalf("up: %s sel %d", ids(), m.selIdx)
	}
	if m, cmd = pressType(m, tea.KeyShiftUp); cmd != nil || m.selIdx != 2 {
		t.Error("moved above the playing song")
	}
	m.selIdx = 0
	if _, cmd = pressType(m, tea.KeyShiftDown); cmd != nil {
		t.Error("moved a song already played")
	}
}

func TestSleepTimer(t *testing.T) {
	m := featModel(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := timeNow
	timeNow = func() time.Time { return now }
	defer func() { timeNow = old }()
	m, _ = typeKeys(t, m, "t")
	has(t, m, "Off", "15 min", "30 min", "End of song")
	m, _ = typeKeys(t, m, "down", "enter")
	has(t, m, "sleep 15:00")
	m = feed(m, tickMsg(now.Add(14*time.Minute)))
	if !m.st.Playing {
		t.Fatal("paused early")
	}
	now = now.Add(15 * time.Minute)
	m = feed(m, tickMsg(now))
	if m.st.Playing || !m.sleepAt.IsZero() {
		t.Fatal("did not pause")
	}
	m.st.Playing = true
	m, _ = typeKeys(t, m, "t", "down", "down", "down", "enter")
	has(t, m, "sleep: end of song")
	m.st.Pos = m.st.Dur - 200*time.Millisecond
	m = feed(m, tickMsg(now))
	if m.st.Playing || m.sleepSong != "" {
		t.Error("the song ran on")
	}
}

func TestMute(t *testing.T) {
	m := featModel(t)
	m, cmd := typeKeys(t, m, "M")
	if cmd == nil || m.st.Volume != 0 {
		t.Fatalf("volume %d", m.st.Volume)
	}
	has(t, m, "vol muted")
	if m, _ = typeKeys(t, m, "M"); m.st.Volume != 60 {
		t.Errorf("volume %d", m.st.Volume)
	}
}

func TestNotifiesOnANewSong(t *testing.T) {
	m := featModel(t)
	var sent []string
	old := notifySend
	notifySend = func(title, body, art string) { sent = append(sent, title+"|"+body) }
	defer func() { notifySend = old }()
	m.notify = true
	run := func() {
		if cmd := m.notifyCmd(); cmd != nil {
			cmd()
		}
	}
	m.st.Now.Art = ""
	run()
	run()
	if !slices.Equal(sent, []string{"Track00|Artist"}) {
		t.Errorf("sent %q", sent)
	}
	m.notify = false
	m.st.Now = m.st.Queue[1]
	run()
	if len(sent) != 1 {
		t.Error("sent while off")
	}
	m.cfg = map[string]string{}
	if !m.applySettings().notify {
		t.Error("on by default")
	}
	m.cfg["ui.notify"] = "false"
	if m.applySettings().notify || configProblem("ui.notify", "false") != "" {
		t.Error("cannot turn off")
	}
}

func TestStoreSections(t *testing.T) {
	m := libModel(t, 100, 34)
	for _, name := range []string{"Recently Played", "Radio", "Charts"} {
		has(t, m, name)
	}
	m = feed(m, libraryListMsg{sec: secRadio, items: []engine.LibraryItem{
		{Track: engine.Track{ID: "ra.1", Title: "Apple Music 1", Kind: "station"}, Group: "Live"}}})
	x, y := find(t, m, "Radio")
	m = click(m, x, y)
	m, _ = typeKeys(t, m, "enter")
	has(t, m, "Live", "Apple Music 1")
	if !m.playsOnEnter() {
		t.Error("a station plays")
	}
	m, cmd := typeKeys(t, m, "enter")
	if cmd == nil || m.loading != "Apple Music 1" || m.source != "Apple Music 1" {
		t.Fatalf("station: %q %q", m.loading, m.source)
	}

	// a chart's songs queue without the albums listed under them
	m = libModel(t, 100, 34)
	m = feed(m, libraryListMsg{sec: secCharts, items: []engine.LibraryItem{
		{Track: engine.Track{ID: "1", Title: "Hit", Kind: "song"}, Group: "Songs"},
		{Track: engine.Track{ID: "2", Title: "Big Album", Kind: "album"}, Group: "Albums"}}})
	x, y = find(t, m, "Charts")
	m = click(m, x, y)
	m, _ = typeKeys(t, m, "enter")
	if list := songsOnly(m.lib.entries(), 0); len(list) != 1 {
		t.Errorf("queued %d", len(list))
	}
}

func TestLiveStationOnTheTransport(t *testing.T) {
	m := featModel(t)
	m.st.Live, m.st.Dur, m.st.Pos = true, 0, 5*time.Second
	m.st.Queue = m.st.Queue[:1]
	m.source = "Apple Music 1"
	has(t, m, "LIVE")
	if strings.Contains(m.queueTitle(), "left") {
		t.Error(m.queueTitle())
	}
	if _, cmd := m.seek(time.Second); cmd != nil {
		t.Error("a live station cannot be sought")
	}
}

func TestFailedActionsSayWhy(t *testing.T) {
	m := featModel(t)
	m = feed(m, noteMsg("Forbidden"))
	has(t, m, "Forbidden")
	m = feed(m, stationMsg{err: errors.New("no station for this song")})
	has(t, m, "no station for this song")
}

// The state read when the menu opens can arrive after a choice was made, and
// says what was true before it.
func TestALateStatusLeavesTheStarAlone(t *testing.T) {
	m := featModel(t)
	m, _ = typeKeys(t, m, "m", "down", "enter")
	m = feed(m, songStatusMsg{id: "1"})
	if !m.favs["1"] {
		t.Error("the star went out")
	}
}

func TestALongNoteIsCutNotDropped(t *testing.T) {
	m := featModel(t)
	m.st.Now.Title = strings.Repeat("long ", 30)
	m.w = 70
	m = feed(m, scrobbleMsg("Apple refused the request for a reason that takes many words to say (403)"))
	has(t, m, "Apple refused")
}

func TestPopupClicksLandOnTheRowClicked(t *testing.T) {
	m := featModel(t)
	g, _ := typeKeys(t, m, "g")
	x, y := find(t, g, "Go to Album")
	next, _ := g.clickGoMenu(x, y)
	if after := next.(model); after.goMenu != nil || !strings.Contains(after.note, "opening") {
		t.Fatalf("%+v %q", after.goMenu, after.note)
	}
	for row, label := range goChoices {
		x, y := find(t, g, label)
		_, cmd := g.clickGoMenu(x, y)
		_, top := dialogOrigin(g.w, g.h, g.goMenuBox())
		if cmd == nil || y-top-goMenuRow != row {
			t.Errorf("%s: row %d", label, y-top-goMenuRow)
		}
	}
	s, _ := typeKeys(t, m, "t")
	x, y = find(t, s, "30 min")
	if s = click(s, x, y); s.menu != nil || s.sleepAt.IsZero() {
		t.Error("sleep row")
	}
	eq := m.openEQList()
	x, y = find(t, eq, eq.eqChoices()[5].name+" ")
	if eq = click(eq, x, y); eq.eqPick != nil || eq.eqGains != m.eqChoices()[5].gains {
		t.Errorf("equalizer list row: %v", eq.eqGains)
	}
}
