package main

// The record of what was listened to, for the panels about it. It is kept in one
// local file, only while a layout has such a panel: today's figures, which start
// over each day, and a bounded history.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// countedAfter is how long a song plays before it counts.
const countedAfter = 30 * time.Second

type dayStats struct {
	Day     string             `json:"day"`
	Seconds float64            `json:"seconds"`
	Songs   int                `json:"songs"`
	Artists map[string]float64 `json:"artists"` // seconds of each

	Days   map[string]float64     `json:"days,omitempty"`   // seconds of each date
	Totals map[string]float64     `json:"totals,omitempty"` // seconds of each artist, ever
	Played map[string]*playedSong `json:"played,omitempty"` // by song id

	song  string // the one being timed
	pos   time.Duration
	heard float64
	dirty float64 // seconds not yet written
	plays int     // songs counted since it was read
}

// playedSong is one song of the record.
type playedSong struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Seconds int    `json:"seconds"` // how long it is
	Count   int    `json:"count"`
	Last    string `json:"last"` // the date it last counted
}

// What the history holds at most.
const keptDays, keptArtists, keptSongs = 400, 500, 2000

// newDay starts today's figures over once the date has changed.
func (s *dayStats) newDay() {
	if s.Day != today() {
		s.Day, s.Seconds, s.Songs, s.Artists = today(), 0, 0, nil
	}
}

// drop takes from a map what comes first by less until n are left.
func drop[V any](m map[string]V, n int, less func(a, b string) int) {
	if len(m) <= n {
		return
	}
	for _, k := range slices.SortedFunc(maps.Keys(m), less)[:len(m)-n] {
		delete(m, k)
	}
}

// trim keeps the history bounded: the oldest days and the least heard go.
func (s *dayStats) trim() {
	drop(s.Days, keptDays, strings.Compare)
	drop(s.Totals, keptArtists, func(a, b string) int {
		return cmp.Or(cmp.Compare(s.Totals[a], s.Totals[b]), strings.Compare(a, b))
	})
	drop(s.Played, keptSongs, func(a, b string) int {
		x, y := s.Played[a], s.Played[b]
		return cmp.Or(cmp.Compare(x.Count, y.Count), strings.Compare(x.Last, y.Last), strings.Compare(a, b))
	})
}

func statsFile() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "stats")
}

func today() string { return timeNow().Format(time.DateOnly) }

func loadStats() dayStats {
	var s dayStats
	b, err := os.ReadFile(statsFile())
	if err != nil || json.Unmarshal(b, &s) != nil {
		return dayStats{Day: today()}
	}
	maps.DeleteFunc(s.Played, func(_ string, p *playedSong) bool { return p == nil })
	s.newDay()
	return s
}

// dropStats forgets what was heard, as signing out does.
func (m *model) dropStats() {
	m.pn = &panelStore{stats: dayStats{Day: today()}}
	if p := statsFile(); p != "" {
		_ = os.Remove(p)
	}
}

// recordPanels are those that show the record.
var recordPanels = []string{"stats", "heatmap", "most_played", "rediscover"}

// statsWanted is whether a layout has one of them.
func (m model) statsWanted() bool {
	has := func(spec *tileSpec) bool { return spec != nil && slices.ContainsFunc(recordPanels, spec.has) }
	return has(m.tile) || slices.ContainsFunc(m.layouts, func(l namedLayout) bool { return has(l.spec) })
}

// listen counts time the current song has played.
func (m *model) listen(d time.Duration) {
	if !m.statsWanted() || m.st.Now.ID == "" || m.st.Now.Kind == videoKind {
		return
	}
	s := &m.panelData().stats
	s.newDay()
	sec := d.Seconds()
	s.Seconds += sec
	s.dirty += sec
	if s.Days == nil {
		s.Days = map[string]float64{}
	}
	s.Days[s.Day] += sec
	// played again, it goes from its end back to its start
	const edge = 5 * time.Second
	again := m.st.Dur > 2*edge && s.pos > m.st.Dur-edge && m.st.Pos < edge
	s.pos = m.st.Pos
	if s.song != m.st.Now.ID || again {
		s.song, s.heard = m.st.Now.ID, 0
	}
	before := s.heard
	s.heard += sec
	if before < countedAfter.Seconds() && s.heard >= countedAfter.Seconds() {
		s.Songs++
		if now := m.st.Now; !m.st.Live {
			if s.Played == nil {
				s.Played = map[string]*playedSong{}
			}
			count := 1
			if p := s.Played[now.ID]; p != nil {
				count += p.Count
			}
			s.Played[now.ID] = &playedSong{Title: now.Title, Artist: now.Artist,
				Seconds: int(now.Duration.Seconds()), Count: count, Last: s.Day}
			s.plays++
		}
		s.trim()
	}
	if m.st.Now.Artist != "" && !m.st.Live {
		if s.Artists == nil {
			s.Artists = map[string]float64{}
		}
		s.Artists[m.st.Now.Artist] += sec
		if s.Totals == nil {
			s.Totals = map[string]float64{}
		}
		s.Totals[m.st.Now.Artist] += sec
	}
	if s.dirty >= 30 {
		m.saveStats()
	}
}

func (m model) saveStats() {
	p := statsFile()
	if p == "" || m.pn == nil || m.pn.stats.dirty == 0 {
		return
	}
	m.pn.stats.dirty = 0
	b, err := json.Marshal(m.pn.stats)
	if err != nil || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	// put in place whole, so that the history is not left half written
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o600) != nil || os.Chmod(tmp, 0o600) != nil || os.Rename(tmp, p) != nil {
		_ = os.Remove(tmp)
	}
}

// statsBody is today's listening and the days in a row with any.
func (m model) statsBody(w, rows int) string {
	s := m.panelData().stats
	current, best, all := s.streaks()
	today := s.Day == today() && s.Seconds >= 1
	if !today && all == 0 {
		return says(w, rows, "nothing heard yet")
	}
	line := func(label, value string) string {
		return " " + colored(fgFaint, false, pad(label, 9)) + colored(fgBright, false, ansi.Truncate(value, max(1, w-11), "…"))
	}
	days := func(n int) string {
		if n == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", n)
	}
	var lines []string
	if today {
		minutes := int(s.Seconds) / 60
		lines = append(lines,
			line("listened", fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)),
			line("songs", fmt.Sprint(s.Songs)))
		top, most := "", 0.0
		for name, sec := range s.Artists {
			if sec > most || (sec == most && name < top) {
				top, most = name, sec
			}
		}
		if top != "" {
			lines = append(lines, line("most", top))
		}
	}
	lines = append(lines, line("streak", fmt.Sprintf("%s · best %d", days(current), best)))
	if rows > len(lines) {
		lines = append(lines, line("in all", days(all)))
	}
	return fitLines(lines, w, rows)
}
