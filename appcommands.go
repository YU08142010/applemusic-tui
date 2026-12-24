package main

// The commands of ":" that are about amtui itself and whole lists: the settings
// file, restarting, links, and the queue and library as a whole.

import (
	"bytes"
	"encoding/base64"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// restartEnv tells the amtui a restart starts to bring the queue back.
const restartEnv = "AMTUI_RESTARTED"

// What reaches outside amtui; vars so tests can stand in.
var (
	shareURL         = func(e *engine.Engine, kind, id string) (string, error) { return e.ShareURL(kind, id) }
	createPlaylistOf = func(e *engine.Engine, name string, songs []string) error { return e.CreatePlaylistOf(name, songs) }
	copyText         = toClipboard
	openURL          = inBrowser
)

type (
	editedMsg struct {
		err    error
		before []byte // the file as the editor found it
	}
	shuffleSongsMsg struct {
		items []engine.LibraryItem
		err   error
	}
)

func (m model) say(note string) model {
	m.note, m.noteAt = note, m.t
	return m
}

func configPath() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "config.toml")
}

// editorCommand opens path in $VISUAL, else $EDITOR, else one that is there.
// The variable may hold arguments, so the shell reads it, as git does.
func editorCommand(path string) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
		for _, name := range []string{"nvim", "vim", "nano"} {
			if _, err := exec.LookPath(name); err == nil {
				editor = name
				break
			}
		}
	}
	c := exec.Command("/bin/sh", "-c", editor+` "$@"`, "sh", path)
	// the terminal itself: what frames are written through is not one
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c
}

// editing is set while an editor has the terminal, where Ctrl+C is its own.
var editing atomic.Bool

type editorRun struct{ *exec.Cmd }

func (e editorRun) Run() error {
	editing.Store(true)
	defer editing.Store(false)
	return e.Cmd.Run()
}

func (editorRun) SetStdin(r io.Reader)  {}
func (editorRun) SetStdout(w io.Writer) {}
func (editorRun) SetStderr(w io.Writer) {}

func (m model) editSettings() (tea.Model, tea.Cmd) {
	path := configPath()
	if path == "" {
		return m.say("no home directory for config.toml"), nil
	}
	writeDefaultConfig() // only if there is none
	before, err := os.ReadFile(path)
	if err != nil {
		return m.say(err.Error()), nil
	}
	return m, tea.Exec(editorRun{editorCommand(path)}, func(err error) tea.Msg { return editedMsg{err, before} })
}

// edited is the screen coming back from the editor.
func (m model) edited(msg editedMsg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{tea.ClearScreen}
	if !m.noMouse { // leaving for the editor turned it off
		cmds = append(cmds, tea.EnableMouseCellMotion)
	}
	if m.gfx != nil {
		m.gfx.rows = nil // the pictures are gone from the screen
	}
	now, _ := os.ReadFile(configPath())
	switch {
	case msg.err != nil:
		m = m.say("editor: " + msg.err.Error())
	case bytes.Equal(now, msg.before):
		// also a windowed editor, which returns while still open
		m = m.say("config.toml unchanged · after saving, reload settings")
	default:
		var cmd tea.Cmd
		m, cmd = m.reloadSettings()
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// startSettings are read once, so a change to one waits for a restart.
var startSettings = []string{
	"browser.headless", "browser.require_chrome", "browser.terminal_sign_in",
	"apple.language", "apple.country", "playback.autoplay", "ui.video", "artwork.mosaic",
}

// reloadSettings reads config.toml again and applies it to what is running:
// what is playing and what is on screen stay.
func (m model) reloadSettings() (model, tea.Cmd) {
	old, lib, focus, videos, noMouse := m.cfg, m.lib, m.focus, m.videos, m.noMouse
	at, styled := m.layoutAt, lowerSetting(m.cfg, keyVizStyle)
	m.cfg, m.mistakes = loadConfig(), loadConfigMistakes()
	m.seekBy = 0
	m = m.applySettings()

	m.videos, m.focus = videos, focus // the player was started with or without
	order := m.lib.order
	m.lib, m.lib.order = lib, order
	if !slices.Contains(m.lib.sections(), m.lib.sec) {
		m.lib.showSection(m.lib.sections()[0])
	}

	m.layouts, m.layoutAt = configLayouts(m.cfg), standardLayout
	if i := slices.IndexFunc(m.layouts, func(l namedLayout) bool { return l.name == at }); i > 0 {
		m = m.useLayout(i)
	}
	if styled != lowerSetting(m.cfg, keyVizStyle) || !slices.Contains(vizRotation(m.cfg), m.vizMode) {
		m.vizMode = startVizMode(m.cfg)
	}

	if !slices.ContainsFunc([]string{"theme.name", "theme.day", "theme.night"}, func(key string) bool {
		return configString(m.cfg, key) == randomTheme
	}) {
		randomPick = "" // asked for again, it is drawn again
	}
	t := themeAt(m.cfg, timeNow())
	m.themeFor, m.themeName = themeNameAt(m.cfg, timeNow()), t.name
	applyTheme(t)
	m.applyAutoTheme()

	if configString(old, "lastfm.api_key") != configString(m.cfg, "lastfm.api_key") ||
		configString(old, "lastfm.api_secret") != configString(m.cfg, "lastfm.api_secret") {
		m.scrobbler = newScrobbler(m.cfg)
	}
	m.layoutPick, m.eqPick = nil, nil
	m.panelData()

	var waits []string
	for _, key := range startSettings {
		if configString(old, key) != configString(m.cfg, key) {
			waits = append(waits, key)
		}
	}
	note := "settings reloaded"
	if len(waits) > 0 {
		note += " · restart for " + strings.Join(waits, ", ")
	}
	m = m.say(note)
	m, listen := m.listenForLayout()
	m, sing := m.karaokeStep()
	cmds := []tea.Cmd{listen, sing}
	switch {
	case noMouse && !m.noMouse:
		cmds = append(cmds, tea.EnableMouseCellMotion)
	case !noMouse && m.noMouse:
		cmds = append(cmds, tea.DisableMouse)
	}
	return m, tea.Batch(cmds...)
}

func (m model) checkSettings() (tea.Model, tea.Cmd) {
	m.mistakes = loadConfigMistakes()
	if len(m.mistakes) == 0 {
		return m.say("no mistakes in config.toml"), nil
	}
	return m, nil
}

// restartApp quits, saving the queue for the amtui that main then starts.
func (m model) restartApp() (tea.Model, tea.Cmd) {
	if !m.resume {
		m.dropResume() // not the queue of some earlier run
		m.resume = true
	}
	m.saved = resumeState{} // write it whatever has moved
	m.restart = true
	return m.quit()
}

func (m model) aboutBox() string {
	const w = dialogWidth
	path := configPath()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(path, home+"/"); ok {
			path = "~/" + rest
		}
	}
	center := lipgloss.NewStyle().Width(w).Align(lipgloss.Center)
	lines := []string{
		"",
		center.Bold(true).Foreground(fgBright).Render(ansi.Truncate("amtui "+version, w-2, "…")),
		center.Foreground(fgDim).Render(ansi.TruncateLeft(path, max(0, width(path)-(w-2)), "…")),
		"",
	}
	for i := range lines {
		lines[i] = pad(lines[i], w)
	}
	return lipgloss.NewStyle().Border(borderStyle).BorderForeground(accent).
		Render(strings.Join(lines, "\n"))
}

// linkOf runs do with the Apple Music web address of a song, album or playlist.
func (m model) linkOf(t engine.Track, done string, do func(string) error) (tea.Model, tea.Cmd) {
	eng, kind := m.eng, t.Kind
	if kind == "" {
		kind = "song"
	}
	return m.say("asking for the link…"), func() tea.Msg {
		url, err := shareURL(eng, kind, t.ID)
		if err == nil {
			err = do(url)
		}
		if err != nil {
			return scrobbleMsg(err.Error()) // a note that ends no loading
		}
		return scrobbleMsg(done + url)
	}
}

// clipboardTool is the command that takes text for this session's clipboard,
// nil if there is none.
func clipboardTool() []string {
	var tools [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append(tools, []string{"wl-copy"})
	}
	if os.Getenv("DISPLAY") != "" {
		tools = append(tools, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	for _, tool := range tools {
		if _, err := exec.LookPath(tool[0]); err == nil {
			return tool
		}
	}
	return nil
}

// toClipboard uses the session's tool, else asks the terminal (OSC 52), which
// also reaches the clipboard over SSH.
func toClipboard(s string) error {
	tool := clipboardTool()
	if tool == nil {
		_, err := os.Stdout.WriteString("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(s)) + "\a")
		return err
	}
	c := exec.Command(tool[0], tool[1:]...)
	c.Stdin = strings.NewReader(s)
	return c.Run()
}

func inBrowser(url string) error {
	c := exec.Command("xdg-open", url)
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// queueSongs are the songs of the queue, which a playlist can hold.
func (m model) queueSongs() []string {
	var ids []string
	for _, t := range m.st.Queue {
		if t.ID != "" && t.Kind != videoKind && t.Kind != "station" {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func (m model) askPlaylistName() (tea.Model, tea.Cmd) {
	m.menu = &popupMenu{kind: menuName, songs: m.queueSongs()}
	return m, nil
}

// confirmPlaylist asks before the queue is written to the account.
func (m model) confirmPlaylist(name string, songs []string) (tea.Model, tea.Cmd) {
	m.menu = nil
	question := "Save queue as “" + ansi.Truncate(name, dialogWidth-18, "…") + "”?"
	m.confirm = &clearQuestion{ask: question, yes: "  Save   ", sel: clearNo, do: func(m model) (tea.Model, tea.Cmd) {
		eng := m.eng
		m = m.say("saving " + name + "…")
		return m.act("saved "+name, func() error { return createPlaylistOf(eng, name, songs) })
	}}
	return m, nil
}

func (m model) shuffleLibrary() (tea.Model, tea.Cmd) {
	if m.lib.loaded[secSongs] {
		return m.shuffleSongs(m.lib.lists[secSongs])
	}
	eng := m.eng
	return m.say("reading your songs…"), func() tea.Msg {
		items, err := eng.LibrarySection(sectionSource[secSongs])
		return shuffleSongsMsg{items, err}
	}
}

func (m model) shuffleSongs(list []libEntry) (tea.Model, tea.Cmd) {
	if len(list) == 0 {
		return m.say("no songs in the library"), nil
	}
	shuffle := true
	return m.playSongs(list, rand.IntN(len(list)), sectionNames[secSongs], sectionNames[secSongs], &shuffle)
}

func (m model) askClearHistory() (tea.Model, tea.Cmd) {
	return m.askToClear("Clear search history?", func(m model) (tea.Model, tea.Cmd) {
		if err := os.Remove(historyFile()); err != nil && !os.IsNotExist(err) {
			return m.say(err.Error()), nil
		}
		m.history = nil
		return m.say("search history cleared"), nil
	})
}
