package main

// The page of an artist chosen from a search: photo, name, biography, top songs
// and albums, shown in one column that scrolls with the selection.

import (
	"context"
	"fmt"
	"image"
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
	sel     int                    // over the top songs, then the albums
	covers  map[string]image.Image // by album id, as they arrive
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
	artistCoverMsg struct {
		id, album string
		img       image.Image
	}
)

// newArtistView is a new page and the command that fills it.
func newArtistView(eng *engine.Engine, id string) (*artistView, tea.Cmd) {
	return &artistView{id: id, loading: true}, func() tea.Msg {
		page, err := eng.Artist(id)
		return artistMsg{id: id, page: page, err: err}
	}
}

// update takes a message meant for this page, and returns what has to be
// fetched next.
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
		return a.fetchImages()
	case artistPhotoMsg:
		if msg.id == a.id {
			a.img = msg.img
		}
	case artistCoverMsg:
		if msg.id == a.id && msg.img != nil {
			if a.covers == nil {
				a.covers = map[string]image.Image{}
			}
			a.covers[msg.album] = msg.img
		}
	}
	return nil
}

// Covers in a list are small, and only so many are fetched at once: an artist
// can have dozens of albums.
const (
	albumArtPx  = 160
	albumArtAll = 6
)

// fetchImages reads the photo and the album covers. A failed one stays a
// placeholder.
func (a *artistView) fetchImages() tea.Cmd {
	id := a.id
	gate := make(chan struct{}, albumArtAll)
	fetch := func(url string, wrap func(image.Image) tea.Msg) tea.Cmd {
		return func() tea.Msg {
			gate <- struct{}{}
			defer func() { <-gate }()
			ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
			defer cancel()
			img, err := fetchArtwork(ctx, url)
			if err != nil {
				img = nil
			}
			return wrap(img)
		}
	}
	var cmds []tea.Cmd
	if url := artworkURL(a.page.Art, artworkPx); url != "" {
		cmds = append(cmds, fetch(url, func(img image.Image) tea.Msg { return artistPhotoMsg{id: id, img: img} }))
	}
	for _, t := range a.page.Albums {
		album := t.ID
		if url := artworkURL(t.Art, albumArtPx); url != "" {
			cmds = append(cmds, fetch(url, func(img image.Image) tea.Msg { return artistCoverMsg{id, album, img} }))
		}
	}
	return tea.Batch(cmds...)
}

func (a *artistView) rows() int { return len(a.page.TopSongs) + len(a.page.Albums) }

// move steps the selection; a mouse wheel can use it too.
func (a *artistView) move(step int) { a.sel = max(0, min(a.sel+step, a.rows()-1)) }

// chosen is the selected song or album.
func (a *artistView) chosen() (engine.Track, bool) {
	switch songs := len(a.page.TopSongs); {
	case a.sel < 0: // MORE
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

// coverLine is a line of the page that holds one row of an album's cover, drawn
// only if it comes into sight: before and after go on either side of it.
type coverLine struct {
	album, row    int
	before, after string
}

// albumArtRows is how tall the covers in the list are.
func albumArtRows(h int) int {
	if h < 30 {
		return 4
	}
	return 6
}

// artistBody is the whole page, however long, and for each line the song or
// album on it, -1 for none. Lines with a cover are left for artistWindow to
// finish. h only limits how large the pictures are.
func (m model) artistBody(a *artistView, w, h int) (lines []string, entries []int, covers map[int]coverLine) {
	covers = map[int]coverLine{}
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
		bio := bioWrapped(a.page.Bio, w)
		long := len(bio) > artistBioLines
		if long {
			bio = bio[:artistBioLines]
			bio[artistBioLines-1] = ansi.Truncate(bio[artistBioLines-1], max(1, w-8), "") + " …"
		}
		lines = append(lines, "")
		for _, l := range bio {
			lines = append(lines, "   "+colored(fgDim, false, strings.TrimSpace(l)))
		}
		if long {
			st := lipgloss.NewStyle().Foreground(fgDim).Background(selBg)
			if a.sel == moreRow && m.focus == focusQueue && m.pageHasKeys() {
				st = lipgloss.NewStyle().Foreground(fgBright).Background(accent).Bold(true)
			}
			for len(entries) < len(lines) {
				entries = append(entries, -1)
			}
			indent := strings.Repeat(" ", max(0, w-width(moreLabel)-3))
			lines, entries = append(lines, indent+st.Render(moreLabel)), append(entries, moreRow)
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
	row := func(label, title string, isExplicit bool, right string) {
		mark, ink := "  ", fgDim
		if i == a.sel {
			mark, ink = "▸ ", fgBright
		}
		room := max(0, w-width(mark)-width(label)-width(right)-2)
		title, tail, _, end := m.rowName("artist", fmt.Sprint(i), i == a.sel && focused, title, "", isExplicit, room)
		line := colored(accentHi, false, mark) + colored(fgFaint, false, label) + colored(ink, false, title) + tail + end +
			strings.Repeat(" ", max(1, room-width(title)-width(tail)-width(end)+1)) + colored(fgFaint, false, right)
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
			row(fmt.Sprintf("%2d  ", n+1), t.Title, t.Explicit, fmtTime(t.Duration))
		}
	}
	if len(a.page.Albums) > 0 {
		heading("Albums")
		artRows := albumArtRows(h)
		for n, t := range a.page.Albums {
			if n > 0 {
				lines = append(lines, "")
			}
			chosen := i == a.sel
			room := max(1, w-artRows*2-4)
			for r := range artRows {
				before, text, ink := "  ", "", fgDim
				switch r {
				case artRows/2 - 1:
					text = t.Title
					if chosen {
						before, ink = colored(accentHi, false, "▸ "), fgBright
					}
				case artRows / 2:
					text, ink = t.Album, fgFaint // Album is the release year here
				}
				name := colored(ink, false, ansi.Truncate(text, room, "…"))
				if r == artRows/2-1 { // the title's row
					title, tail, _, end := m.rowName("artist", fmt.Sprint(n, t.ID), chosen && focused, text, "", t.Explicit, room)
					name = colored(ink, false, title) + tail + end
				}
				after := "  " + name
				if chosen && focused && text != "" {
					after = "  " + lipgloss.NewStyle().Background(selBg).Render(pad(name, room))
				}
				add("", i)
				covers[len(lines)-1] = coverLine{n, r, before, after}
			}
			i++
		}
	}
	for len(entries) < len(lines) {
		entries = append(entries, -1)
	}
	return lines, entries, covers
}

// artistWindow is the rows of the page on screen: it scrolls as far as it takes
// to keep the whole selection a couple of lines above the bottom edge.
func (m model) artistWindow(a *artistView, w, rows int) ([]string, []int) {
	lines, entries, covers := m.artistBody(a, w, rows)
	at := 0
	for i, e := range entries {
		if e == a.sel {
			at = i
		}
	}
	start := max(0, min(at-max(0, rows-3), len(lines)-rows))
	end := min(len(lines), start+rows)

	artRows, drawn := albumArtRows(rows), map[int][]string{}
	for i := start; i < end; i++ {
		c, ok := covers[i]
		if !ok {
			continue
		}
		art := drawn[c.album]
		if art == nil {
			art = placeholderTile(artRows*2, artRows)
			if img := a.covers[a.page.Albums[c.album].ID]; img != nil {
				art = m.cover(img, artRows*2, artRows)
			}
			drawn[c.album] = art
		}
		lines[i] = c.before + art[c.row] + c.after
	}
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
