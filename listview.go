package main

// An opened album or playlist: its cover, the Play and Shuffle buttons, and the
// songs, in one column that scrolls with the selection.

import (
	"context"
	"fmt"
	"image"
	"math/rand/v2"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// buttonsRow marks the row of a listRow that holds Play and Shuffle.
const buttonsRow = -2

const (
	playLabel = "[ ▶ Play ]"
	buttonGap = 3
)

// shuffleLabel is the Shuffle button, marked while the player is shuffling.
func shuffleLabel(on bool) string {
	if on {
		return "[ ⇄ Shuffle ● ]"
	}
	return "[ ⇄ Shuffle ]"
}

type listArtMsg struct {
	id  string
	img image.Image
}

// hasCover is whether what is open is an album or playlist.
func (l libraryView) hasCover() bool {
	return l.level == levelOpen && (l.opened.Kind == "album" || l.opened.Kind == "playlist" || l.opened.Kind == "chart")
}

// hasButtons is whether Play and Shuffle stand above the list: over any list of
// songs.
func (l libraryView) hasButtons() bool {
	return l.level == levelOpen || l.sec == secSongs
}

// whole is what Play and Shuffle play all of.
func (l libraryView) whole() engine.Track {
	if l.level == levelOpen {
		return l.opened.Track
	}
	return engine.Track{Title: "Songs"}
}

// top is the lowest the cursor goes: -1 is the buttons.
func (l libraryView) top() int {
	if l.hasButtons() {
		return -1
	}
	return 0
}

// coverCmd fetches the cover of what is open: its own, else its first song's.
func (l libraryView) coverCmd() tea.Cmd {
	art := l.opened.Art
	if art == "" && len(l.tracks) > 0 {
		art = l.tracks[0].Art
	}
	url := artworkURL(art, artworkPx)
	if !l.hasCover() || url == "" {
		return nil
	}
	id := l.opened.ID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
		defer cancel()
		img, err := fetchArtwork(ctx, url)
		if err != nil {
			img = nil // the placeholder stays
		}
		return listArtMsg{id: id, img: img}
	}
}

func (l *libraryView) gotCover(msg listArtMsg) {
	if l.opened.ID == msg.id {
		l.cover = msg.img
	}
}

// artist is who the open album or playlist is by. Not every list says, so an
// album also goes by its first song.
func (l libraryView) artist() string {
	if l.opened.Artist == "" && l.opened.Kind == "album" && len(l.tracks) > 0 {
		return l.tracks[0].Artist
	}
	return l.opened.Artist
}

// buttonColumns are where the two buttons start in a w wide panel. They stay
// put when the mark comes and goes.
func buttonColumns(w int) (play, shuffle int) {
	play = max(0, (w-width(playLabel)-buttonGap-width(shuffleLabel(false)))/2)
	return play, play + width(playLabel) + buttonGap
}

// headerRows are the lines above the songs. h only limits the cover.
func (m model) headerRows(l libraryView, focused bool, w, h int) []listRow {
	var out []listRow
	text := func(s string) { out = append(out, listRow{entry: -1, text: s}) }
	center := func(s string, n int) { text(strings.Repeat(" ", max(0, (w-n)/2)) + s) }

	if l.hasCover() {
		m.coverRows(l, w, h, text, center)
	}

	button := func(label string, chosen bool) string {
		st := lipgloss.NewStyle().Foreground(fgDim).Background(selBg)
		if chosen && focused && l.cursorAt() < 0 {
			st = lipgloss.NewStyle().Foreground(fgBright).Background(accent).Bold(true)
		}
		return st.Render(label)
	}
	play, _ := buttonColumns(w)
	out = append(out, listRow{entry: buttonsRow, text: strings.Repeat(" ", play) +
		button(playLabel, !l.shuf) + strings.Repeat(" ", buttonGap) + button(shuffleLabel(m.st.Shuffle), l.shuf)})
	text("")
	return out
}

// coverRows are the cover, title and line about an album or playlist.
func (m model) coverRows(l libraryView, w, h int, text func(string), center func(string, int)) {
	if rows := min(w*36/49/2, h*2/5); rows >= 4 {
		cols := rows * 2
		cover := placeholderTile(cols, rows)
		if l.cover != nil {
			cover = m.cover(l.cover, cols, rows)
		}
		for _, line := range cover {
			center(line, cols)
		}
		text("")
	}

	mark := explicit(l.opened.Explicit)
	title := colored(accentHi, true, ansi.Truncate(l.opened.Title, w-width(mark), "…")) + mark
	center(title, width(title))
	year := 0
	if l.opened.Kind == "album" {
		for _, t := range l.tracks {
			year = max(year, t.Year)
		}
	}
	var about []string
	if by := l.artist(); by != "" {
		about = append(about, by)
	}
	if year > 0 {
		about = append(about, fmt.Sprint(year))
	}
	if len(about) > 0 {
		s := ansi.Truncate(strings.Join(about, " · "), w, "…")
		center(colored(fgFaint, false, s), width(s))
	}
	text("")
}

// visibleRows are the rows of the list on screen. A list with a header scrolls
// only as far as it takes to keep the selection in sight, so the header stays
// for as long as it can.
func (m model) visibleRows(l libraryView, focused bool, w, height int) []listRow {
	if !l.hasButtons() || len(l.entries()) == 0 {
		return l.listWindow(height)
	}
	songs, _ := l.listRows()
	rows := append(m.headerRows(l, focused, w, height), songs...)
	at := max(0, slices.IndexFunc(rows, func(r listRow) bool {
		return r.entry == l.cursorAt() || (l.cursorAt() < 0 && r.entry == buttonsRow)
	}))
	above := max(0, height-3)
	if !l.hasCover() { // a long list keeps the cursor mid-screen, as others do
		above = height / 2
	}
	start := max(0, min(at-above, len(rows)-height))
	return rows[start:min(len(rows), start+height)]
}

// clickList chooses what is at column x of a visible row, and says whether
// there was anything there.
func (l *libraryView) clickList(row listRow, x, w int, shuffling bool) bool {
	switch {
	case row.entry == buttonsRow:
		play, shuffle := buttonColumns(w)
		switch {
		case x >= play && x < play+width(playLabel):
			l.shuf = false
		case x >= shuffle && x < shuffle+width(shuffleLabel(shuffling)):
			l.shuf = true
		default:
			return false
		}
		l.inSel = -1
	case row.entry < 0:
		return false
	case l.level == levelOpen:
		l.inSel = row.entry
	default:
		l.sel = row.entry
	}
	return true
}

// playOpen plays the list, from the chosen song or as the chosen button says.
func (m model) playOpen(l libraryView) (tea.Model, tea.Cmd) {
	list, i := l.playList()
	if len(l.entries()) == 0 {
		return m, nil
	}
	source := l.whole().Title
	if i >= 0 { // a chosen song leaves shuffle as it is
		return m.playLibrary(list, i, source)
	}
	shuffle, i := l.shuf, 0
	if shuffle {
		i = rand.IntN(len(list))
	}
	return m.playSongs(list, i, source, source, &shuffle)
}
