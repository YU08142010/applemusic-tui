package main

import "testing"

func TestArrowsMoveBetweenTheLibraryPanes(t *testing.T) {
	m := libModel(t, 100, 34)
	at := func(keys string, level int) {
		t.Helper()
		if m, _ = typeKeys(t, m, keys); m.lib.level != level {
			t.Fatalf("%s: level %d, want %d", keys, m.lib.level, level)
		}
	}
	at("left", levelMenu)
	at("right", levelList)
	at("right", levelList)
	at("left", levelMenu)

	// an opened playlist: the buttons take the arrows first
	at("right", levelList)
	at("enter", levelOpen)
	m = feed(m, libraryTracksMsg{id: m.lib.opened.ID, items: libItems("song", "One", "Two")})
	if m, _ = typeKeys(t, m, "right"); !m.lib.shuf || m.lib.level != levelOpen {
		t.Fatal("→ on Play goes to Shuffle")
	}
	if m, _ = typeKeys(t, m, "left"); m.lib.shuf || m.lib.level != levelOpen {
		t.Fatal("← on Shuffle goes to Play")
	}
	at("left", levelMenu)
	at("right", levelList)
}

func TestLeftLeavesASongRowAndAFilteredList(t *testing.T) {
	m := libModel(t, 100, 34)
	for range secSongs {
		m, _ = typeKeys(t, m, "down")
	}
	m, _ = typeKeys(t, m, "right", "down", "left")
	if m.lib.level != levelMenu {
		t.Fatal("← from a song goes to the menu")
	}
	m, _ = typeKeys(t, m, "right", "f", "a", "left")
	if m.lib.level != levelList || m.lib.query() != "a" {
		t.Fatal("← while typing a filter stays in it")
	}
	m, _ = typeKeys(t, m, "down", "left")
	if m.lib.level != levelMenu || m.lib.query() != "" {
		t.Fatalf("← from the matches: %d %q", m.lib.level, m.lib.query())
	}
}

func TestArrowsStillSeekFromTheTransport(t *testing.T) {
	m := libModel(t, 100, 34)
	m.st.Dur = 1000
	m.focus = focusPlayer
	if m, _ = typeKeys(t, m, "right"); m.lib.level != levelMenu {
		t.Fatal("the transport has the arrows")
	}
}
