package lyrics

import (
	"encoding/xml"
	"strconv"
	"strings"
	"time"
)

// oneRow drops the breaks and tabs that would split a line across rows.
var oneRow = strings.NewReplacer("\r", "", "\n", "", "\t", "")

// ParseTTML reads the lyrics format of Apple Music: one <p> per line, timed by
// its begin attribute or not at all. Words may be wrapped in spans.
func ParseTTML(src string) Lyrics {
	d := xml.NewDecoder(strings.NewReader(src))
	var (
		lines  []Line
		text   strings.Builder
		at     time.Duration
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
			if t.Name.Local != "p" {
				continue
			}
			inLine, at = true, -1
			text.Reset()
			for _, a := range t.Attr {
				if a.Name.Local == "begin" {
					at = clock(a.Value)
				}
			}
		case xml.CharData:
			if inLine {
				text.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local != "p" || !inLine {
				continue
			}
			inLine = false
			timed = timed && at >= 0
			lines = append(lines, Line{At: at, Text: strings.TrimSpace(oneRow.Replace(text.String()))})
		}
	}
	if !timed {
		for i := range lines {
			lines[i].At = -1
		}
	}
	return Lyrics{Synced: timed && len(lines) > 0, Lines: lines}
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
