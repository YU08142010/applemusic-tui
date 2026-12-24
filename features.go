package main

// Stars on favorite songs, moving songs in the queue, mute, the sleep timer,
// stations and the notification for a new song.

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

const favoriteMark = "★"

// marks is what follows the title of a song: E, then the star.
func (m model) marks(id string, isExplicit bool) string {
	out := explicit(isExplicit)
	if m.favs[id] {
		// a font may draw the star two cells wide, over the space after it
		out += " " + colored(accentHi, false, favoriteMark) + " "
	}
	return out
}

type (
	favoritesMsg       struct{ ids []string }
	favoritesFailedMsg struct{ ids []string }
)

// retryAfter is the seconds before a request that failed is made again.
const retryAfter = 30

func (m *model) favoritesFailed(msg favoritesFailedMsg) {
	for _, id := range msg.ids {
		delete(m.favAsked, id)
	}
	m.favWait = m.t + retryAfter
}

// askFavorites asks, once for each song, about the songs in the lists at hand.
func (m *model) askFavorites() tea.Cmd {
	if m.t < m.favWait {
		return nil
	}
	var ids []string
	take := func(t engine.Track) {
		if t.ID == "" || m.favAsked[t.ID] || (t.Kind != "" && t.Kind != "song") {
			return
		}
		if m.favAsked == nil {
			m.favAsked = map[string]bool{}
		}
		m.favAsked[t.ID] = true
		ids = append(ids, t.ID)
	}
	take(m.st.Now)
	for _, t := range m.st.Queue {
		take(t)
	}
	lists := [][]libEntry{m.lib.lists[secSongs], m.lib.lists[secRecent], m.lib.tracks, m.page.tracks}
	if m.pn != nil {
		for _, s := range m.pn.slots {
			lists = append(lists, s.items)
		}
	}
	for _, list := range lists {
		for _, e := range list {
			take(e.Track)
		}
	}
	if m.artist != nil {
		for _, t := range m.artist.page.TopSongs {
			take(t)
		}
	}
	eng := m.eng
	if len(ids) == 0 || eng == nil {
		return nil
	}
	return func() tea.Msg {
		favs, err := eng.Favorites(ids)
		if err != nil {
			return favoritesFailedMsg{ids} // no banner for something not asked for
		}
		return favoritesMsg{favs}
	}
}

func (m *model) setStar(id string, on bool) {
	if m.favs == nil {
		m.favs = map[string]bool{}
	}
	m.favs[id] = on
}

func (m *model) gotFavorites(msg favoritesMsg) {
	for _, id := range msg.ids {
		// what was set since the question went out is newer than the answer
		if _, set := m.favs[id]; !set {
			m.setStar(id, true)
		}
	}
}

// moveQueued is Shift+↑↓ on the queue: a song yet to play changes places with
// its neighbour. At the edge of Playing Next, or of what was added last, it
// first goes over the edge where it stands.
func (m model) moveQueued(step int) (model, tea.Cmd) {
	i, q := m.selIdx, m.st.Queue
	j := i + step
	if m.lib.open || m.pageHasKeys() || m.focus != focusQueue ||
		min(i, j) <= m.st.QueuePos || max(i, j) >= len(q) {
		return m, nil
	}
	eng, id := m.eng, m.kar.engineID(i, q[i].ID)
	q = slices.Clone(q)
	if q[i].Next != q[j].Next || q[i].Last != q[j].Last {
		q[i].Next, q[i].Last = q[j].Next, q[j].Last // over the edge of a part
	} else {
		q[i], q[j] = q[j], q[i]
		m.selIdx = j
	}
	m.st.Queue = q
	return m, doCmd(func() error { return eng.MoveInQueue(i, j, id) })
}

// toggleMute is M.
func (m model) toggleMute() (model, tea.Cmd) {
	switch {
	case m.sysOK && m.sysMuted:
		return m.changeVolume(5) // unmutes at the level it had
	case m.st.Volume > 0:
		m.muteFrom = m.st.Volume
		return m.changeVolume(-m.st.Volume)
	case m.muteFrom > 0: // back to what it was, also above 100%
		return m.setVolume(m.muteFrom)
	}
	return m, nil
}

// volumeStatus is the right of the transport's second line, the volume bars
// apart so that they can be lit. The progress bar is sized by it. The large bar
// has the states on a row of their own.
func (m model) volumeStatus() (before, bars, after string) {
	shuf, rep := "off", [3]string{"off", "one", "all"}[min(m.st.Repeat, 2)]
	if m.st.Shuffle {
		shuf = "on"
	}
	modes := fmt.Sprintf("⇄ %s  ↻ %s  ", shuf, rep)
	before = modes
	if m.st.Volume == 0 && (m.muteFrom > 0 || m.sysMuted) {
		bars, after = "muted", " "
	} else {
		segs := min((m.st.Volume+9)/17, 6)
		bars, after = strings.Repeat("▮", segs)+strings.Repeat("▯", 6-segs), fmt.Sprintf(" %d%% ", m.st.Volume)
	}
	if m.barRows() <= 2 {
		// the states are dropped from the last while the seek bar lacks room
		room := m.w - 2 - width(fmtTime(m.st.Pos)+" ") - width(" "+m.endTime()) - compactLead -
			width("vol "+bars+after) - minSeekWidth
		all := m.barStates()
		states := fitStates(all, room-width(modes)-2)
		// What karaoke is doing is said even where the seek bar gets short, at
		// the cost of ⇄ and ↻; where even that is not enough, it goes too.
		if states == "" && len(all) > 0 && all[0] == m.kar.effect && width(all[0])+2 <= room {
			states = all[0]
			if width(modes+states)+2 > room {
				before = ""
			}
		} else if width(before) > room {
			before = ""
		}
		if states != "" {
			before += states + "  "
		}
	}
	return before + "vol ", bars, after
}

func (m model) endTime() string {
	if m.st.Live {
		return "LIVE"
	}
	if m.remaining {
		return "-" + fmtTime(max(0, m.st.Dur-m.st.Pos))
	}
	return fmtTime(m.st.Dur)
}

var timeNow = time.Now

// What the sleep timer offers: minutes, -1 for the end of the song.
var sleepChoices = []struct {
	label   string
	minutes int
}{{"Off", 0}, {"15 min", 15}, {"30 min", 30}, {"End of song", -1}}

func (m *model) setSleep(minutes int) {
	m.sleepAt, m.sleepSong, m.sleepLeft = time.Time{}, "", 0
	switch {
	case minutes > 0:
		m.sleepAt = timeNow().Add(time.Duration(minutes) * time.Minute)
	case minutes < 0:
		m.sleepSong = m.st.Now.ID
	}
}

// endOfSong is how close to its end a song was last seen, at most, for the one
// after it to have followed by itself.
const endOfSong = 3 * time.Second

// nextSong stands for the song played next, in sleepSong.
const nextSong = "next"

// checkSleep pauses when the sleep timer's time has come.
func (m *model) checkSleep(now time.Time) tea.Cmd {
	if m.phase != phaseReady || m.unheard {
		return nil // nothing to pause until the player is heard from again
	}
	if m.sleepSong == nextSong {
		if m.st.Playing {
			m.sleepSong = m.st.Now.ID
		}
		return nil
	}
	due := !m.sleepAt.IsZero() && !now.Before(m.sleepAt)
	if m.sleepSong != "" {
		left := m.st.Dur - m.st.Pos
		if m.st.Now.ID != m.sleepSong && m.sleepLeft > endOfSong {
			// another song was chosen before this one ran out: wait for that one
			m.sleepSong, m.sleepLeft = m.st.Now.ID, 0
			return nil
		}
		// just before the end, or else right after it
		due = m.st.Now.ID != m.sleepSong || (m.st.Dur > 0 && left < 500*time.Millisecond)
		m.sleepLeft = left
	}
	if !due {
		return nil
	}
	m.setSleep(0)
	if !m.st.Playing {
		return nil
	}
	m.st.Playing = false
	return doCmd(m.eng.PlayPause)
}

type stationMsg struct {
	station engine.Track
	err     error
}

func (m model) playStation(t engine.Track) (tea.Model, tea.Cmd) {
	if m.audioInitializing() {
		m.note, m.noteAt = audioInitializingText, m.t
		return m, nil
	}
	return m.replaceQueue(func(m model) (tea.Model, tea.Cmd) {
		eng := m.eng
		m.loading, m.loadSnap, m.loadStart = t.Title, snap(m.st), m.t
		m.loadHideQueue, m.source = true, t.Title
		m.beginAudioInitialization()
		return m, doCmd(func() error { return eng.Play("station", t.ID) })
	})
}

func (m model) gotStation(msg stationMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.note, m.noteAt = msg.err.Error(), m.t
		return m, nil
	}
	return m.playStation(msg.station)
}

// notifyCmd tells the desktop about a song that has just started.
func (m *model) notifyCmd() tea.Cmd {
	now := m.st.Now
	if !m.notify || !m.st.Playing || m.skipping || now.ID == "" || now.ID == m.notified {
		return nil
	}
	m.notified = now.ID
	return func() tea.Msg {
		notifySend(now.Title, now.Artist, now.Art)
		return nil
	}
}

// notifySend is a var so tests can see what is sent. Without notify-send
// nothing happens; without the cover the notification has no picture.
var notifySend = func(title, body, art string) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	args := []string{"-a", "amtui", "-h", "string:x-canonical-private-synchronous:amtui"}
	if icon := notifyIcon(art); icon != "" {
		args = append(args, "-i", icon)
	}
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, path, append(args, "--", title, escape.Replace(body))...).Run()
}

// notifyIcon puts the cover in a file, one that the next song's replaces.
func notifyIcon(art string) string {
	url, dir := artworkURL(art, albumArtPx), configDir()
	if url == "" || dir == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
	defer cancel()
	img, err := fetchArtwork(ctx, url)
	if err != nil {
		return ""
	}
	file := filepath.Join(dir, "notify.png")
	f, err := os.Create(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	if png.Encode(f, img) != nil {
		return ""
	}
	return file
}
