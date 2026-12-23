package main

// Deleting from the library and from playlists: always asked about first, and
// shown only once Apple has done it.

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const (
	deleteYes = iota
	deleteNo
)

var deleteButtons = [2]string{"  Delete  ", " Cancel "}

// deletion is what is asked about.
type deletion struct {
	kind          string // song, album or playlist
	id            string // the library's; of a song taken out of a playlist, the song's
	shown         string // the id it was chosen by, which can be the store's
	playlist      string // to take the song out of, "" to delete from the library
	name          string
	before, after string // the question around the name
	sel           int
}

type deletedMsg struct {
	what deletion
	err  error
}

func (m model) ask(d deletion) model {
	d.sel = deleteNo
	m.menu, m.doomed = nil, &d
	return m
}

func (m model) doomedDialog() string {
	d := m.doomed
	name := ansi.Truncate(d.name, max(1, dialogWidth-2-width(d.before+d.after)), "…")
	return dialog(d.before+name+d.after, deleteButtons, d.sel)
}

func (m model) answerDelete(button int) (tea.Model, tea.Cmd) {
	d, eng := *m.doomed, m.eng
	m.doomed = nil
	if button != deleteYes {
		return m, nil
	}
	m.note, m.noteAt = "deleting…", m.t
	return m, func() tea.Msg {
		if d.playlist != "" {
			return deletedMsg{d, eng.RemoveFromPlaylist(d.playlist, d.id)}
		}
		return deletedMsg{d, eng.DeleteFromLibrary(d.kind, d.id)}
	}
}

func (m model) updateDoomed(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "y":
		return m.answerDelete(deleteYes)
	case "n", "esc":
		return m.answerDelete(deleteNo)
	case "enter":
		return m.answerDelete(m.doomed.sel)
	case "left", "right", "tab", "h", "l":
		d := *m.doomed
		d.sel = 1 - d.sel
		m.doomed = &d
	}
	return m, nil
}

// gotDeleted takes what is gone off the screen and reads the library again.
func (m model) gotDeleted(msg deletedMsg) (tea.Model, tea.Cmd) {
	d := msg.what
	if msg.err != nil {
		m.note, m.noteAt = msg.err.Error(), m.t
		return m, nil
	}
	gone := func(e libEntry) bool { return e.ID == d.id || (d.shown != "" && e.ID == d.shown) }
	without := func(list []libEntry) []libEntry { return slices.DeleteFunc(slices.Clone(list), gone) }
	if d.playlist != "" {
		m.note, m.noteAt = "removed from playlist: "+d.name, m.t
		m.forget(d.playlist + "/" + d.id)
		for _, l := range []*libraryView{&m.lib, &m.page} {
			if l.opened.ID == d.playlist {
				l.tracks = without(l.tracks)
			}
		}
		return m, nil
	}
	m.note, m.noteAt = "removed: "+d.name, m.t
	m.forget(d.id)
	m.readLibraryAgain()
	panels := m.panelFetch()
	// only the library's own lists lose it; the store's still have it
	for _, sec := range []int{secPlaylists, secAlbums, secSongs, secRecent} {
		m.lib.lists[sec] = without(m.lib.lists[sec])
	}
	// what is being read may still hold it
	m.lib.turn++
	m.lib.asked = [secCount]bool{}
	if d.kind == "song" {
		// an album or playlist of Apple's keeps the song
		if !strings.HasPrefix(m.lib.opened.ID, "pl.") && strings.Trim(m.lib.opened.ID, "0123456789") != "" {
			m.lib.tracks = without(m.lib.tracks)
		}
	} else if m.lib.level == levelOpen && gone(m.lib.opened) {
		m.lib.back()
	}
	if m.page.open && d.kind != "song" && gone(m.page.opened) {
		m.page = libraryView{}
	}
	if m.lib.open {
		cmd := m.loadLibrary()
		return m, tea.Batch(cmd, panels)
	}
	return m, panels
}
