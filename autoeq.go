package main

// The Auto preset, which follows the genre of the song that is playing, and the
// mark on explicit songs.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// explicitMark is the boxed E of the Nerd Fonts (nf-md-alpha_e_box).
const explicitMark = "\U000f0b0c"

// explicit is what follows the title of an explicit song or album.
func explicit(is bool) string {
	if !is {
		return ""
	}
	return " " + colored(fgFaint, false, explicitMark)
}

// fitName shortens a title, and then what follows it, to leave a row of room
// cells its mark. The title keeps at least half of them.
func fitName(title, tail string, isExplicit bool, room int) (string, string) {
	room -= width(explicit(isExplicit))
	title = ansi.Truncate(title, max(1, room-width(tail), room/2), "…")
	return title, ansi.Truncate(tail, max(0, room-width(title)), "…")
}

const autoName = "Auto"

// genrePresets names the preset for each of Apple's genres. The rest are flat.
var genrePresets = map[string]string{
	"Pop": "Pop", "J-Pop": "Pop", "K-Pop": "Pop",
	"Rock": "Rock", "Alternative": "Rock", "Metal": "Rock",
	"Hip-Hop/Rap": "Hip-Hop",
	"Electronic":  "Electronic", "Dance": "Electronic",
	"Jazz":              "Jazz",
	"Classical":         "Classical",
	"Singer/Songwriter": "Acoustic", "Folk": "Acoustic", "Country": "Acoustic",
	"R&B/Soul": "Bass Boost",
}

// genreGains goes by the song's own genre, the first one Apple lists. The
// config's choice comes before the built-in one.
func (m model) genreGains(genres []string) [10]int {
	if len(genres) > 0 {
		name, ok := m.genres[strings.ToLower(genres[0])]
		if !ok {
			name = genrePresets[genres[0]]
		}
		if p := presetNamed(name); p != nil {
			return p.gains
		}
	}
	return [10]int{}
}

type genreMsg struct {
	id     string
	genres []string
}

// askGenre looks up what is playing, if Auto is on. A song whose genre cannot
// be read plays flat.
func (m model) askGenre() (model, tea.Cmd) {
	id, eng := m.st.Now.ID, m.eng
	if !m.eqAuto || id == "" || eng == nil {
		return m, nil
	}
	m.autoFor = id
	return m, func() tea.Msg {
		genres, _ := eng.Genres(id)
		return genreMsg{id, genres}
	}
}

// useAuto turns Auto on. The gains stay as they are until the genre arrives.
func (m model) useAuto() (model, tea.Cmd) {
	m.eqAuto, m.eqOff = true, false
	m, save := m.commitEQ()
	m, ask := m.askGenre()
	return m, tea.Batch(save, ask)
}

func (m model) takeGenre(msg genreMsg) (model, tea.Cmd) {
	if !m.eqAuto || msg.id != m.st.Now.ID {
		return m, nil
	}
	m.eqGains = m.genreGains(msg.genres)
	return m.commitEQ()
}
