package engine

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// ArtistPage is what Apple Music says about an artist in its catalog.
type ArtistPage struct {
	ID, Name string
	Bio      string // plain text, "" when there is none
	Art      string // photo URL template with {w}/{h} placeholders
	TopSongs []Track
	Albums   []Track // Album holds the release year
}

// artistJS reads one catalog artist. Albums come ten at a time.
const artistJS = `(async (id) => {
  const mk = MusicKit.getInstance();
  const artUrl = (x) => (x.attributes.artwork && x.attributes.artwork.url) || '';
  const r = await mk.api.music('/v1/catalog/' + mk.storefrontId + '/artists/' + encodeURIComponent(id),
    { views: 'top-songs,full-albums', extend: 'artistBio' });
  const body = (r && r.data) || {};
  const artist = body.data && body.data[0];
  if (!artist) {
    const bad = (body.errors || [])[0];
    return JSON.stringify({ err: (bad && (bad.detail || bad.title)) || 'artist not found' });
  }
  const view = (name) => (artist.views && artist.views[name]) || {};
  const albums = [...(view('full-albums').data || [])];
  let next = view('full-albums').next;
  try {
    for (let page = 0; next && page < 20; page++) {
      const more = (await mk.api.music(next)).data;
      albums.push(...(more.data || []));
      next = more.next;
    }
  } catch (e) { /* show the albums that did arrive */ }
  return JSON.stringify({
    id: String(artist.id), name: artist.attributes.name || '',
    bio: artist.attributes.artistBio || '', art: artUrl(artist),
    // A song not sold here would fail the queue the top songs are played as.
    songs: (view('top-songs').data || []).filter((s) => s.attributes && s.attributes.playParams).map((s) => ({
      id: String(s.id), kind: 'song', title: s.attributes.name || '',
      artist: s.attributes.artistName || '', album: s.attributes.albumName || '',
      durMs: s.attributes.durationInMillis || 0, art: artUrl(s), rating: s.attributes.contentRating || '',
    })),
    albums: albums.map((a) => ({
      id: String(a.id), kind: 'album', title: a.attributes.name || '',
      artist: a.attributes.artistName || '',
      album: String(a.attributes.releaseDate || '').slice(0, 4), art: artUrl(a),
      rating: a.attributes.contentRating || '',
    })),
  });
})(%s)`

var (
	bioBreak = regexp.MustCompile(`(?i)<br\s*/?>|</p>`)
	bioTag   = regexp.MustCompile(`<[^>]*>`)
)

// plainBio drops the markup of a biography and puts it on one line.
func plainBio(s string) string {
	s = bioTag.ReplaceAllString(bioBreak.ReplaceAllString(s, " "), "")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// Artist reads the page of the catalog artist with this id.
func (e *Engine) Artist(id string) (ArtistPage, error) {
	var raw struct {
		ID     string    `json:"id"`
		Name   string    `json:"name"`
		Bio    string    `json:"bio"`
		Art    string    `json:"art"`
		Songs  []jsTrack `json:"songs"`
		Albums []jsTrack `json:"albums"`
		Err    string    `json:"err"`
	}
	if err := e.evalJSON(fmt.Sprintf(artistJS, jsStr(id)), &raw); err != nil {
		return ArtistPage{}, err
	}
	if raw.Err != "" {
		return ArtistPage{}, errors.New(raw.Err)
	}
	return ArtistPage{
		ID: raw.ID, Name: raw.Name, Bio: plainBio(raw.Bio), Art: raw.Art,
		TopSongs: tracks(raw.Songs), Albums: tracks(raw.Albums),
	}, nil
}
