package main

import "strings"

// The name in figlet's standard letters, in two halves so it can stack.
var (
	bannerName = []string{
		`                   _                           _`,
		`  __ _ _ __  _ __ | | ___ _ __ ___  _   _  ___(_) ___`,
		" / _` | '_ \\| '_ \\| |/ _ \\ '_ ` _ \\| | | |/ __| |/ __|",
		`| (_| | |_) | |_) | |  __/ | | | | | |_| |\__ \ | (__`,
		` \__,_| .__/| .__/|_|\___|_| |_| |_|\__,_||___/_|\___|`,
		`      |_|   |_|`,
	}
	bannerTail = []string{
		`        _         _`,
		`       | |_ _   _(_)`,
		` _____ | __| | | | |`,
		`|_____|| |_| |_| | |`,
		`        \__|\__,_|_|`,
		``,
	}
)

// banner draws "applemusic-tui" as large as w columns and h rows allow: one row
// of art, two stacked, or plain text. Every line has the same width, so centring keeps
// the letters aligned.
func banner(w, h int) []string {
	block := func(lines []string, width int) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = l + strings.Repeat(" ", width-len(l))
		}
		return out
	}
	widest := func(lines []string) (n int) {
		for _, l := range lines {
			n = max(n, len(l))
		}
		return n
	}
	name, tail := block(bannerName, widest(bannerName)), block(bannerTail, widest(bannerTail))
	switch nw, tw := len(name[0]), len(tail[0]); {
	case w >= nw+tw && h >= len(name):
		for i := range name {
			name[i] += tail[i]
		}
		return name
	case w >= nw && h >= len(name)+len(tail):
		for i := range tail {
			tail[i] = strings.Repeat(" ", (nw-len(tail[i]))/2) + tail[i]
		}
		return append(name, block(tail, nw)...)
	}
	return []string{"applemusic-tui"}
}
