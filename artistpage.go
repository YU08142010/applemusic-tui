package main

// The page of an artist chosen from a search: photo, name, biography, top songs
// and albums, shown in one column that scrolls with the selection.

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// artistView is the artist page that is open.
type artistView struct {
	id      string
	page    engine.ArtistPage
	img     image.Image // nil until the photo arrives
	loading bool
	err     string
	sel     int // over the top songs, then the albums
}

type (
	artistMsg struct {
		id   string
		page engine.ArtistPage
		err  error
	}
	artistPhotoMsg struct {
		id  string
		img image.Image
	}
)

// newArtistView is a new page and the command that fills it.
func newArtistView(eng *engine.Engine, id string) (*artistView, tea.Cmd) {
	return &artistView{id: id, loading: true}, func() tea.Msg {
		page, err := eng.Artist(id)
		return artistMsg{id: id, page: page, err: err}
	}
}

// update takes an artistMsg or artistPhotoMsg meant for this page, and returns
// what has to be fetched next.
func (a *artistView) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case artistMsg:
		if msg.id != a.id {
			return nil
		}
		a.loading, a.page, a.sel = false, msg.page, 0
		if msg.err != nil {
			a.err = msg.err.Error()
			return nil
		}
		if url := artworkURL(msg.page.Art, artworkPx); url != "" {
			id := a.id
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
				defer cancel()
				img, err := fetchArtwork(ctx, url)
				if err != nil {
					img = nil // the placeholder stays
				}
				return artistPhotoMsg{id: id, img: img}
			}
		}
	case artistPhotoMsg:
		if msg.id == a.id {
			a.img = msg.img
		}
	}
	return nil
}

func (a *artistView) rows() int { return len(a.page.TopSongs) + len(a.page.Albums) }

// move steps the selection; a mouse wheel can use it too.
func (a *artistView) move(step int) { a.sel = max(0, min(a.sel+step, a.rows()-1)) }

// chosen is the selected song or album.
func (a *artistView) chosen() (engine.Track, bool) {
	switch songs := len(a.page.TopSongs); {
	case a.sel < songs:
		return a.page.TopSongs[a.sel], true
	case a.sel < a.rows():
		return a.page.Albums[a.sel-songs], true
	}
	return engine.Track{}, false
}

const artistBioLines = 4

// placeholderTile stands in for a photo that has not arrived, or never will.
func placeholderTile(w, h int) []string {
	out := make([]string, h)
	for r := range out {
		out[r] = colored(borderDim, false, strings.Repeat("░", w))
	}
	return out
}

// artistBody is the whole page, however long, and for each line the song or
// album on it, -1 for none. h only limits how large the photo is.
func (m model) artistBody(a *artistView, w, h int) (lines []string, entries []int) {
	center := func(s string, width int) string {
		return strings.Repeat(" ", max(0, (w-width)/2)) + s
	}
	// Covers are square with two columns to a row: 36×18 in a 49-wide pane,
	// and no more than half the pane's height.
	if rows := min(w*36/49/2, h/2); rows >= 4 {
		cols := rows * 2
		photo := placeholderTile(cols, rows)
		if a.img != nil {
			photo = m.cover(a.img, cols, rows)
		}
		for _, l := range photo {
			lines = append(lines, center(l, cols))
		}
		lines = append(lines, "")
	}

	if big := bigName(a.page.Name, w-2); big != nil {
		for _, l := range big {
			lines = append(lines, center(colored(accentHi, false, l), width(l)))
		}
	} else {
		name := ansi.Truncate(a.page.Name, w, "…")
		lines = append(lines, center(colored(accentHi, true, name), width(name)))
	}

	if a.page.Bio != "" {
		bio := strings.Split(ansi.Wrap(a.page.Bio, max(1, w-6), ""), "\n")
		if len(bio) > artistBioLines {
			bio = bio[:artistBioLines]
			bio[artistBioLines-1] = ansi.Truncate(bio[artistBioLines-1], max(1, w-8), "") + " …"
		}
		lines = append(lines, "")
		for _, l := range bio {
			lines = append(lines, "   "+colored(fgDim, false, strings.TrimSpace(l)))
		}
	}

	// add puts a line of entry under what came before.
	add := func(line string, entry int) {
		for len(entries) < len(lines) {
			entries = append(entries, -1)
		}
		lines, entries = append(lines, line), append(entries, entry)
	}
	focused := m.focus == focusQueue && m.pageHasKeys()
	i := 0
	row := func(label, title, right string) {
		mark, ink := "  ", fgDim
		if i == a.sel {
			mark, ink = "▸ ", fgBright
		}
		room := max(0, w-width(mark)-width(label)-width(right)-2)
		title = ansi.Truncate(title, room, "…")
		line := colored(accentHi, false, mark) + colored(fgFaint, false, label) + colored(ink, false, title) +
			strings.Repeat(" ", max(1, room-width(title)+1)) + colored(fgFaint, false, right)
		if i == a.sel && focused {
			line = lipgloss.NewStyle().Background(selBg).Render(pad(line, w))
		}
		add(line, i)
		i++
	}
	heading := func(s string) {
		lines = append(lines, "", " "+colored(accentHi, true, s))
	}
	if len(a.page.TopSongs) > 0 {
		heading("Top Songs")
		for n, t := range a.page.TopSongs {
			row(fmt.Sprintf("%2d  ", n+1), t.Title, fmtTime(t.Duration))
		}
	}
	if len(a.page.Albums) > 0 {
		heading("Albums")
		for _, t := range a.page.Albums {
			row("", t.Title, t.Album) // Album is the release year here
		}
	}
	for len(entries) < len(lines) {
		entries = append(entries, -1)
	}
	return lines, entries
}

// artistWindow is the rows of the page on screen: it scrolls as far as it takes
// to keep the selection a couple of lines above the bottom edge.
func (m model) artistWindow(a *artistView, w, rows int) ([]string, []int) {
	lines, entries := m.artistBody(a, w, rows)
	at := max(0, slices.Index(entries, a.sel))
	start := max(0, min(at-max(0, rows-3), len(lines)-rows))
	end := min(len(lines), start+rows)
	return lines[start:end], entries[start:end]
}

// artistPanel draws the page in w×h: the way back stays on top, and the rest
// scrolls as far as it takes to keep the selection in sight.
func (m model) artistPanel(a *artistView, w, h int) string {
	head := pad(" "+colored(fgFaint, false, "‹ back"), w)
	rows := h - 1
	switch {
	case rows <= 0:
		return head
	case a.loading:
		return head + "\n" + centeredRows(colored(fgFaint, false, m.spinner()+" loading artist…"), w, rows)
	case a.err != "":
		return head + "\n" + centeredRows(colored(fgDim, false, ansi.Truncate(a.err, w, "…")), w, rows)
	}
	body, _ := m.artistWindow(a, w, rows)
	out := []string{head}
	for r := range rows {
		line := ""
		if r < len(body) {
			line = body[r]
		}
		out = append(out, pad(line, w))
	}
	return strings.Join(out, "\n")
}
