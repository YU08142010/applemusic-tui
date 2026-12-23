package main

// Charts are shown by their covers, as albums are: the top songs as one list to
// open, then the daily rankings (Global and by country), the city rankings, the
// albums and the playlists.

import (
	"context"
	"fmt"
	"image"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

const topSongsID = "chart-songs"

var chartGroups = []string{"Songs", "Daily Top 100", "City Charts", "Albums", "Playlists"}

type chartCoverMsg struct {
	id  string
	img image.Image
}

// gatherCharts puts the songs behind one entry, which heads the list.
func (l *libraryView) gatherCharts(items []libEntry) []libEntry {
	l.chartSongs = nil
	var lists []libEntry
	for _, e := range items {
		if e.Kind == "song" {
			e.head, e.Number = "", len(l.chartSongs)+1
			l.chartSongs = append(l.chartSongs, e)
		} else {
			lists = append(lists, e)
		}
	}
	if len(l.chartSongs) > 0 {
		top := libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{
			ID: topSongsID, Kind: "chart", Title: "Top Songs", Art: l.chartSongs[0].Art,
		}}, head: chartGroups[0]}
		lists = append(lists, top)
	}
	slices.SortStableFunc(lists, func(a, b libEntry) int {
		return slices.Index(chartGroups, a.head) - slices.Index(chartGroups, b.head)
	})
	return lists
}

// tiled is whether the list on the right is rows of covers.
func (l libraryView) tiled() bool { return l.sec == secCharts && l.level != levelOpen }

// tile gives each entry's row the height of a cover, and finds the middle of the
// one the cursor is on.
func tile(rows []listRow, cursor, height int) ([]listRow, int) {
	var out []listRow
	at, after := 0, false
	for i, r := range rows {
		if r.entry < 0 {
			out, after = append(out, r), false
			continue
		}
		if after {
			out = append(out, listRow{entry: -1})
		}
		after = true
		if i == cursor {
			at = len(out) + height/2
		}
		for part := range height {
			out = append(out, listRow{entry: r.entry, part: part + 1})
		}
	}
	return out, at
}

// chartRow is one line of an entry: its part of the cover, then its name.
func (m model) chartRow(l libraryView, e libEntry, part, artRows, w int, selected bool, art []string) string {
	lead, text, ink := "  ", "", fgDim
	room := max(1, w-artRows*2-4)
	switch part {
	case artRows/2 - 1:
		if selected {
			lead, ink = colored(accentHi, false, "▸ "), fgBright
		}
		title, mark, _, end := m.rowName("chart", e.ID, selected, e.Title, "", m.marks(e.ID, e.Explicit), room)
		text = colored(ink, false, title) + mark + end
	case artRows / 2:
		sub := e.Artist
		if e.ID == topSongsID {
			sub = fmt.Sprintf("%d songs", len(l.chartSongs))
		}
		text = colored(fgFaint, false, ansi.Truncate(sub, room, "…"))
	}
	if selected && part >= artRows/2-1 && part <= artRows/2 {
		text = lipgloss.NewStyle().Background(selBg).Render(pad(text, room))
	}
	return lead + art[part] + "  " + text
}

// chartArt is the cover of an entry, or what stands in for it.
func (m model) chartArt(l libraryView, e libEntry, artRows int) []string {
	if img := l.covers[e.ID]; img != nil {
		return m.cover(img, artRows*2, artRows)
	}
	return placeholderTile(artRows*2, artRows)
}

// chartCovers reads the covers that have come into sight and were not asked for.
func (m *model) chartCovers() tea.Cmd {
	l := m.lib
	if !l.open || !l.tiled() || !l.loaded[l.sec] || m.tooSmall() || m.rightOpen() {
		return nil
	}
	if m.lib.covers == nil {
		m.lib.covers = map[string]image.Image{}
	}
	if m.coverGate == nil {
		m.coverGate = make(chan struct{}, albumArtAll)
	}
	list, gate := l.entries(), m.coverGate
	var cmds []tea.Cmd
	for _, row := range l.listWindow(m.layout().queueRows()) {
		if row.part == 0 {
			continue
		}
		id, art := list[row.entry].ID, list[row.entry].Art
		if _, asked := m.lib.covers[id]; asked {
			at, failed := m.lib.coverRetry[id]
			if !failed || m.t < at {
				continue
			}
			delete(m.lib.coverRetry, id)
		}
		if art == "" {
			continue
		}
		m.lib.covers[id] = nil
		cmds = append(cmds, func() tea.Msg {
			gate <- struct{}{}
			defer func() { <-gate }()
			ctx, cancel := context.WithTimeout(context.Background(), artworkTimeout)
			defer cancel()
			return chartCoverMsg{id, readCover(ctx, art, albumArtPx)}
		})
	}
	return tea.Batch(cmds...)
}
