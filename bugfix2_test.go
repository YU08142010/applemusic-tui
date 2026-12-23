package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
)

func tap(m model, keys ...string) model {
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if k == "enter" {
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		}
		m = feed(m, msg)
	}
	return m
}

func TestTypingAfterEnterIsStillTyping(t *testing.T) {
	m := featModel(t)
	m.searchOpen, m.sInput = true, true
	m = tap(m, "a", "b", "enter")
	seq := m.sSeq
	m = tap(m, "c")
	m = feed(m, searchMsg{seq: seq, res: []engine.Track{{ID: "1", Kind: "song"}}})
	m = tap(m, "m", "a")
	if m.sQuery != "abcma" || !m.sInput || m.menu != nil || !m.sBusy || len(m.curList()) != 0 {
		t.Fatalf("query %q input %v menu %v busy %v", m.sQuery, m.sInput, m.menu != nil, m.sBusy)
	}
}

func TestMenuKeepsTheChosenRow(t *testing.T) {
	m := featModel(t)
	song := engine.Track{ID: "i.1", Kind: "song"}
	m.menu = &popupMenu{kind: menuSong, song: song, playlist: "p.1"}
	rows := m.menu.entries(m)
	m.menu.sel = len(rows) - 1 // Song Info
	m.gotSongStatus(songStatusMsg{id: "i.1", playlist: m.menu.playlist, own: true, status: engine.SongStatus{InLibrary: true, LibraryID: "i.1"}})
	if got := m.menu.entries(m)[m.menu.sel].act; got != actInfo {
		t.Fatalf("chosen row became %d", got)
	}
}

func TestResumeOutlastsAReconnectButNotASignOut(t *testing.T) {
	m := featModel(t)
	m.resume, m.restored = true, true
	os.MkdirAll(configDir(), 0o755)
	os.WriteFile(resumePath(), []byte(`{"ids":["1"],"index":0,"pos":3}`), 0o600)
	defer os.Remove(resumePath())
	next, _ := m.reconnect("lost")
	if _, ok := loadResume(); !ok || next.(model).restored {
		t.Fatalf("after a lost session: kept %v, restored %v", ok, next.(model).restored)
	}
	next, _ = m.Update(signedOutMsg{})
	if _, ok := loadResume(); ok {
		t.Fatal("kept after signing out")
	}
	_ = next
}

func TestQuitDialogIsOnTop(t *testing.T) {
	for name, open := range map[string]func(*model){
		"eq": func(m *model) { m.eqOpen = true },
		"bio": func(m *model) {
			m.bioOpen, m.artist = true, &artistView{page: engine.ArtistPage{Bio: strings.Repeat("word ", 900)}}
		},
	} {
		m := featModel(t)
		open(&m)
		m = tap(m, "q")
		if !strings.Contains(screen(m), "Quit amtui?") {
			t.Errorf("%s hides the question", name)
		}
		box := m.quitDialog()
		x, y := dialogOrigin(m.w, m.h, box)
		x += dialogButtonX(quitButtons) + width(quitButtons[0]) + dialogGap + 1
		m = feed(m, tea.MouseMsg{X: x, Y: y + dialogButtonRow, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		if m.quitOpen {
			t.Errorf("%s: Cancel cannot be clicked", name)
		}
	}
}

func TestPausedSongIsNotSentAsPlaying(t *testing.T) {
	m := scrobbleModel(song)
	m.st.Playing = false
	if m.advanceScrobble(frame) != nil {
		t.Fatal("told Last.fm about a stopped song")
	}
	time.Sleep(5 * time.Millisecond)
	before := time.Now()
	m.st.Playing = true
	if m.advanceScrobble(frame) == nil || m.scrStart.Before(before) {
		t.Fatal("not started when it began to play")
	}
}

func TestRecentSongsAreAskedForStars(t *testing.T) {
	m := featModel(t)
	m.lib.lists[secRecent] = []libEntry{{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: "r9", Kind: "song"}}}}
	m.askFavorites()
	if !m.favAsked["r9"] {
		t.Fatal("not asked")
	}
}

func TestShortCodeIsNotSent(t *testing.T) {
	m := featModel(t)
	m.phase = phaseBoot
	reply := make(chan []byte, 1)
	m = feed(m, signMsg{engine.SignInPrompt{Step: engine.StepCode}, reply})
	m = signKeys(m, typed("123"), signEnter)
	if len(reply) != 0 || m.form == nil {
		t.Fatal("half a code was sent")
	}
	signKeys(m, typed("456"), signEnter)
	if got := string(<-reply); got != "123456" {
		t.Fatalf("%q", got)
	}
}

func TestOnlyLyricTextSeeks(t *testing.T) {
	m := lyricsModel(t)
	lay := m.layout()
	y := tabBarH + lay.vh + 2
	border := tea.MouseMsg{X: lay.leftW, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	if _, cmd, _ := m.lyricsMouse(border, lay); cmd != nil {
		t.Error("the border seeks")
	}
	border.X = m.w - 4
	if _, cmd, _ := m.lyricsMouse(border, lay); cmd == nil {
		t.Error("a line does not seek")
	}
	m.art = testImage() // no cover in the panel: the lines start at its edge
	border.X = lay.leftW + 2
	if _, cmd, _ := m.lyricsMouse(border, lay); cmd == nil {
		t.Error("the start of a line does not seek")
	}
}

func TestHiddenQueueRowsDoNotPlay(t *testing.T) {
	m := featModel(t)
	m.st.Queue = []engine.Track{{ID: "1", Title: "One"}, {ID: "2", Title: "Two"}}
	m.loading, m.loadHideQueue, m.loadStart = "x", true, m.t
	lay := m.layout()
	_, cmd := m.click(tea.MouseMsg{X: 3, Y: lay.queueTop() + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, lay, true)
	if cmd != nil {
		t.Error("click")
	}
	m.focus, m.selIdx = focusQueue, 1
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Error("enter")
	}
}

func TestSecondPlayerSaysSo(t *testing.T) {
	// covered in the engine; this keeps the README honest about the profile
	b, _ := os.ReadFile(filepath.Join("README.md"))
	if strings.Contains(string(b), "verbose logging") {
		t.Error("README promises logging that is not there")
	}
}

func testImage() image.Image { return image.NewRGBA(image.Rect(0, 0, 64, 64)) }

func lyricsModel(t *testing.T) model {
	m := featModel(t)
	m.st.Dur, m.st.QueuePos = 200*time.Second, 0
	m.ly.Synced = true
	for i := range 40 {
		m.ly.Lines = append(m.ly.Lines, lyrics.Line{At: time.Duration(i) * 5 * time.Second, Text: "line"})
	}
	return m
}
