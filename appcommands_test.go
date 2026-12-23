package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func appModel(t *testing.T) model {
	t.Helper()
	m := boundModel(t, "")
	m.eng = &engine.Engine{}
	return m
}

func writeConfig(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(configDir(), "config.toml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func firstFound(m model, query string) string {
	m.palette = &palette{query: query}
	if found := m.paletteMatches(); len(found) > 0 {
		return found[0].name
	}
	return ""
}

func TestAppCommandsAreFoundByOtherWords(t *testing.T) {
	m := appModel(t)
	for query, want := range map[string]string{
		"setting": "Settings", "settings": "Settings", "config": "Settings", "preferences": "Settings",
		"reload settings": "Reload settings", "restart amtui": "Restart amtui", "version": "About amtui",
		"share": "Playing song: copy link", "web": "Playing song: open in browser",
		"shuffle library": "Shuffle library", "save queue": "Save queue as playlist",
		"mistakes": "Check settings", "search history": "Clear search history",
	} {
		if got := firstFound(m, query); got != want {
			t.Errorf("%q finds %q, want %q", query, got, want)
		}
	}
	for _, name := range paletteNames(m) {
		if !knownCommand(m.cfg, name) {
			t.Errorf("[commands] cannot name %q", name)
		}
	}
}

func TestEditorComesFromTheEnvironment(t *testing.T) {
	path := "/tmp/a dir/config.toml"
	t.Setenv("VISUAL", "vis --wait")
	t.Setenv("EDITOR", "ed")
	c := editorCommand(path)
	if got := c.Args[len(c.Args)-1]; got != path {
		t.Errorf("path: %q", got)
	}
	if !strings.HasPrefix(c.Args[2], "vis --wait ") {
		t.Errorf("%q", c.Args)
	}
	t.Setenv("VISUAL", "")
	if c = editorCommand(path); !strings.HasPrefix(c.Args[2], "ed ") {
		t.Errorf("%q", c.Args)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "nano"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "")
	t.Setenv("PATH", bin)
	if c = editorCommand(path); !strings.HasPrefix(c.Args[2], "nano ") {
		t.Errorf("%q", c.Args)
	}
	// the editor gets the terminal itself, not the writer frames go through
	if c.Stdin != os.Stdin || c.Stdout != os.Stdout || c.Stderr != os.Stderr {
		t.Error("not the terminal")
	}
}

func TestSettingsMakesTheFileOnlyWhenMissing(t *testing.T) {
	m := appModel(t)
	p := filepath.Join(configDir(), "config.toml")
	next, cmd := m.editSettings()
	if cmd == nil {
		t.Fatal("no editor")
	}
	if b, _ := os.ReadFile(p); !slices.Equal(b, defaultConfig) {
		t.Error("not made from the example")
	}
	writeConfig(t, "[ui]\nvolume_step = 7\n")
	_, _ = next.(model).editSettings()
	if b, _ := os.ReadFile(p); string(b) != "[ui]\nvolume_step = 7\n" {
		t.Errorf("overwritten: %q", b)
	}
}

func TestBackFromTheEditor(t *testing.T) {
	m := appModel(t)
	writeConfig(t, "[ui]\nvolume_step = 7\n")
	before, _ := os.ReadFile(filepath.Join(configDir(), "config.toml"))
	// an editor that came back at once, as windowed ones do
	got := feed(m, editedMsg{before: before})
	if got.volumeBy == 7 || !strings.Contains(got.note, "unchanged") {
		t.Errorf("volume %d, note %q", got.volumeBy, got.note)
	}
	writeConfig(t, "[ui]\nvolume_step = 9\nvolume_stp = 1\n")
	got = feed(m, editedMsg{before: before})
	if got.volumeBy != 9 || len(got.mistakes) != 1 {
		t.Errorf("volume %d, mistakes %+v", got.volumeBy, got.mistakes)
	}
	got = feed(m, editedMsg{err: errors.New("exit status 127"), before: before})
	if !strings.Contains(got.note, "editor") {
		t.Errorf("note %q", got.note)
	}
}

func TestReloadSettings(t *testing.T) {
	m := appModel(t)
	m.videos = false
	writeConfig(t, "[ui]\nseek_seconds_typo = 1\n[playback]\nseek_seconds = 11\n[theme]\nname = \"nord\"\n"+
		"[keys]\nshuffle = \"z\"\n[commands]\nmine = \"shuffle\"\n[ui.layout]\ncolumns = [[\"queue\"]]\n"+
		"[ui.layouts.two]\ncolumns = [[\"queue\"], [\"lyrics\"]]\n[browser]\nheadless = false\n")
	m.lib.open = false
	at, playing := m.st.Pos, m.st.Now.ID
	m = runNamed(t, m, "Reload settings")
	if m.seekStep().Seconds() != 11 || m.themeName != "nord" || len(m.layouts) != 2 {
		t.Errorf("seek %v, theme %q, %d layouts", m.seekStep(), m.themeName, len(m.layouts))
	}
	if !slices.Equal(m.keys.of("shuffle"), []string{"z"}) || !slices.Contains(paletteNames(m), "mine") {
		t.Error("keys or commands not read")
	}
	if len(m.mistakes) != 1 {
		t.Errorf("%+v", m.mistakes)
	}
	if !strings.Contains(m.note, "browser.headless") {
		t.Errorf("note %q", m.note)
	}
	if m.lib.open || m.st.Pos != at || m.st.Now.ID != playing {
		t.Error("what was going on changed")
	}
	// a setting taken out goes back to what it is without one
	writeConfig(t, "")
	m = runNamed(t, m, "Reload settings")
	if m.seekStep() != defaultSeekStep || len(m.layouts) != 1 || !slices.Equal(m.keys.of("shuffle"), []string{"s"}) {
		t.Errorf("seek %v, %d layouts", m.seekStep(), len(m.layouts))
	}
}

func TestReloadKeepsTheLibraryPlace(t *testing.T) {
	m := libModel(t, 160, 48)
	m.lib.showSection(secSongs)
	m.lib.level, m.lib.sel = levelList, 3
	writeConfig(t, "[ui]\nstart_tab = \"Player\"\nstart_section = \"Radio\"\n")
	m = runNamed(t, m, "Reload settings")
	if !m.lib.open || m.lib.sec != secSongs || m.lib.sel != 3 || m.lib.level != levelList {
		t.Errorf("open %v sec %d sel %d level %d", m.lib.open, m.lib.sec, m.lib.sel, m.lib.level)
	}
}

func TestCheckSettings(t *testing.T) {
	m := appModel(t)
	writeConfig(t, "[ui]\nvolume_step = 7\n")
	if m = runNamed(t, m, "Check settings"); len(m.mistakes) != 0 || !strings.Contains(m.note, "no mistakes") {
		t.Errorf("%+v %q", m.mistakes, m.note)
	}
	writeConfig(t, "[ui]\nvolume_stp = 7\n")
	if m = runNamed(t, m, "Check settings"); len(m.mistakes) != 1 || !m.configDialogOpen() {
		t.Errorf("%+v", m.mistakes)
	}
}

func TestAbout(t *testing.T) {
	m := runNamed(t, appModel(t), "About amtui")
	if !m.aboutOpen {
		t.Fatal("not open")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"amtui " + version, "config.toml"} {
		if !strings.Contains(view, want) {
			t.Errorf("no %q:\n%s", want, view)
		}
	}
	if m = hit(t, m, "enter"); m.aboutOpen {
		t.Error("still open")
	}
}

func TestClearSearchHistoryAsksFirst(t *testing.T) {
	m := appModel(t)
	remember(engine.Track{ID: "1", Kind: "song", Title: "A"})
	m = runNamed(t, m, "Clear search history")
	if m.confirm == nil || m.confirm.sel != clearNo {
		t.Fatal("not asked, or Cancel is not the default")
	}
	if m = hit(t, m, "enter"); len(loadHistory()) != 1 {
		t.Fatal("Cancel cleared it")
	}
	m = runNamed(t, m, "Clear search history")
	if m = hit(t, m, "y"); len(loadHistory()) != 0 || len(m.history) != 0 {
		t.Error("not cleared")
	}
}

func TestSaveQueueAsPlaylist(t *testing.T) {
	var name string
	var ids []string
	old := createPlaylistOf
	t.Cleanup(func() { createPlaylistOf = old })
	createPlaylistOf = func(_ *engine.Engine, n string, songs []string) error { name, ids = n, songs; return nil }

	m := appModel(t)
	m.st.Queue = append(m.st.Queue, engine.Track{ID: "v", Kind: videoKind})
	m = runNamed(t, m, "Save queue as playlist")
	if m.menu == nil || m.menu.kind != menuName {
		t.Fatal("no name asked")
	}
	m, _ = typeKeys(t, m, "m", "i", "x", "enter")
	if m.confirm == nil || m.confirm.sel != clearNo || name != "" {
		t.Fatal("not asked before writing")
	}
	if !strings.Contains(ansi.Strip(m.confirmDialog()), "Save") {
		t.Errorf("%s", ansi.Strip(m.confirmDialog()))
	}
	next, cmd := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	if cmd == nil {
		t.Fatal("nothing done")
	}
	cmd()
	if name != "mix" || !slices.Equal(ids, []string{"1", "5", "6"}) || next.(model).confirm != nil {
		t.Errorf("%q %q", name, ids)
	}
}

func TestLinkOfTheSong(t *testing.T) {
	var copied, opened string
	link, clip, browse := shareURL, copyText, openURL
	t.Cleanup(func() { shareURL, copyText, openURL = link, clip, browse })
	shareURL = func(_ *engine.Engine, kind, id string) (string, error) {
		return "https://music.apple.com/x/" + kind + "/" + id, nil
	}
	copyText = func(s string) error { copied = s; return nil }
	openURL = func(s string) error { opened = s; return nil }

	m := appModel(t)
	m.palette = &palette{query: "Playing song: copy link"}
	_, cmd := m.runPalette(0)
	msg := cmd()
	if copied != "https://music.apple.com/x/song/1" {
		t.Errorf("copied %q", copied)
	}
	if got := feed(m, msg); !strings.Contains(got.note, "copied") {
		t.Errorf("note %q", got.note)
	}
	m.focus, m.selIdx = focusQueue, 1
	m.palette = &palette{query: "Selected: open in browser"}
	_, cmd = m.runPalette(0)
	cmd()
	if opened != "https://music.apple.com/x/song/5" {
		t.Errorf("opened %q", opened)
	}
}

func TestClipboardToolForTheSession(t *testing.T) {
	bin := t.TempDir()
	for _, n := range []string{"wl-copy", "xclip"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("DISPLAY", ":0")
	if got := clipboardTool(); len(got) == 0 || got[0] != "wl-copy" {
		t.Errorf("%q", got)
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	if got := clipboardTool(); len(got) == 0 || got[0] != "xclip" {
		t.Errorf("%q", got)
	}
	t.Setenv("DISPLAY", "")
	if got := clipboardTool(); got != nil {
		t.Errorf("%q", got)
	}
}

func TestShuffleLibrary(t *testing.T) {
	m := appModel(t)
	m.lib.lists[secSongs] = []libEntry{{LibraryItem: engine.LibraryItem{Track: engine.Track{ID: "i.1", Kind: "song"}}}}
	m.lib.loaded[secSongs] = true
	got := runNamed(t, m, "Shuffle library")
	if !got.st.Shuffle || got.source != "Songs" || got.loading == "" {
		t.Errorf("shuffle %v source %q loading %q", got.st.Shuffle, got.source, got.loading)
	}
	// not read yet: read first, then played
	m.lib.loaded[secSongs], m.lib.lists[secSongs] = false, nil
	m.st.Queue = m.st.Queue[:1]
	got = runNamed(t, m, "Shuffle library")
	got = feed(got, shuffleSongsMsg{items: libItems("song", "A", "B")})
	if !got.st.Shuffle || got.source != "Songs" {
		t.Errorf("shuffle %v source %q", got.st.Shuffle, got.source)
	}
}

func TestRestartKeepsTheSong(t *testing.T) {
	m := appModel(t)
	m.resume = false
	m.st.QueuePos, m.st.Pos, m.eng = 1, 42*1e9, nil
	m.palette = &palette{query: "Restart amtui"}
	next, cmd := m.runPalette(0)
	got := next.(model)
	if !got.restart || cmd == nil {
		t.Fatal("not restarting")
	}
	r, ok := loadResume()
	if !ok || r.Index != 1 || r.Pos != 42 {
		t.Errorf("%+v %v", r, ok)
	}
	// the next run restores it even with resume off
	after := model{resumeOnce: true, eng: &engine.Engine{}}
	if after.restoreCmd() == nil {
		t.Error("not restored")
	}
}
