package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/YU08142010/applemusic-tui/lyrics"
)

func TestLyricsComeFromAppleFirstThenLrclib(t *testing.T) {
	const ttml = `<tt><body><div><p begin="1.0">from apple</p></div></body></tt>`
	for _, test := range []struct {
		name, ttml string
		err        error
		want       string
		lrclib     int
	}{
		{"apple has them", ttml, nil, "from apple", 0},
		{"apple has none", "", nil, "from lrclib", 1},
		{"apple fails", "", errors.New("boom"), "from lrclib", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			oldApple, oldLrc := appleTTML, lrclibLyrics
			t.Cleanup(func() { appleTTML, lrclibLyrics = oldApple, oldLrc })
			appleTTML = func(lyricsSource, string) (string, error) { return test.ttml, test.err }
			asked := 0
			lrclibLyrics = func(context.Context, string, string, time.Duration) (lyrics.Lyrics, error) {
				asked++
				return lyrics.Lyrics{Lines: []lyrics.Line{{At: -1, Text: "from lrclib"}}}, nil
			}
			msg := fetchLyricsCmd(nil, "1", "artist", "title", time.Minute)().(lyricsMsg)
			if len(msg.ly.Lines) != 1 || msg.ly.Lines[0].Text != test.want || asked != test.lrclib {
				t.Fatalf("lines = %+v, lrclib asked %d times", msg.ly.Lines, asked)
			}
		})
	}
}
