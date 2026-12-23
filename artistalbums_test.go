package main

import (
	"image"
	"strings"
	"testing"
)

func TestArtistAlbumsShowTheirCovers(t *testing.T) {
	a := queenPage()
	out := shown(t, a, 80, 80)
	_, albums, _ := strings.Cut(out, "Albums")
	if got := strings.Count(albums, "░░░░░░░░"); got < 8 {
		t.Fatalf("%d rows of placeholder under Albums:\n%s", got, out)
	}
	songs, _, _ := strings.Cut(out, "Albums")
	if _, rows, _ := strings.Cut(songs, "Top Songs"); strings.Contains(rows, "░") {
		t.Error("top songs need no covers")
	}
	a.update(artistCoverMsg{id: "1", album: "o", img: image.NewRGBA(image.Rect(0, 0, 8, 8))})
	_, after, _ := strings.Cut(shown(t, a, 80, 80), "Albums")
	if strings.Count(after, "░") >= strings.Count(albums, "░") || !strings.Contains(after, "▀") {
		t.Errorf("the cover that arrived is not drawn:\n%s", after)
	}
	a.update(artistCoverMsg{id: "other", album: "w", img: image.NewRGBA(image.Rect(0, 0, 8, 8))})
	if a.covers["w"] != nil {
		t.Error("took a cover meant for another page")
	}
}

// The whole of the chosen album is on screen, not just its first line.
func TestAChosenAlbumIsWhollyInSight(t *testing.T) {
	a := queenPage()
	a.move(10)
	out := shown(t, a, 80, 20)
	if !strings.Contains(out, "News of the World") || !strings.Contains(out, "1977") {
		t.Errorf("cut off:\n%s", out)
	}
}
