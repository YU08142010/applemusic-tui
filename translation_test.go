package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/lyrics"
)

// translatedModel is a playing model that asks for Japanese under the lines.
func translatedModel(t *testing.T) model {
	t.Helper()
	m, _ := panelModel(t, 200, 40, "queue", "lyrics")
	m.cfg["ui.lyrics_translation"] = "ja"
	m = m.applySettings()
	m.st.Pos = 30 * time.Second
	m.lyFor = "1"
	var l lyrics.Lyrics
	l.Synced = true
	for i := range 80 {
		l.Lines = append(l.Lines, lyrics.Line{At: time.Duration(i) * 5 * time.Second,
			Key: fmt.Sprintf("L%d", i), Text: fmt.Sprintf("line%02d", i), Trans: fmt.Sprintf("訳%02d", i)})
	}
	m.ly = l
	return m
}

func TestTranslationRowsUnderEachLine(t *testing.T) {
	m := translatedModel(t)
	rows := strings.Split(ansi.Strip(m.lyricsText(40, 11)), "\n")
	if len(rows) != 11 {
		t.Fatalf("%d rows", len(rows))
	}
	for i, r := range rows {
		if width(r) > 40 {
			t.Errorf("row %d is %d wide", i, width(r))
		}
	}
	// line 6 is being sung: in the middle, its translation under it
	if !strings.Contains(rows[5], "line06") || !strings.Contains(rows[6], "訳06") || !strings.Contains(rows[3], "line05") {
		t.Errorf("rows:\n%s", strings.Join(rows, "\n"))
	}
	m.ly.Lines[0].Trans = strings.Repeat("長い訳", 40)
	m.st.Pos = 0
	for _, r := range strings.Split(m.lyricsText(20, 7), "\n") {
		if width(r) > 20 {
			t.Errorf("%d wide: %q", width(r), ansi.Strip(r))
		}
	}
}

func TestTranslationCanBeHiddenAndIsOffByDefault(t *testing.T) {
	m := translatedModel(t)
	m.keys = allBound()
	next, _ := m.updateKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("T")})
	m = next.(model)
	if got := ansi.Strip(m.lyricsText(40, 11)); strings.Contains(got, "訳") {
		t.Errorf("still shown:\n%s", got)
	}
	plain, _ := panelModel(t, 200, 40, "queue", "lyrics")
	plain.ly = m.ly
	if got := ansi.Strip(plain.lyricsText(40, 11)); strings.Contains(got, "訳") {
		t.Errorf("shown unasked:\n%s", got)
	}
}

func TestAClickOnEitherRowSeeksItsLine(t *testing.T) {
	m := translatedModel(t)
	lay := m.layout()
	rows := lay.lh - 1
	view := strings.Split(ansi.Strip(m.lyricsText(lay.vw, rows)), "\n")
	for _, want := range []string{"line08", "訳08"} {
		row := -1
		for i, r := range view {
			if strings.Contains(r, want) {
				row = i
			}
		}
		if row < 0 {
			t.Fatalf("%s is not on screen:\n%s", want, strings.Join(view, "\n"))
		}
		next, _, ok := m.lyricsMouse(tea.MouseMsg{X: lay.lyr.x + 3, Y: lay.lyr.y + 2 + row,
			Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}, lay)
		if got := next.(model).st.Pos; !ok || got != 40*time.Second {
			t.Errorf("click on %s seeks to %v", want, got)
		}
	}
}

func TestTheTranslationIsFetchedAfterAppleLyricsOnly(t *testing.T) {
	old := appleTranslation
	t.Cleanup(func() { appleTranslation = old })
	var asked []string
	appleTranslation = func(_ lyricsSource, id, lang string) (string, error) {
		asked = append(asked, id+" "+lang)
		return `<tt><head><translations><translation xml:lang="ja-JP"><text for="L1">訳</text></translation></translations></head></tt>`, nil
	}
	m := translatedModel(t)
	m.lyBusy = true
	ly := lyrics.Lyrics{Lines: []lyrics.Line{{At: -1, Key: "L1", Text: "word"}}}
	next, cmd := m.Update(lyricsMsg{id: "1", ly: ly})
	m = next.(model)
	if cmd == nil {
		t.Fatal("nothing asked")
	}
	next, _ = m.Update(cmd())
	m = next.(model)
	if m.ly.Lines[0].Trans != "訳" || len(asked) != 1 || asked[0] != "1 ja" {
		t.Errorf("%+v asked %q", m.ly.Lines, asked)
	}
	// another song's answer is dropped
	m.lyFor, m.ly = "2", lyrics.Lyrics{Lines: []lyrics.Line{{Key: "L1", Text: "word"}}}
	next, _ = m.Update(translationMsg{id: "1", ttml: `<tt><translation xml:lang="ja"><text for="L1">古い</text></translation></tt>`})
	if got := next.(model).ly.Lines[0].Trans; got != "" {
		t.Errorf("stale translation %q", got)
	}
	// LRCLIB's lines have no keys, so there is nothing to ask for
	if _, cmd := m.Update(lyricsMsg{id: "2", ly: lyrics.Lyrics{Lines: []lyrics.Line{{At: -1, Text: "x"}}}}); cmd != nil {
		t.Error("asked about lyrics without keys")
	}
}
