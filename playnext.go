package main

// Playing next: songs put right after the current one, and the question asked
// before something else replaces the queue they are waiting in.

import (
	"errors"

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

// playingNext is whether songs chosen to play next are still to come.
func (m model) playingNext() bool {
	for i := max(0, m.st.QueuePos+1); i < len(m.st.Queue); i++ {
		if m.st.Queue[i].Next {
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

// playNext puts a song, or all of an album or playlist, after the current song.
// songs are the ids if the list is at hand, else fetch reads it. With nothing
// queued there is nothing to come after, so it just plays.
func (m model) playNext(t engine.Track, songs []string, fetch func(kind, id string) ([]engine.LibraryItem, error)) (model, tea.Cmd) {
	if t.Kind == "song" && songs == nil {
		songs = []string{t.ID}
	}
	eng, empty := m.eng, len(m.st.Queue) == 0
	m.note, m.noteAt = "playing next: "+t.Title, m.t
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
		}
		return eng.QueueSongsNext(ids)
	})
}

// playNextChosen is A on whatever the panel keys are on.
func (m model) playNextChosen() (model, tea.Cmd) {
	var l libraryView
	var fetch func(kind, id string) ([]engine.LibraryItem, error)
	switch {
	case m.pageHasKeys() && m.page.open:
		l, fetch = m.page, m.eng.CatalogTracks
	case m.pageHasKeys():
		t, ok := m.artist.chosen()
		if !ok {
			return m, nil
		}
		return m.playNext(t, nil, m.eng.CatalogTracks)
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
		return m.playNext(l.opened.Track, songIDs(list), nil)
	}
	if list[i].Kind == "artist" {
		return m, nil
	}
	return m.playNext(list[i].Track, nil, fetch)
}
