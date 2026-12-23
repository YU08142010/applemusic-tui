package main

// Apple's translation of the lyrics, shown under each line when
// ui.lyrics_translation names a language. "T" hides and shows it.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type translator interface {
	TranslationTTML(id, lang string) (string, error)
}

type translationMsg struct{ id, ttml string }

// appleTranslation is a var so tests can see what is asked for.
var appleTranslation = func(src lyricsSource, id, lang string) (string, error) {
	t, ok := src.(translator)
	if !ok {
		return "", nil
	}
	return t.TranslationTTML(id, lang)
}

// askTranslation asks for the translation of the lyrics just read. Only Apple's
// own lines have the keys it is matched by.
func (m model) askTranslation() tea.Cmd {
	lang, id := m.translationLanguage(), m.lyFor
	if !languageTag.MatchString(lang) || len(m.ly.Lines) == 0 || m.ly.Lines[0].Key == "" {
		return nil
	}
	var src lyricsSource
	if m.eng != nil {
		src = m.eng
	}
	return func() tea.Msg {
		ttml, _ := appleTranslation(src, id, lang)
		return translationMsg{id, ttml}
	}
}

func (m *model) gotTranslation(msg translationMsg) {
	if msg.id == m.lyFor {
		m.ly.Translate(msg.ttml, m.translationLanguage())
	}
}

// translationLanguage is the language asked for, "" for no translation.
func (m model) translationLanguage() string {
	if v := configString(m.cfg, "ui.lyrics_translation"); !strings.EqualFold(v, "off") {
		return v
	}
	return ""
}

// translationOf is what goes under a line, "" for nothing.
func (m model) translationOf(i int) string {
	if m.lyTransOff || m.translationLanguage() == "" {
		return ""
	}
	return m.ly.Lines[i].Trans
}

// lyRows is the line shown on each row of lyrics w cells wide: a long line or
// a translated one takes several.
func (m model) lyRows(w int) []int {
	out := make([]int, 0, len(m.ly.Lines))
	for i := range m.ly.Lines {
		n := len(lyWrap(m.ly.Lines[i].Text, w))
		if t := m.translationOf(i); t != "" {
			n += len(lyWrap(t, w-1))
		}
		for range n {
			out = append(out, i)
		}
	}
	return out
}

// lyWrap is the parts of text that stand on a row each in lyrics w cells wide,
// as where in the text each begins and ends.
func lyWrap(text string, w int) [][2]int {
	room := w - 1 // the space before a line
	if room < 2 || width(text) <= room {
		return [][2]int{{0, len(text)}}
	}
	var out [][2]int
	at := 0
	for _, part := range strings.Split(ansi.Wrap(text, room, ""), "\n") {
		part = strings.TrimSpace(part)
		if i := strings.Index(text[at:], part); part != "" && i >= 0 {
			out = append(out, [2]int{at + i, at + i + len(part)})
			at += i + len(part)
		}
	}
	if len(out) == 0 {
		return [][2]int{{0, len(text)}}
	}
	return out
}
