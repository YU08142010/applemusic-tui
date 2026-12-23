package engine

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/YU08142010/applemusic-tui/textsafe"
)

// ArtistPage is what Apple Music says about an artist in its catalog.
type ArtistPage struct {
	ID, Name string
	Bio      string // plain text, "" when there is none
	Art      string // photo URL template with {w}/{h} placeholders
	TopSongs []Track
	Albums   []Track // Album holds the release year
	More     string  // where the next albums are, "" when these are all
	Singles  []Track // the first of them
	Videos   []Track // music videos, only when Video is on
}

const albumOfJS = `(a) => ({
  id: String(a.id), kind: 'album', title: a.attributes.name || '',
  artist: a.attributes.artistName || '',
  album: String(a.attributes.releaseDate || '').slice(0, 4),
  art: (a.attributes.artwork && a.attributes.artwork.url) || '',
  rating: a.attributes.contentRating || '',
})`

// artistAlbumsJS reads one further page of an artist's albums.
const artistAlbumsJS = `(async (next) => {
  const album = ` + albumOfJS + `;
  const more = (await MusicKit.getInstance().api.music(next)).data;
  if ((more.errors || []).length) throw new Error(more.errors[0].title || 'no albums');
  return JSON.stringify({ albums: (more.data || []).map(album), next: more.next || '' });
})(%s)`

// artistJS reads one catalog artist and the first of the albums. Albums come ten
// at a time, so the rest are asked for once the page is up.
const artistJS = `(async (id) => {
  const album = ` + albumOfJS + `;
  const mk = MusicKit.getInstance();
  const artUrl = (x) => (x.attributes.artwork && x.attributes.artwork.url) || '';
  const r = await mk.api.music('/v1/catalog/' + mk.storefrontId + '/artists/' + encodeURIComponent(id),
    { views: 'top-songs,full-albums,singles' + (window.__amtuiVideo ? ',top-music-videos' : ''), extend: 'artistBio' });
  const body = (r && r.data) || {};
  const artist = body.data && body.data[0];
  if (!artist) {
    const bad = (body.errors || [])[0];
    return JSON.stringify({ err: (bad && (bad.detail || bad.title)) || 'artist not found' });
  }
  const view = (name) => (artist.views && artist.views[name]) || {};
  return JSON.stringify({
    id: String(artist.id), name: artist.attributes.name || '',
    bio: artist.attributes.artistBio || '', art: artUrl(artist),
    // A song not sold here would fail the queue the top songs are played as.
    songs: (view('top-songs').data || []).filter((s) => s.attributes && s.attributes.playParams).map((s) => ({
      id: String(s.id), kind: 'song', title: s.attributes.name || '',
      artist: s.attributes.artistName || '', album: s.attributes.albumName || '',
      durMs: s.attributes.durationInMillis || 0, art: artUrl(s), rating: s.attributes.contentRating || '',
    })),
    albums: (view('full-albums').data || []).map(album),
    next: view('full-albums').next || '',
    singles: (view('singles').data || []).map(album),
    videos: (window.__amtuiVideo && view('top-music-videos').data || []).map((v) => ({
      id: String(v.id), kind: 'video', title: v.attributes.name || '', artist: v.attributes.artistName || '',
      durMs: v.attributes.durationInMillis || 0, art: artUrl(v), rating: v.attributes.contentRating || '',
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
	return textsafe.Line(strings.Join(strings.Fields(html.UnescapeString(s)), " "))
}

// ArtistAlbums reads the albums at next, and where the ones after them are.
func (e *Engine) ArtistAlbums(next string) ([]Track, string, error) {
	var raw struct {
		Albums []jsTrack `json:"albums"`
		Next   string    `json:"next"`
	}
	if err := e.evalJSON(fmt.Sprintf(artistAlbumsJS, jsStr(next)), &raw); err != nil {
		return nil, "", err
	}
	return tracks(raw.Albums), raw.Next, nil
}

// Artist reads the page of the catalog artist with this id.
func (e *Engine) Artist(id string) (ArtistPage, error) {
	var raw struct {
		ID      string    `json:"id"`
		Name    string    `json:"name"`
		Bio     string    `json:"bio"`
		Art     string    `json:"art"`
		Songs   []jsTrack `json:"songs"`
		Albums  []jsTrack `json:"albums"`
		Singles []jsTrack `json:"singles"`
		Videos  []jsTrack `json:"videos"`
		Next    string    `json:"next"`
		Err     string    `json:"err"`
	}
	if err := e.evalJSON(fmt.Sprintf(artistJS, jsStr(id)), &raw); err != nil {
		return ArtistPage{}, err
	}
	if raw.Err != "" {
		return ArtistPage{}, errors.New(raw.Err)
	}
	return ArtistPage{
		ID: raw.ID, Name: raw.Name, Bio: plainBio(raw.Bio), Art: raw.Art,
		Singles:  tracks(raw.Singles),
		Videos:   tracks(raw.Videos),
		TopSongs: tracks(raw.Songs), Albums: tracks(raw.Albums), More: raw.Next,
	}, nil
}
