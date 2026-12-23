package main

// More layouts than one: [ui.layout] is the standard, each [ui.layouts.<name>]
// another, and L goes through them.

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/visualizer"

	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	layoutPrefix   = "ui.layouts."
	keyLayoutNames = "ui.layouts" // the names, in the file's order; made by parseConfig
	standardLayout = "standard"
)

var layoutKeys = []string{"columns", "rows", "widths", "heights", "visualizer_style"}

type namedLayout struct {
	name string
	spec *tileSpec // nil for the standard one without [ui.layout]
	viz  string    // visualizer_style, "" to leave it
}

// layoutNameOf is the layout a key belongs to.
func layoutNameOf(key string) (name, setting string, ok bool) {
	rest, ok := strings.CutPrefix(key, layoutPrefix)
	i := strings.LastIndexByte(rest, '.')
	if !ok || i <= 0 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// asLayout is a named layout's settings as [ui.layout]'s.
func asLayout(cfg map[string]string, name string) map[string]string {
	out := map[string]string{}
	for _, k := range layoutKeys {
		if v, ok := cfg[layoutPrefix+name+"."+k]; ok {
			out["ui.layout."+k] = v
		}
	}
	return out
}

// configLayouts is the standard layout and then the named ones that can be
// used.
func configLayouts(cfg map[string]string) []namedLayout {
	spec, _, _ := layoutSpec(cfg)
	out := []namedLayout{{standardLayout, spec, configString(cfg, keyVizStyle)}}
	for _, name := range sectionList(cfg[keyLayoutNames]) {
		with := asLayout(cfg, name)
		if spec, _, problem := layoutSpec(with); problem == "" && spec != nil && name != standardLayout {
			out = append(out, namedLayout{name, spec, with[keyVizStyle]})
		}
	}
	return out
}

func layoutFile() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "layout")
}

func (m model) layoutIndex() int {
	return max(0, slices.IndexFunc(m.layouts, func(l namedLayout) bool { return l.name == m.layoutAt }))
}

func (m model) layoutName() string {
	if len(m.layouts) == 0 {
		return standardLayout
	}
	return m.layouts[m.layoutIndex()].name
}

// useLayout puts the Player tab's panels where layout i has them.
func (m model) useLayout(i int) model {
	l := m.layouts[i]
	m.layoutAt, m.tile = l.name, l.spec
	m = m.applyPanels()
	if mode, ok := vizNamed(l.viz); ok && slices.Contains(vizRotation(m.cfg), mode) {
		m.vizMode = mode
	}
	return m
}

// startLayout is the layout used last, if it is still there.
func (m model) startLayout() model {
	m.layouts = configLayouts(m.cfg)
	m.layoutAt = standardLayout
	if len(m.layouts) == 1 {
		return m
	}
	b, _ := os.ReadFile(layoutFile())
	name := strings.TrimSpace(string(b))
	if i := slices.IndexFunc(m.layouts, func(l namedLayout) bool { return l.name == name }); i > 0 {
		return m.useLayout(i)
	}
	return m
}

// showLayout puts layout i on the Player tab, to be remembered for the next
// start.
func (m model) showLayout(i int) (model, tea.Cmd) {
	m.closeRight()
	m.lib.open = false
	m = m.useLayout(i)
	if p := layoutFile(); p != "" && os.MkdirAll(filepath.Dir(p), 0o755) == nil {
		_ = os.WriteFile(p, []byte(m.layoutAt+"\n"), 0o644)
	}
	m.note, m.noteAt = "layout: "+m.layoutAt, m.t
	m.readOldLibraryAgain()
	return m.listenForLayout()
}

// listenForLayout captures sound if the layout shown has a use for it.
func (m model) listenForLayout() (model, tea.Cmd) {
	if m.noViz { // nothing left to listen for
		m.closeVisualizerAsync()
	}
	if m.vizService == nil && !m.vizOpening && !m.vizTerminal && !m.noViz && m.eng != nil {
		m.vizOpening = true
		return m, openVisualizerCmd(visualizer.OpenSystemSource)
	}
	return m, nil
}
