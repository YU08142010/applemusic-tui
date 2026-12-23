package main

import (
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

func moreAlbums(names ...string) (out []engine.Track) {
	for _, n := range names {
		out = append(out, engine.Track{ID: n, Title: n, Kind: "album", Art: "https://x/{w}x{h}.jpg"})
	}
	return out
}

func pagedArtist(t *testing.T) (model, *artistView) {
	m := onArtist(t, 100, 40)
	p := queenPage().page
	p.More = "/next"
	m.artist = &artistView{id: "1", eng: m.eng, loading: true}
	if m.artist.update(artistMsg{id: "1", page: p}) == nil {
		t.Fatal("nothing fetched")
	}
	return m, m.artist
}

func TestLaterAlbumsJoinThePageWithoutMovingIt(t *testing.T) {
	m, a := pagedArtist(t)
	a.sel = 3 // the first album
	before := ansi.Strip(m.View())
	chosen, _ := a.chosen()
	m = feed(m, artistAlbumsMsg{from: a, albums: moreAlbums("Innuendo"), next: "/next2"})
	if got, _ := m.artist.chosen(); got.ID != chosen.ID || len(a.page.Albums) != 3 || a.page.More != "/next2" {
		t.Fatalf("chose %q, %d albums, more %q", got.ID, len(a.page.Albums), a.page.More)
	}
	if line := func(v string) int { return strings.Index(v, "A Night at the Opera") }; line(before) != line(ansi.Strip(m.View())) {
		t.Error("the page moved")
	}
	a.update(artistCoverMsg{id: "1", album: "Innuendo", img: image.NewRGBA(image.Rect(0, 0, 4, 4))})
	if a.covers["Innuendo"] == nil {
		t.Error("its cover was not taken")
	}
}

func TestAlbumsStopOnFailureAndAtTheCap(t *testing.T) {
	_, a := pagedArtist(t)
	if a.update(artistAlbumsMsg{from: a, err: errors.New("slow")}) != nil || len(a.page.Albums) != 2 || a.err != "" {
		t.Errorf("a failure should keep the page as it is: %d albums %q", len(a.page.Albums), a.err)
	}
	_, a = pagedArtist(t)
	for i := range albumPages - 1 {
		if a.update(artistAlbumsMsg{from: a, albums: moreAlbums(string(rune('a' + i))), next: "/n"}) == nil {
			t.Fatalf("stopped at page %d", i+1)
		}
	}
	a.update(artistAlbumsMsg{from: a, next: "/n"})
	if a.pages != albumPages {
		t.Errorf("%d pages", a.pages)
	}
	if a.fetchMore() != nil {
		t.Error("went past the cap")
	}
}

// Another page, even of the same artist opened again, ignores what was asked
// for by the one that was left.
func TestLateAlbumsAreIgnored(t *testing.T) {
	m, old := pagedArtist(t)
	_, fresh := pagedArtist(t)
	m.artist = fresh
	m = feed(m, artistAlbumsMsg{from: old, albums: moreAlbums("Innuendo")})
	if len(m.artist.page.Albums) != 2 {
		t.Errorf("%d albums", len(m.artist.page.Albums))
	}
	m.artist = nil
	feed(m, artistAlbumsMsg{from: old, albums: moreAlbums("Innuendo")})
}

func TestEverySearchRowStartsInTheSameColumn(t *testing.T) {
	m := onArtist(t, 100, 30)
	m.searchOpen, m.sQuery, m.sInput, m.sSel = true, "queen", false, 0
	m.sRes = []engine.Track{{ID: "1", Kind: "song", Title: "One"}, {ID: "2", Kind: "song", Title: "Two"}}
	col := map[string]int{}
	for _, l := range strings.Split(ansi.Strip(m.searchDropdown()), "\n") {
		if i := strings.Index(l, "Song"); i >= 0 {
			col[strings.Fields(l[i:])[1]] = len([]rune(l[:i]))
		}
	}
	if col["One"] == 0 || col["One"] != col["Two"] {
		t.Errorf("columns: chosen %d, other %d\n%s", col["One"], col["Two"], ansi.Strip(m.searchDropdown()))
	}
}

// The picture server keeps refusing some sizes of a cover while serving others.
func TestARefusedCoverIsAskedForAtAnotherSize(t *testing.T) {
	var asked []string
	all := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if all || r.URL.Path == "/160x160.jpg" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		png.Encode(w, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	}))
	defer srv.Close()

	a := &artistView{id: "1"}
	fetch := func() image.Image {
		return a.fetchImage(srv.URL+"/{w}x{h}.jpg", albumArtPx, func(img image.Image) tea.Msg { return artistPhotoMsg{img: img} })().(artistPhotoMsg).img
	}
	if fetch() == nil || strings.Join(asked, " ") != "/160x160.jpg /600x600.jpg" {
		t.Errorf("asked %v", asked)
	}
	asked, all = nil, true
	if fetch() != nil || len(asked) != 1+len(coverFallbacks) {
		t.Errorf("%v for a picture that never comes", asked)
	}
}
