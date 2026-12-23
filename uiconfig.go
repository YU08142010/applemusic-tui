package main

// The settings of the config file that change how the screen is laid out and
// drawn.

import (
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	defaultQueueWidth = 42 // percent of the screen
	defaultVolumeStep = 5
)

// The values each of these settings can take.
var (
	borderStyles = map[string]lipgloss.Border{
		"rounded": lipgloss.RoundedBorder(), "square": lipgloss.NormalBorder(),
		"double": lipgloss.DoubleBorder(), "none": lipgloss.HiddenBorder(),
	}
	scrollSpeeds = map[string]float64{"slow": 0.45, "normal": marqueeStep, "fast": 0.12}
)

// Set from the config like the theme's colors, and read wherever they are drawn.
var (
	borderStyle   = lipgloss.RoundedBorder()
	explicitGlyph = explicitMark
)

func lowerSetting(cfg map[string]string, key string) string {
	return strings.ToLower(configString(cfg, key))
}

// rangeSetting is a number from lo to hi, or def.
func rangeSetting(cfg map[string]string, key string, def, lo, hi int) int {
	if n, err := strconv.Atoi(configString(cfg, key)); err == nil && n >= lo && n <= hi {
		return n
	}
	return def
}

// sectionNamed is the library section of that name, in any case.
func sectionNamed(name string) (int, bool) {
	for i, n := range sectionNames {
		if strings.EqualFold(n, name) {
			return i, true
		}
	}
	return 0, false
}

// sectionList reads `["Albums", "Radio"]`, or the same without the brackets.
func sectionList(value string) []string {
	var out []string
	for _, item := range strings.Split(strings.Trim(value, "[] "), ",") {
		if item = strings.Trim(item, `"' `); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func (m model) applyUI() model {
	on := func(key string) bool { return configBool(m.cfg, key, true) }
	m.noQueue, m.noLyrics = !on("ui.show_queue"), !on("ui.show_lyrics")
	m.noViz, m.noHints = !on("visualizer.enabled"), !on("ui.show_hints")
	m.noMouse = !on("ui.mouse")
	m.queueWidth = rangeSetting(m.cfg, "ui.queue_width", defaultQueueWidth, 25, 60)
	m.volumeBy = rangeSetting(m.cfg, "ui.volume_step", defaultVolumeStep, 1, 50)
	m.remaining = lowerSetting(m.cfg, "ui.time") == "remaining"
	m.scrollStep = scrollSpeeds[lowerSetting(m.cfg, "ui.scroll_speed")]

	var ok bool
	if borderStyle, ok = borderStyles[lowerSetting(m.cfg, "ui.border")]; !ok {
		borderStyle = borderStyles["rounded"]
	}
	explicitGlyph = explicitMark
	if !on("ui.nerd_icons") {
		explicitGlyph = "E"
	}

	m.lib.order = nil
	for _, name := range sectionList(configString(m.cfg, "ui.library")) {
		if sec, ok := sectionNamed(name); ok && !slices.Contains(m.lib.order, sec) {
			m.lib.order = append(m.lib.order, sec)
		}
	}
	shown := m.lib.sections()
	start := shown[0]
	if sec, ok := sectionNamed(configString(m.cfg, "ui.start_section")); ok && slices.Contains(shown, sec) {
		start = sec
	}
	m.lib.showSection(start)
	return m
}

// sections is what the library's menu lists, in its order.
func (l libraryView) sections() []int {
	if len(l.order) > 0 {
		return l.order
	}
	all := make([]int, secCount)
	for i := range all {
		all[i] = i
	}
	return all
}

// Update keeps the keys off a queue that is not on the screen.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	n, ok := next.(model)
	if !ok {
		return next, cmd
	}
	if n.focus == focusQueue && !n.lib.open && !n.rightOpen() && n.w > 0 && n.layout().leftW == 0 {
		n.focus = focusPlayer
	}
	if n.focus == focusLyrics && n.w > 0 && !n.lyricsShown() {
		n.focus = focusQueue
		if !n.lib.open && !n.rightOpen() && n.layout().leftW == 0 {
			n.focus = focusPlayer
		}
	}
	if covers := n.chartCovers(); covers != nil { // and reads what came into sight
		cmd = tea.Batch(cmd, covers)
	}
	return n, cmd
}

func (m model) volumeStep() int {
	if m.volumeBy > 0 {
		return m.volumeBy
	}
	return defaultVolumeStep
}

// programOptions are how the screen is taken over.
func (m model) programOptions() []tea.ProgramOption {
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	// Cell motion rather than all motion: the app only reacts to clicks and the
	// wheel, and all-motion floods the loop with a message per pointer move.
	if !m.noMouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	return opts
}
