package lyrics

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// oneRow drops the breaks and tabs that would split a line across rows.
var oneRow = strings.NewReplacer("\r", "", "\n", "", "\t", "")

// ParseTTML reads the lyrics format of Apple Music: one <p> per line, timed by
// its begin attribute or not at all. Words may be wrapped in spans.
func ParseTTML(src string) Lyrics {
	d := xml.NewDecoder(strings.NewReader(src))
	var (
		lines  []Line
		words  [][]Word
		line   []Word          // of the line being read, Till in the unread text
		spans  []time.Duration // when each open span begins, -1 for untimed
		text   strings.Builder
		at     time.Duration
		key    string
		inLine bool
		timed  = true
	)
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "span" && inLine {
				begin := time.Duration(-1)
				for _, a := range t.Attr {
					if a.Name.Local == "begin" {
						begin = clock(a.Value)
					}
				}
				spans = append(spans, begin)
				// backing vocals are not always set apart by a space
				if n := text.Len(); n > 0 && text.String()[n-1] != ' ' && slices.ContainsFunc(t.Attr, func(a xml.Attr) bool {
					return a.Name.Local == "role" && a.Value == "x-bg"
				}) {
					text.WriteByte(' ')
				}
			}
			if t.Name.Local != "p" {
				continue
			}
			inLine, at, key = true, -1, ""
			line, spans = nil, spans[:0]
			text.Reset()
			for _, a := range t.Attr {
				if a.Name.Local == "begin" {
					at = clock(a.Value)
				}
				if a.Name.Local == "key" {
					key = a.Value
				}
			}
		case xml.CharData:
			if inLine {
				text.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "span" && inLine && len(spans) > 0 {
				if begin := spans[len(spans)-1]; begin >= 0 {
					line = append(line, Word{At: begin, Till: text.Len()})
				}
				spans = spans[:len(spans)-1]
			}
			if t.Name.Local != "p" || !inLine {
				continue
			}
			inLine = false
			timed = timed && at >= 0
			raw := text.String()
			shown := textsafe.Line(strings.TrimSpace(oneRow.Replace(raw)))
			for i := range line { // what was trimmed or dropped no longer counts
				before := strings.TrimLeftFunc(oneRow.Replace(raw[:line[i].Till]), unicode.IsSpace)
				line[i].Till = min(len(textsafe.Line(before)), len(shown))
			}
			lines = append(lines, Line{At: at, Key: key, Text: shown})
			words = append(words, line)
		}
	}
	if !timed {
		for i := range lines {
			lines[i].At = -1
		}
	}
	if !timed {
		words = nil
	}
	return Lyrics{Synced: timed && len(lines) > 0, Lines: lines, Words: words}
}

// clock reads "[[h:]m:]s.fff", or -1.
func clock(s string) time.Duration {
	var secs float64
	for _, part := range strings.Split(strings.TrimSuffix(s, "s"), ":") {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return -1
		}
		secs = secs*60 + v
	}
	return time.Duration(secs*1000+0.5) * time.Millisecond
}
