package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
)

func TestHintsNameTheSongMenu(t *testing.T) {
	for _, h := range []string{transportHints(focusQueue), libraryHints} {
		if !strings.Contains(h, "m menu") {
			t.Errorf("no m menu in %q", h)
		}
	}
}

// keys goes in through Update, which routes them to whatever is open.
func keys(t *testing.T, m model, ks ...string) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range ks {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(model)
	}
	return m, cmd
}

func hotSearch(t *testing.T) model {
	m := featModel(t)
	m.searchOpen, m.sInput, m.sQuery = true, true, "hot"
	m.sRes = []engine.Track{{ID: "77", Kind: "song", Title: "Hotline", Artist: "D"}, {ID: "a1", Kind: "artist", Title: "Drake"}}
	return m
}

func TestSongMenuOnASearchResult(t *testing.T) {
	m, _ := keys(t, hotSearch(t), "down", "m")
	if m.menu == nil || m.menu.song.ID != "77" || !m.searchOpen {
		t.Fatalf("menu %+v", m.menu)
	}
	has(t, m, "Add to Library", "Hotline")
	if m, _ = keys(t, m, "esc"); m.menu != nil || !m.searchOpen {
		t.Fatal("esc closes the menu and leaves the search")
	}
	// on an artist there is no menu, and in the input m is a letter
	if m, _ = keys(t, m, "down", "m"); m.menu != nil {
		t.Fatal("an artist has no song menu")
	}
	if m, _ = keys(t, hotSearch(t), "m"); m.menu != nil || m.sQuery != "hotm" {
		t.Fatalf("typing: %q", m.sQuery)
	}
}

func right(m model, x, y int) model {
	next, _ := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonRight, Action: tea.MouseActionPress})
	return next.(model)
}

func TestRightClickOpensTheSongMenu(t *testing.T) {
	m := featModel(t)
	x, y := find(t, m, "Track03")
	got := right(m, x, y)
	if got.menu == nil || got.menu.song.Title != "Track03" || got.selIdx != 3 || got.loading != "" {
		t.Fatalf("queue: %+v sel %d loading %q", got.menu, got.selIdx, got.loading)
	}

	l := libModel(t, 100, 34)
	for range secSongs {
		l, _ = typeKeys(t, l, "down")
	}
	x, y = find(t, l, "Zebra")
	if got := right(l, x, y); got.menu == nil || got.menu.song.Title != "Zebra" || got.loading != "" {
		t.Fatalf("library: %+v loading %q", got.menu, got.loading)
	}

	s := hotSearch(t)
	x, y = find(t, s, "Hotline")
	if got := right(s, x, y); got.menu == nil || got.menu.song.ID != "77" || !got.searchOpen {
		t.Fatalf("search: %+v", got.menu)
	}
}

func TestPlaybackKeysWorkOverPopups(t *testing.T) {
	popups := map[string]func(m model) model{
		"song menu": func(m model) model { m, _ = typeKeys(t, m, "m"); return m },
		"sleep":     func(m model) model { m, _ = typeKeys(t, m, "t"); return m },
		"presets":   func(m model) model { return m.openEQList() },
		"help":      func(m model) model { m.helpOpen = true; return m },
		"account":   func(m model) model { m.acctOpen = true; return m },
	}
	open := func(m model) bool {
		return m.menu != nil || m.eqPick != nil || m.helpOpen || m.acctOpen
	}
	for name, pop := range popups {
		m := pop(featModel(t))
		if !open(m) {
			t.Fatalf("%s: did not open", name)
		}
		m, cmd := keys(t, m, " ")
		if m.st.Playing || cmd == nil || !open(m) {
			t.Errorf("%s: space: playing %v, open %v", name, m.st.Playing, open(m))
		}
		if _, cmd := keys(t, m, "n"); cmd == nil {
			t.Errorf("%s: n did nothing", name)
		}
		if m, _ = keys(t, m, "q"); !m.quitOpen || open(m) {
			t.Errorf("%s: q: asking %v, still open %v", name, m.quitOpen, open(m))
		}
	}
	// a name being typed takes its letters
	m := featModel(t)
	m.menu = &popupMenu{kind: menuName}
	m, _ = keys(t, m, "n", "p", "q")
	if m.menu == nil || m.menu.name != "npq" || m.quitOpen {
		t.Fatalf("name: %+v", m.menu)
	}
}

func TestNumbersSwitchTabsAndHLMovePanes(t *testing.T) {
	m := libModel(t, 100, 34)
	at := func(keys string, level int) {
		t.Helper()
		if m, _ = typeKeys(t, m, keys); !m.lib.open || m.lib.level != level {
			t.Fatalf("%s: open %v level %d, want %d", keys, m.lib.open, m.lib.level, level)
		}
	}
	at("h", levelMenu)
	at("l", levelList)
	at("l", levelList)
	at("h", levelMenu)
	if m, _ = typeKeys(t, m, "1"); m.lib.open {
		t.Fatal("1 is the Player tab")
	}
	if m, _ = typeKeys(t, m, "l"); m.lib.open {
		t.Fatal("l no longer switches tabs")
	}
	if m, _ = typeKeys(t, m, "2"); !m.lib.open {
		t.Fatal("2 is the Library tab")
	}
	has(t, m, "1 Player", "2 Library")
}

func TestStartSectionOutsideTheLibraryIsSaid(t *testing.T) {
	got := configMistakes(strings.NewReader("[ui]\nlibrary = [\"Albums\"]\nstart_section = \"Radio\"\n"))
	if len(got) != 1 || got[0].line != 3 || !strings.Contains(got[0].problem, `"Radio" is not in library`) {
		t.Fatalf("%+v", got)
	}
	if got := configMistakes(strings.NewReader("[ui]\nstart_section = \"radio\"\nlibrary = [\"Radio\"]\n")); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestSmallGaps(t *testing.T) {
	m := featModel(t)
	m.noViz = true
	if m, _ = typeKeys(t, m, "v"); m.note != "visualizer off" {
		t.Errorf("v: %q", m.note)
	}
	m = featModel(t)
	m.helpOpen = true
	if click(m, 5, 5).helpOpen {
		t.Error("a click closes help")
	}
	m.helpOpen, m.acctOpen = false, true
	if got := click(m, 5, 5); got.acctOpen || got.acctBusy {
		t.Error("a click closes the account box and signs nobody out")
	}
	m = featModel(t)
	x, y := find(t, m, "60%")
	next, cmd := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if got := next.(model); got.st.Volume != 65 || cmd == nil {
		t.Errorf("wheel: volume %d", got.st.Volume)
	}
}

func TestResumeIsSavedAndRestoredOnce(t *testing.T) {
	m := featModel(t)
	m.resume = true
	st := m.st
	st.Authed, st.QueuePos, st.Pos = true, 2, 42*time.Second
	st.Now = st.Queue[2]
	m = feed(m, stateMsg{st: st})
	got, ok := loadResume()
	if !ok || got.Index != 2 || got.Pos != 42 || len(got.IDs) != 6 || got.IDs[2] != "3" {
		t.Fatalf("%v %+v", ok, got)
	}
	if info, err := os.Stat(resumePath()); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	// stations are not saved, and an empty queue leaves the last one be
	live := st
	live.Station, live.QueuePos = true, 4
	m = feed(m, stateMsg{st: live})
	m = feed(m, stateMsg{st: engine.State{Authed: true, QueuePos: -1}})
	if got, ok = loadResume(); !ok || got.Index != 2 {
		t.Fatalf("overwritten: %v %+v", ok, got)
	}
	if m.restoreCmd() == nil || m.restoreCmd() != nil {
		t.Error("restored once, at start")
	}
	m = feed(m, signedOutMsg{})
	if _, ok = loadResume(); ok {
		t.Error("signing out keeps the queue")
	}
	off := featModel(t)
	off = feed(off, stateMsg{st: st})
	if _, ok = loadResume(); ok || off.restoreCmd() != nil {
		t.Error("resume = false saves and restores nothing")
	}
	if !featModel(t).applySettings().resume {
		t.Error("on unless switched off")
	}
}

func lyModel(t *testing.T, synced bool) model {
	m := featModel(t)
	m.noViz = true
	m.st.Now.ID, m.lyFor = "1", "1"
	m.ly = lyrics.Lyrics{Synced: synced}
	for i := range 60 {
		at := time.Duration(-1)
		if synced {
			at = time.Duration(i) * 4 * time.Second
		}
		m.ly.Lines = append(m.ly.Lines, lyrics.Line{At: at, Text: "line" + string(rune('A'+i%26)) + string(rune('a'+i/26))})
	}
	m.st.Pos = 9 * time.Second // the third line
	return m
}

func TestLyricsAreFocusedScrolledAndSought(t *testing.T) {
	m := lyModel(t, true)
	if m, _ = typeKeys(t, m, "tab"); m.focus != focusLyrics {
		t.Fatalf("focus %d", m.focus)
	}
	m, _ = typeKeys(t, m, "down", "j")
	m, cmd := typeKeys(t, m, "enter")
	if cmd == nil || m.st.Pos != 16*time.Second {
		t.Fatalf("enter: pos %v", m.st.Pos)
	}
	if m, _ = typeKeys(t, m, "tab"); m.focus != focusPlayer {
		t.Fatalf("after the lyrics comes the transport, got %d", m.focus)
	}
	if m, _ = typeKeys(t, m, "tab"); m.focus != focusQueue {
		t.Fatalf("then the queue, got %d", m.focus)
	}

	// scrolled away, then back to the playing line after 5s
	m, _ = typeKeys(t, m, "tab")
	for range 40 {
		m, _ = typeKeys(t, m, "down")
	}
	if strings.Contains(screen(m), "lineCa") {
		t.Fatal("did not scroll")
	}
	m.t += 6
	has(t, m, "lineEa")

	m.noLyrics = true
	m.focus = focusQueue
	if m, _ = typeKeys(t, m, "tab"); m.focus != focusPlayer {
		t.Fatal("hidden lyrics are skipped")
	}
}

func TestClickingALyricLineSeeks(t *testing.T) {
	m := lyModel(t, true)
	x, y := find(t, m, "lineFa")
	if got := click(m, x, y); got.st.Pos != 20*time.Second {
		t.Fatalf("pos %v", got.st.Pos)
	}
	next, _ := m.updateMouse(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if got := next.(model); !got.lyBrowsing() || got.st.Pos != m.st.Pos {
		t.Fatal("the wheel scrolls and seeks nowhere")
	}
	u := lyModel(t, false)
	x, y = find(t, u, "lineFa")
	if got := click(u, x, y); got.st.Pos != u.st.Pos {
		t.Fatal("untimed lyrics do not seek")
	}
}

func TestSongInfoPopup(t *testing.T) {
	m := featModel(t)
	m, _ = typeKeys(t, m, "m")
	has(t, m, "Song Info")
	for i, e := range m.menu.entries(m) {
		if e.act == actInfo {
			m.menu.sel = i
		}
	}
	m, cmd := typeKeys(t, m, "enter")
	if m.menu == nil || m.menu.kind != menuInfo || cmd == nil {
		t.Fatal("no info box")
	}
	m = feed(m, songInfoMsg{id: m.menu.song.ID, info: engine.SongInfo{Album: "Views", Released: "2015-07-31", Composer: "A. Graham"}})
	has(t, m, "Album", "Views", "Released", "2015-07-31", "Composer", "A. Graham")
	if strings.Contains(screen(m), "Genre") {
		t.Error("an unknown genre has no line")
	}
	if m, _ = typeKeys(t, m, "enter"); m.menu != nil {
		t.Error("enter closes it")
	}
}
