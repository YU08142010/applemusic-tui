package main

// Apple goes on listing what was just deleted for a while, so amtui remembers
// it and leaves it out of what it reads.

import (
	"slices"
	"strings"

	"github.com/YU08142010/applemusic-tui/engine"
)

// goneFor is how long, in seconds, a deleted song or album is left out: it can
// be added again elsewhere. A deleted playlist never comes back.
const goneFor = 5 * 60

// forget remembers that the key, an id or "playlist/song", was deleted.
func (m *model) forget(key string) {
	if m.gone == nil {
		m.gone = map[string]float64{}
	}
	m.gone[key] = m.t
}

// isGone is whether any of these keys was deleted.
func (m model) isGone(keys ...string) bool {
	for _, k := range keys {
		at, ok := m.gone[k]
		if ok && (strings.HasPrefix(k, "p.") || m.t-at < goneFor) {
			return true
		}
	}
	return false
}

// withoutGone is the items that were not deleted.
func (m model) withoutGone(items []engine.LibraryItem) []engine.LibraryItem {
	if len(m.gone) == 0 {
		return items
	}
	return slices.DeleteFunc(slices.Clone(items), func(it engine.LibraryItem) bool { return m.isGone(it.ID) })
}

// tracksKept is what was read of an opened list, without what was deleted.
func (m model) tracksKept(msg libraryTracksMsg) []engine.LibraryItem {
	if len(m.gone) == 0 || msg.id != m.lib.opened.ID {
		return msg.items
	}
	catalog := strings.HasPrefix(msg.id, "pl.") || strings.Trim(msg.id, "0123456789") == ""
	return slices.DeleteFunc(slices.Clone(msg.items), func(it engine.LibraryItem) bool {
		// an album or playlist of Apple's keeps a song taken out of the library
		return m.isGone(msg.id+"/"+it.ID) || !catalog && m.isGone(it.ID)
	})
}

// added forgets what may have been put back.
func (m *model) added() {
	for k := range m.gone {
		if !strings.HasPrefix(k, "p.") || strings.Contains(k, "/") {
			delete(m.gone, k)
		}
	}
}
