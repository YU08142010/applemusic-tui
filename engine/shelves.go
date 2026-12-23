package engine

// What the extra panels read about a song: its credits and editors' note.

import (
	"html"
	"strings"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// Credit is one person or group and what they did on a song.
type Credit struct {
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

// CreditGroup is the credits under one heading.
type CreditGroup struct {
	Title  string   `json:"title"`
	People []Credit `json:"people"`
}

// Credits is who made a song, empty when Apple lists nobody.
func (e *Engine) Credits(id string) ([]CreditGroup, error) {
	var out []CreditGroup
	err := e.api(&out, `const id = await catalog(%s);
      const b = await ask('/v1/catalog/' + sf + '/songs/' + id + '/credits');
      return (b.data || []).map((g) => ({
        title: (g.attributes || {}).title || '',
        people: ((((g.relationships || {})['credit-artists']) || {}).data || []).map((p) => ({
          name: (p.attributes || {}).name || '', roles: (p.attributes || {}).roleNames || [] })),
      })).filter((g) => g.people.length);`, id)
	return out, err
}

// Note is what Apple's editors wrote about the album of a song.
type Note struct {
	Title string `json:"title"` // the album
	Text  string `json:"text"`  // "" when nothing was written
}

// Editorial reads the editors' note on the album a song is on.
func (e *Engine) Editorial(id string) (Note, error) {
	var n Note
	err := e.api(&n, `const id = await catalog(%s);
      const song = (await ask('/v1/catalog/' + sf + '/songs/' + id, { include: 'albums' })).data || [];
      const albums = ((((song[0] || {}).relationships || {}).albums || {}).data) || [];
      if (!albums.length) return { title: '', text: '' };
      const a = (((await ask('/v1/catalog/' + sf + '/albums/' + albums[0].id)).data || [])[0] || {}).attributes || {};
      const notes = a.editorialNotes || {};
      return { title: a.name || '', text: notes.standard || notes.short || '' };`, id)
	n.Text = plainNote(n.Text)
	return n, err
}

// plainNote drops the markup of a note, keeping its paragraphs.
func plainNote(s string) string {
	s = bioTag.ReplaceAllString(bioBreak.ReplaceAllString(s, "\n"), "")
	var out []string
	for _, line := range strings.Split(html.UnescapeString(s), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			out = append(out, line)
		}
	}
	return textsafe.String(strings.Join(out, "\n"))
}
