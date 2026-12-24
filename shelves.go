package main

// The panels of credits and notes, of shelves to pick from, of the record of
// what was listened to, and of the song itself.

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	colorful "github.com/lucasb-eyer/go-colorful"

	"github.com/YU08142010/applemusic-tui/engine"
)

func init() {
	for name, k := range map[string]panelKind{
		"credits":        {"CREDITS", 24, 6, true},
		"editorial":      {"EDITORS' NOTES", 24, 6, true},
		"discography":    {"DISCOGRAPHY", 24, 6, true},
		"key_tempo":      {"KEY & TEMPO", 18, 5, false},
		"recently_added": {"RECENTLY ADDED", 24, 6, true},
		"shuffle_pick":   {"SHUFFLE PICK", 24, 6, true},
		"rediscover":     {"REDISCOVER", 24, 6, true},
		"most_played":    {"MOST PLAYED", 24, 6, true},
		"heatmap":        {"LISTENING", 18, 11, false},
		"logo":           {"LOGO", 16, 5, false},
	} {
		panelKinds[name] = k
		minPanel[name] = struct{ w, h int }{k.w, k.h}
	}
}

// ofRecord is a list made from what was listened to, not from Apple Music.
func ofRecord(name string) bool { return name == "most_played" || name == "rediscover" }

// ofText is a panel of text to read through, not of rows to choose.
func ofText(name string) bool { return name == "artist" || name == "credits" || name == "editorial" }

// ofSong is a panel about the song playing, which shows nothing of another.
func ofSong(name string) bool {
	return ofText(name) || name == "discography" || name == "album"
}

// rediscoverAfter is how long a song played more than once goes unheard before
// it is worth bringing up again, in days; recordRows bounds both lists.
const rediscoverAfter, recordRows = 30, 100

// fillRecord makes the list of a panel from the record.
func (m *model) fillRecord(name string, slot *panelSlot) {
	s := &m.panelData().stats
	key := fmt.Sprintf("%s %d", today(), s.plays)
	if slot.key == key {
		return
	}
	before := timeNow().AddDate(0, 0, -rediscoverAfter).Format(time.DateOnly)
	var ids []string
	for id, p := range s.Played {
		if name == "most_played" || (p.Count > 1 && p.Last < before) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		x, y := s.Played[a], s.Played[b]
		if x.Count != y.Count {
			return y.Count - x.Count
		}
		return strings.Compare(x.Title+"\x00"+a, y.Title+"\x00"+b)
	})
	ids = ids[:min(len(ids), recordRows)]
	slot.items = make([]libEntry, len(ids))
	for i, id := range ids {
		p := s.Played[id]
		slot.items[i] = libEntry{LibraryItem: engine.LibraryItem{Number: p.Count, Track: engine.Track{
			ID: id, Kind: "song", Title: p.Title, Artist: p.Artist, Duration: time.Duration(p.Seconds) * time.Second}}}
	}
	slot.key, slot.loaded, slot.sel = key, true, max(0, min(slot.sel, len(ids)-1))
}

func discography(a engine.ArtistPage) []engine.LibraryItem {
	var out []engine.LibraryItem
	for _, t := range slices.Concat(a.Albums, a.Singles) {
		year, _ := strconv.Atoi(t.Album)
		t.Kind = "album"
		out = append(out, engine.LibraryItem{Track: t, Year: year})
	}
	slices.SortStableFunc(out, func(a, b engine.LibraryItem) int { return b.Year - a.Year })
	return out
}

// textLines is all the lines of a panel of text, w cells wide.
func (m model) textLines(name string, s *panelSlot, w int) []string {
	var lines []string
	room := max(1, w-2)
	cut := func(t string) string { return ansi.Truncate(t, room, "…") }
	switch name {
	case "credits":
		for _, g := range s.credits {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			// wrapped, not cut: there is nowhere else to read the rest
			add := func(indent string, fg lipgloss.Color, bold bool, t string) {
				for _, l := range wrapped(t, room-len(indent), math.MaxInt32) {
					lines = append(lines, " "+colored(fg, bold, indent+l))
				}
			}
			add("", fgFaint, true, g.Title)
			for _, p := range g.People {
				add("", fgBright, false, p.Name)
				if len(p.Roles) > 0 {
					add("  ", fgFaint, false, strings.Join(p.Roles, ", "))
				}
			}
		}
	case "artist":
		lines = append(lines, " "+colored(fgBright, true, cut(s.artist.Name)), "")
		bio := s.artist.Bio
		if bio == "" {
			bio = "no biography"
		}
		for _, l := range wrapped(bio, room, math.MaxInt32) {
			lines = append(lines, " "+colored(fgDim, false, l))
		}
	case "editorial":
		if s.note.Text == "" {
			break
		}
		lines = append(lines, " "+colored(fgBright, true, cut(s.note.Title)))
		for _, para := range strings.Split(s.note.Text, "\n") {
			lines = append(lines, "")
			for _, l := range wrapped(para, room, math.MaxInt32) {
				lines = append(lines, " "+colored(fgDim, false, l))
			}
		}
	}
	return lines
}

func (m model) textBody(name string, s *panelSlot, w, rows int) string {
	if m.panelWants(name) == "" || !s.loaded || s.err != "" {
		return says(w, rows, m.waiting(s, name))
	}
	lines := m.textLines(name, s, w)
	if len(lines) == 0 {
		if name == "credits" {
			return says(w, rows, "no credits listed")
		}
		return says(w, rows, "nothing written about this album")
	}
	return fitLines(lines[max(0, min(s.sel, len(lines)-rows)):], w, rows)
}

// scrollText moves a panel of text by step lines, no further than its ends.
func (m model) scrollText(name string, step int) model {
	r := m.shownPanels()[name]
	s := m.panelData().slot(name)
	last := max(0, len(m.textLines(name, s, r.w-2))-(r.h-3))
	s.sel = max(0, min(max(0, min(s.sel, last))+step, last))
	return m
}

// another puts the shuffle pick on some other song.
func another(s *panelSlot) {
	if n := len(s.items); n > 1 {
		s.sel = (s.sel + 1 + rand.IntN(n-1)) % n
	}
}

func (m model) pickBody(s *panelSlot, w, rows int) string {
	if len(s.items) == 0 {
		text := m.waiting(s, "shuffle_pick")
		if text == "" {
			text = "no songs in the library"
		}
		return says(w, rows, text)
	}
	e := s.items[max(0, min(s.sel, len(s.items)-1))]
	room := max(1, w-2)
	cut := func(t string) string { return ansi.Truncate(t, room, "…") }
	return middle([]string{
		colored(fgBright, true, cut(e.Title)),
		colored(fgDim, false, cut(e.Artist)),
		colored(fgFaint, false, cut(e.Album)),
	}, w, rows)
}

// heardOn is whether a day of the record counts as one with listening.
func (s dayStats) heardOn(day time.Time) bool {
	return s.Days[day.Format(time.DateOnly)] >= countedAfter.Seconds()
}

// heat is the colour of a day with this much listening, from 1 to 4.
func heat(level int) lipgloss.Color {
	from, err1 := colorful.Hex(string(fgFaint))
	to, err2 := colorful.Hex(string(accentHi))
	if err1 != nil || err2 != nil {
		return accentHi
	}
	return hexColor(from.BlendLab(to, float64(level)/4))
}

// heatmapBody is a year of listening, a column a week, as far as there is room.
func (m model) heatmapBody(w, rows int) string {
	s := m.panelData().stats
	now := timeNow()
	day := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.Local)
	const lead = 5
	weeks := max(1, min(53, (w-lead)/2))
	first := day.AddDate(0, 0, -((int(day.Weekday())+6)%7)-7*(weeks-1)) // a Monday
	months := []byte(strings.Repeat(" ", max(0, w)))
	free := 0
	for i := range weeks {
		start := first.AddDate(0, 0, 7*i)
		end := start.AddDate(0, 0, 6)
		if i > 0 && start.Day() != 1 && end.Month() == start.Month() {
			continue
		}
		// the first month gives way to one that begins in the next column
		if i == 0 && first.AddDate(0, 0, 13).Month() != end.Month() {
			continue
		}
		at := min(lead+2*i, len(months)-3)
		if at >= free {
			copy(months[at:], end.Month().String()[:3])
			free = at + 4
		}
	}
	lines := []string{colored(fgFaint, false, string(months))}
	for d := range 7 {
		var b strings.Builder
		b.WriteString(colored(fgFaint, false, pad([]string{" Mon", "", " Wed", "", " Fri", "", ""}[d], lead)))
		for i := range weeks {
			at := first.AddDate(0, 0, 7*i+d)
			switch sec := s.Days[at.Format(time.DateOnly)]; {
			case at.After(day):
				b.WriteString("  ")
			case sec < countedAfter.Seconds():
				b.WriteString(colored(fgFaint, false, "· "))
			default:
				level := 1
				for _, more := range []float64{15 * 60, 45 * 60, 90 * 60} {
					if sec >= more {
						level++
					}
				}
				// the shape tells the levels apart where colours cannot
				b.WriteString(colored(heat(level), false, []string{"░ ", "▒ ", "▓ ", "█ "}[level-1]))
			}
		}
		lines = append(lines, b.String())
	}
	return fitLines(lines, w, rows)
}

// artistRows is how much of a MOST PLAYED panel of rows goes to the artists
// under the songs, the empty line between them included.
func (m model) artistRows(rows int) int {
	n := min(len(m.panelData().stats.Totals), rows/3)
	if n < 1 {
		return 0
	}
	return n + 1
}

// listRows is how many of a panel's rows its list has.
func (m model) listRows(name string, rows int) int {
	if name == "most_played" {
		return rows - m.artistRows(rows)
	}
	return rows
}

func (m model) mostPlayedBody(s *panelSlot, w, rows int) string {
	under := m.artistRows(rows)
	if under == 0 {
		return m.listPanelBody("most_played", s, w, rows)
	}
	return m.listPanelBody("most_played", s, w, rows-under) + "\n" + fitLines(nil, w, 1) + "\n" + m.topArtists(w, under-1)
}

// topArtists is the artists listened to longest, rows of them at most.
func (m model) topArtists(w, rows int) string {
	s := m.panelData().stats
	names := slices.SortedFunc(maps.Keys(s.Totals), func(a, b string) int {
		if s.Totals[a] != s.Totals[b] {
			if s.Totals[a] > s.Totals[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	nameW := max(8, min(28, w/2-4))
	barW := w - nameW - 11
	var lines []string
	for i, name := range names {
		if len(lines) == rows {
			break
		}
		minutes := int(s.Totals[name]) / 60
		spent := fmt.Sprintf("%dm", minutes)
		if minutes >= 60 {
			spent = fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)
		}
		ink := fgDim
		if i == 0 {
			ink = fgBright
		}
		line := " " + colored(ink, false, pad(ansi.Truncate(name, nameW, "…"), nameW)) + " "
		if barW >= 3 {
			n := max(1, int(float64(barW)*s.Totals[name]/s.Totals[names[0]]+0.5))
			line += pad(colored(accentHi, false, strings.Repeat("▇", n)), barW) + " "
		}
		lines = append(lines, line+colored(fgFaint, false, spent))
	}
	return fitLines(lines, w, rows)
}

// streaks is the days in a row with listening, up to now and at most, and the
// days with listening in all. A day is not missed until it is over.
func (s dayStats) streaks() (current, best, all int) {
	var days []time.Time
	for key := range s.Days {
		if d, err := time.ParseInLocation(time.DateOnly, key, time.UTC); err == nil && s.heardOn(d) {
			days = append(days, d)
		}
	}
	slices.SortFunc(days, time.Time.Compare)
	run := 0
	for i, d := range days {
		if i == 0 || !d.Equal(days[i-1].AddDate(0, 0, 1)) {
			run = 0
		}
		run++
		best = max(best, run)
	}
	at := timeNow()
	if !s.heardOn(at) {
		at = at.AddDate(0, 0, -1)
	}
	for ; s.heardOn(at); at = at.AddDate(0, 0, -1) {
		current++
	}
	return current, best, len(days)
}

// The short name in the banner's letters, for panels the whole one does not fit.
var shortBanner = []string{
	`                  _         _ `,
	`  __ _ _ __ ___ | |_ _   _(_)`,
	" / _` | '_ ` _ \\| __| | | | |",
	`| (_| | | | | | | |_| |_| | |`,
	` \__,_|_| |_| |_|\__|\__,_|_|`,
}

func (m model) logoBody(w, rows int) string {
	art := banner(w, rows)
	if len(art) == 1 { // the whole name does not fit as art
		art = []string{"amtui"}
		if rows >= len(shortBanner) && w >= width(shortBanner[1]) {
			art = shortBanner
		}
	}
	lines := make([]string, len(art))
	for i, l := range art {
		lines[i] = colored(accentHi, true, l)
	}
	return middle(lines, w, rows)
}
