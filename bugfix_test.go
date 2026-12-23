package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/YU08142010/applemusic-tui/engine"
)

// Whatever was open when the session was lost, what is typed on the sign-in
// form goes to the form and nowhere else.
func TestSignInFormGetsEveryKey(t *testing.T) {
	opened := map[string]func(*model){
		"search":   func(m *model) { m.searchOpen, m.sInput = true, true },
		"quit":     func(m *model) { m.quitOpen = true },
		"presets":  func(m *model) { i := 0; m.eqPick = &i },
		"eq":       func(m *model) { m.eqOpen = true },
		"help":     func(m *model) { m.helpOpen = true },
		"account":  func(m *model) { m.acctOpen = true },
		"mistakes": func(m *model) { m.mistakes = []configMistake{{}} },
	}
	for name, open := range opened {
		for _, reconnected := range []bool{true, false} {
			m := featModel(t)
			m.askCh = make(chan signMsg)
			if reconnected {
				open(&m)
				next, _ := m.reconnect("again")
				m = next.(model)
			} else {
				m.phase = phaseBoot
				open(&m) // an overlay a later change forgets to close
			}
			reply := make(chan []byte, 1)
			m = feed(m, signMsg{engine.SignInPrompt{Step: engine.StepPassword}, reply})
			has(t, m, signLabels[engine.StepPassword])
			m = signKeys(m, typed("secret"), signEnter)
			select {
			case got := <-reply:
				if string(got) != "secret" {
					t.Errorf("%s %v: sent %q", name, reconnected, got)
				}
			default:
				t.Errorf("%s %v: the form got no answer", name, reconnected)
			}
			if m.sQuery != "" || strings.Contains(screen(m), "secret") {
				t.Errorf("%s %v: typed text left behind", name, reconnected)
			}
		}
	}
}

func TestReconnectForgetsTheAccount(t *testing.T) {
	m := featModel(t)
	m.favs, m.favAsked = map[string]bool{"1": true}, map[string]bool{"1": true}
	m.lib.open, m.lib.sec = true, secAlbums
	m.lib.lists[secAlbums] = []libEntry{{}}
	m.lib.loaded[secAlbums] = true
	m.searchOpen, m.sQuery, m.sRes = true, "old", []engine.Track{{ID: "9"}}
	m.artist = &artistView{}
	next, _ := m.Update(signedOutMsg{})
	m = next.(model)
	if m.favs != nil || m.favAsked != nil || m.lib.lists[secAlbums] != nil || m.lib.loaded[secAlbums] ||
		m.sQuery != "" || m.sRes != nil || m.searchOpen || m.artist != nil {
		t.Errorf("kept: favs %v lib %v search %q %v", m.favs, m.lib.lists[secAlbums], m.sQuery, m.sRes)
	}
	if !m.lib.open || m.lib.sec != secAlbums {
		t.Error("lost the place in the app")
	}
}

func TestSleepTimerOutlastsAReconnect(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := timeNow
	timeNow = func() time.Time { return now }
	defer func() { timeNow = old }()
	back := func(m model) model {
		next, _ := m.reconnect("again")
		m = next.(model)
		m = feed(m, tickMsg(now))
		m.phase, m.eng = phaseReady, &engine.Engine{}
		return feed(m, tickMsg(now))
	}
	playing := func(m model, id string, pos time.Duration) model {
		return feed(m, stateMsg{st: engine.State{Authed: true, Playing: true, Now: engine.Track{ID: id},
			Pos: pos, Dur: time.Minute, QueuePos: -1}})
	}

	m := featModel(t)
	m.setSleep(-1)
	m = back(m)
	if m.sleepSong == "" {
		t.Fatal("end of song was dropped")
	}
	m = playing(m, "7", 0)
	m = feed(m, tickMsg(now))
	if !m.st.Playing {
		t.Fatal("paused at once")
	}
	m = playing(m, "7", time.Minute-100*time.Millisecond)
	m = feed(m, tickMsg(now))
	if m.st.Playing || m.sleepSong != "" {
		t.Error("the song ran on")
	}

	m = featModel(t)
	m.setSleep(15)
	m = back(m)
	now = now.Add(16 * time.Minute)
	m = feed(m, tickMsg(now))
	if m.sleepAt.IsZero() {
		t.Fatal("dropped before the player was heard from")
	}
	m = playing(m, "7", 0)
	m = feed(m, tickMsg(now))
	if m.st.Playing || !m.sleepAt.IsZero() {
		t.Error("did not pause what was playing")
	}
}

func TestFailedFavoriteCheckIsTriedAgain(t *testing.T) {
	m := featModel(t)
	if m.askFavorites() == nil {
		t.Fatal("nothing asked")
	}
	var ids []string
	for id := range m.favAsked {
		ids = append(ids, id)
	}
	m = feed(m, favoritesFailedMsg{ids})
	if m.askFavorites() != nil {
		t.Error("asked again at once")
	}
	m.t += retryAfter
	if m.askFavorites() == nil {
		t.Error("never asked again")
	}
}

func TestLateFavoritesLeaveARemovedStarOff(t *testing.T) {
	m := featModel(t)
	m.setStar("1", false)
	m = feed(m, favoritesMsg{ids: []string{"1", "2"}})
	if m.favs["1"] || !m.favs["2"] {
		t.Errorf("stars %v", m.favs)
	}
}

func TestNoSongMenuForALiveStation(t *testing.T) {
	m := featModel(t)
	m.st.Live, m.st.Now = true, engine.Track{ID: "ra.1", Title: "Apple Music 1"}
	m.focus = focusPlayer
	if m, _ = typeKeys(t, m, "m"); m.menu != nil {
		t.Error("menu for the station playing")
	}
	m.st.Live, m.focus = false, focusQueue
	m.st.Queue[0] = engine.Track{ID: "ra.2", Kind: "station"}
	m.selIdx = 0
	if m, _ = typeKeys(t, m, "m"); m.menu != nil {
		t.Error("menu for a station")
	}
}

func TestFailedChartCoverIsTriedAgain(t *testing.T) {
	m := chartsModel(t, 160, 45)
	m.lib.covers = map[string]image.Image{}
	if m.chartCovers() == nil {
		t.Fatal("nothing asked")
	}
	for id := range m.lib.covers {
		m = feed(m, chartCoverMsg{id: id})
	}
	if m.chartCovers() != nil {
		t.Error("asked again at once")
	}
	m.t += retryAfter
	if m.chartCovers() == nil {
		t.Error("never asked again")
	}
}
