package main

// What was chosen from search, shown on the right of either tab: the songs of
// an album or playlist (a libraryView opened on one list), or an artist's page,
// which an album of theirs opens over.

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
)

type pageMsg libraryTracksMsg

// pageHints are for the songs opened from search; an artist's top songs have no
// filter.
const (
	pageHints     = "↑↓ select · ↵ play · f filter · A next · esc close · ? keys "
	topSongsHints = "↑↓ select · ↵ play · A next · esc close · ? keys "
)

// openPage opens the album or playlist on the right and reads its songs.
func (m model) openPage(e engine.Track) (model, tea.Cmd) {
	m.page = libraryView{
		open: true, level: levelOpen, busy: true,
		opened: libEntry{LibraryItem: engine.LibraryItem{Track: e}}, inSel: -1,
	}
	m.pageLeft, m.focus = false, focusQueue
	eng := m.eng
	return m, func() tea.Msg {
		items, err := eng.CatalogTracks(e.Kind, e.ID)
		return pageMsg{e.ID, items, err}
	}
}

// openArtist takes the right side for the page of a catalog artist.
func (m model) openArtist(id string) (model, tea.Cmd) {
	a, cmd := newArtistView(m.eng, id)
	m.page, m.artist = libraryView{}, a
	m.pageLeft, m.focus = false, focusQueue
	return m, cmd
}

func (m model) rightOpen() bool { return m.page.open || m.artist != nil }

func (m *model) closeRight() { m.page, m.artist = libraryView{}, nil }

// closeTop closes what is in sight: an album opened from an artist's page gives
// way to the page again.
func (m *model) closeTop() {
	if m.page.open {
		m.page = libraryView{}
	} else {
		m.artist = nil
	}
}

func (m *model) moveRight(step int) {
	if m.page.open {
		m.page.move(step)
	} else if a := m.artist; a != nil {
		// MORE stands above the first row, when there is more to read
		switch {
		case step < 0 && a.sel+step < 0 && m.moreBio():
			a.sel = moreRow
		case step > 0 && a.sel == moreRow:
			a.sel = 0
		case a.sel != moreRow:
			a.move(step)
		}
	}
}

// pageHasKeys is whether the panel keys go to the right rather than the left.
func (m model) pageHasKeys() bool { return m.rightOpen() && !m.pageLeft }

func (m model) rightEnter() (tea.Model, tea.Cmd) {
	if m.page.open {
		return m.playPage()
	}
	return m.artistEnter()
}

// artistEnter opens the chosen album, or queues the top songs and starts at the
// chosen one.
func (m model) artistEnter() (tea.Model, tea.Cmd) {
	if m.artist.sel == moreRow {
		m.bioOpen, m.bioScroll = true, 0
		return m, nil
	}
	t, ok := m.artist.chosen()
	switch {
	case !ok:
		return m, nil
	case t.Kind == "album":
		return m.openPage(t)
	case t.Kind == "artist":
		return m.openArtist(t.ID)
	}
	songs := make([]libEntry, len(m.artist.page.TopSongs))
	for i, s := range m.artist.page.TopSongs {
		songs[i] = libEntry{LibraryItem: engine.LibraryItem{Track: s}}
	}
	return m.playLibrary(songs, m.artist.song(), m.artist.page.Name+" Top Songs")
}

func (m model) rightHints() string {
	switch {
	case m.page.open && m.artist != nil:
		return "↑↓ select · ↵ play · f filter · A next · esc back · ? keys "
	case !m.playsOnEnter():
		return "↑↓ select · ↵ open · esc close · ? keys "
	case !m.page.open:
		return topSongsHints
	}
	return pageHints
}

func (m model) playPage() (tea.Model, tea.Cmd) {
	return m.playOpen(m.page)
}

// pageSide is the right as it stands: the list, else the artist's page.
func (m model) pageSide(lay layout) string {
	focused := m.focus == focusQueue && m.pageHasKeys()
	if m.page.open {
		return panel(m.listTitle(m.page), m.listPanel(m.page, focused, lay.vw, lay.qh), lay.vw, lay.qh,
			focused, m.pulsedAccent())
	}
	border := borderDim
	if focused {
		border = m.pulsedAccent()
	}
	return box(m.artistPanel(m.artist, lay.vw, lay.qh), lay.vw, lay.qh, border)
}

// pageMouse handles the pointer over the right side.
func (m model) pageMouse(msg tea.MouseMsg, lay layout) (tea.Model, tea.Cmd) {
	// Below the border and the title, which on an artist's page is the way back.
	row := msg.Y - lay.queueTop()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.pageLeft, m.focus = false, focusQueue
		m.moveRight(-1)
	case tea.MouseButtonWheelDown:
		m.pageLeft, m.focus = false, focusQueue
		m.moveRight(1)
	case tea.MouseButtonLeft, tea.MouseButtonRight:
		menu := msg.Button == tea.MouseButtonRight
		switch {
		case row == -1 && !menu:
			m.closeTop()
		case row >= 0 && row < lay.queueRows():
			if m.page.open {
				row, height, onList := m.page.filterClick(row, lay.queueRows())
				if !onList {
					m.pageLeft, m.focus = false, focusQueue
					return m, nil
				}
				window := m.visibleRows(m.page, false, lay.vw, height)
				if row >= len(window) || !m.page.clickList(window[row], msg.X-lay.leftW-1, lay.vw, m.st.Shuffle) {
					return m, nil
				}
			} else {
				_, entries := m.artistWindow(m.artist, lay.vw, lay.queueRows())
				if row >= len(entries) || entries[row] == -1 {
					return m, nil
				}
				m.artist.sel = entries[row]
			}
			m.pageLeft, m.focus = false, focusQueue
			if menu {
				if m.page.open {
					return m.openRowMenu(&m.page)
				}
				if t, ok := m.artist.chosen(); !ok || t.Kind == "artist" {
					return m, nil
				}
				return m.openSongMenu()
			}
			return m.rightEnter()
		}
	}
	return m, nil
}
