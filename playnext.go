package main

// Adding to the queue, next or last, taking songs out of it, and the question
// asked before something else replaces a queue holding what the user added.

import (
	"errors"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

const (
	clearYes = iota
	clearNo
)

var clearButtons = [2]string{"  Clear  ", " Cancel "}

// clearQuestion holds what was asked for while the question is on screen.
type clearQuestion struct {
	do  func(model) (tea.Model, tea.Cmd)
	sel int
}

// playingNext is whether songs the user added are still to come.
func (m model) playingNext() bool {
	for i := max(0, m.st.QueuePos+1); i < len(m.st.Queue); i++ {
		if m.st.Queue[i].Next || m.st.Queue[i].Last {
			return true
		}
	}
	return false
}

// replaceQueue does what replaces the queue, asking first if that would drop
// songs chosen to play next.
func (m model) replaceQueue(do func(model) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	if m.playingNext() {
		m.confirm = &clearQuestion{do: do}
		return m, nil
	}
	return do(m)
}

func (m model) confirmDialog() string {
	return dialog("Clear Playing Next?", clearButtons, m.confirm.sel)
}

func (m model) answer(button int) (tea.Model, tea.Cmd) {
	q := m.confirm
	m.confirm = nil
	if button != clearYes {
		return m, nil
	}
	return q.do(m)
}

func (m model) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "y":
		return m.answer(clearYes)
	case "n", "esc":
		return m.answer(clearNo)
	case "enter":
		return m.answer(m.confirm.sel)
	case "left", "right", "tab", "h", "l":
		q := *m.confirm
		q.sel = 1 - q.sel
		m.confirm = &q
	}
	return m, nil
}

// addToQueue puts a song, or all of an album or playlist, after the current song
// or at the end. songs are the ids if the list is at hand, else fetch reads it.
// With nothing queued there is nothing to come after, so it just plays.
func (m model) addToQueue(last bool, t engine.Track, songs []string, fetch func(kind, id string) ([]engine.LibraryItem, error)) (model, tea.Cmd) {
	if t.Kind == "song" && songs == nil {
		songs = []string{t.ID}
	}
	eng, empty := m.eng, len(m.st.Queue) == 0
	m.note, m.noteAt = "playing next: "+t.Title, m.t
	if last {
		m.note = "added to queue: " + t.Title
	}
	return m, doCmd(func() error {
		ids := songs
		if ids == nil {
			items, err := fetch(t.Kind, t.ID)
			if err != nil {
				return err
			}
			for _, it := range items {
				ids = append(ids, it.ID)
			}
		}
		switch {
		case len(ids) == 0:
			return errors.New(t.Title + " has no songs")
		case empty:
			return eng.PlaySongs(ids, 0)
		case last:
			return eng.QueueSongsLast(ids)
		}
		return eng.QueueSongsNext(ids)
	})
}

// addChosen is a or A on whatever the panel keys are on.
func (m model) addChosen(last bool) (model, tea.Cmd) {
	var l libraryView
	var fetch func(kind, id string) ([]engine.LibraryItem, error)
	switch {
	case m.pageHasKeys() && m.page.open:
		l, fetch = m.page, m.eng.CatalogTracks
	case m.pageHasKeys():
		t, ok := m.artist.chosen()
		if !ok || t.Kind == "artist" {
			return m, nil
		}
		return m.addToQueue(last, t, nil, m.eng.CatalogTracks)
	case m.lib.open && m.lib.level != levelMenu:
		l, fetch = m.lib, m.eng.LibraryTracks
	default:
		return m, nil
	}
	list := l.entries()
	if len(list) == 0 {
		return m, nil
	}
	i := l.cursorAt()
	if i < 0 { // on the buttons: the whole of what is open
		return m.addToQueue(last, l.whole(), songIDs(l.all()), nil)
	}
	if list[i].Kind == "artist" || list[i].Kind == "station" {
		return m, nil
	}
	if list[i].Kind == "chart" {
		return m.addToQueue(last, list[i].Track, songIDs(l.chartSongs), nil)
	}
	return m.addToQueue(last, list[i].Track, nil, fetch)
}

// removeChosen is x on the queue: a song yet to play is taken out.
func (m model) removeChosen() (model, tea.Cmd) {
	i, q := m.selIdx, m.st.Queue
	if m.lib.open || m.pageHasKeys() || m.focus != focusQueue || i <= m.st.QueuePos || i >= len(q) {
		return m, nil
	}
	eng, id := m.eng, q[i].ID
	m.note, m.noteAt = "removed: "+q[i].Title, m.t
	m.st.Queue = slices.Delete(slices.Clone(q), i, i+1)
	m.selIdx = min(i, len(m.st.Queue)-1)
	return m, doCmd(func() error { return eng.RemoveFromQueue(i, id) })
}
