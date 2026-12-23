package lyrics

import (
	"encoding/xml"
	"strings"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// Translate puts under each line its translation into lang, a tag like "ja" or
// "en-US", from Apple's TTML. Lines are matched by their keys. A line Apple has
// nothing else for is left as it is.
func (l *Lyrics) Translate(ttml, lang string) {
	all := translations(ttml)
	best, score := "", 0
	for tag := range all {
		if s := closeness(lang, tag); s > score || (s == score && s > 0 && tag < best) {
			best, score = tag, s
		}
	}
	texts := all[best]
	for i := range l.Lines {
		line := &l.Lines[i]
		if t := texts[line.Key]; line.Key != "" && t != line.Text {
			line.Trans = t
		}
	}
}

// translations is each language's lines in the head of the TTML, by line key.
func translations(src string) map[string]map[string]string {
	d := xml.NewDecoder(strings.NewReader(src))
	var (
		out       = map[string]map[string]string{}
		lang, key string
		text      strings.Builder
	)
	attr := func(t xml.StartElement, name string) string {
		for _, a := range t.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Local == "translation":
				lang = attr(t, "lang")
			case t.Name.Local == "text" && lang != "":
				key = attr(t, "for")
				text.Reset()
			}
		case xml.CharData:
			if key != "" {
				text.Write(t)
			}
		case xml.EndElement:
			switch {
			case t.Name.Local == "translation":
				lang = ""
			case t.Name.Local == "text" && key != "":
				if out[lang] == nil {
					out[lang] = map[string]string{}
				}
				out[lang][key] = textsafe.Line(strings.TrimSpace(oneRow.Replace(text.String())))
				key = ""
			}
		}
	}
}

// closeness is how well the offered language answers the one asked for, 0 for
// not at all. Two writings of one language (zh-Hans, zh-Hant) do not.
func closeness(want, have string) int {
	w, h := strings.Split(strings.ToLower(want), "-"), strings.Split(strings.ToLower(have), "-")
	script := func(p []string) string {
		if len(p) > 1 && len(p[1]) == 4 {
			return p[1]
		}
		// for Chinese the region says which writing is meant
		if len(p) > 1 && p[0] == "zh" {
			switch p[1] {
			case "tw", "hk", "mo":
				return "hant"
			case "cn", "sg":
				return "hans"
			}
		}
		return ""
	}
	switch {
	case w[0] == "" || w[0] != h[0]:
		return 0
	case strings.EqualFold(want, have):
		return 3
	case script(w) != "" && script(h) != "" && script(w) != script(h):
		return 0
	case script(w) != "" && script(w) == script(h):
		return 2
	}
	return 1
}
