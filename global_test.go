package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestHeadersFollowTheWritingSystem(t *testing.T) {
	for name, want := range map[string]string{
		"Abba": "A", "Émile": "E", "Øde": "O", "Łzy": "L", "(Intro)": "#", "1999": "#", "": "#",
		"Ελλάδα": "Ελληνικά", "Кино": "Кириллица", "아이유": "한글", "فيروز": "العربية",
		"עברית": "עברית", "हिन्दी": "देवनागरी", "ไทย": "ไทย", "あい": "かな", "ｱｲ": "かな",
		"周杰倫": "漢字", "漢字": "漢字",
	} {
		if got := sectionOf(name); got != want {
			t.Errorf("sectionOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSortedWithinEachScript(t *testing.T) {
	var items []engine.LibraryItem
	for _, n := range []string{"9", "周", "カ", "あ", "Яна", "Йод", "Ива", "하", "가", "Zed", "abba"} {
		items = append(items, engine.LibraryItem{Track: engine.Track{Title: n}})
	}
	var got []string
	for _, e := range sortEntries(secArtists, items) {
		got = append(got, e.Title)
	}
	want := []string{"abba", "Zed", "Ива", "Йод", "Яна", "가", "하", "あ", "カ", "周", "9"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
}

// The drawn cover text asks for a font that has the character, whatever it is.
func TestFontIsSoughtForTheCharacter(t *testing.T) {
	dir := t.TempDir()
	asked := filepath.Join(dir, "asked")
	os.WriteFile(filepath.Join(dir, "fc-list"), []byte("#!/bin/sh\necho \"$1\" >>"+asked+"\n"), 0o755)
	t.Setenv("PATH", dir)
	delete(noFont, 'ก') // asked for again when the test is repeated
	fontFor('ก')
	b, _ := os.ReadFile(asked)
	if !strings.Contains(string(b), ":charset=e01:") {
		t.Fatalf("asked %q", b)
	}
}
