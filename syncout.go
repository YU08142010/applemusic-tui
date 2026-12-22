package main

import (
	"bytes"
	"os"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// Bubble Tea only sizes itself from an output that is a terminal file.
var _ term.File = syncOutput{}

// syncOutput wraps each write in synchronized output (DEC mode 2026): the
// terminal holds the screen until the write is complete. Without it the cover,
// erased and redrawn whenever its lines change, flickers. Bubble Tea writes a
// frame in one call; terminals without the mode ignore it.
//
// The file is a named field so that no *os.File method can bypass Write.
//
// It also places the cursor after each frame, see ime.go.
type syncOutput struct {
	f      *os.File
	cursor *cursor
}

func (s syncOutput) Write(p []byte) (int, error) {
	const begin, end = "\x1b[?2026h", "\x1b[?2026l"
	buf := []byte(begin)
	// A frame starts at the top of the screen. Other writes are left alone.
	if bytes.HasPrefix(p, []byte(ansi.CursorHomePosition)) {
		buf = append(append(buf, ansi.HideCursor...), p...)
		if on, x, y := s.cursor.get(); on {
			buf = append(append(buf, ansi.CursorPosition(x+1, y+1)...), ansi.ShowCursor...)
		}
	} else {
		buf = append(buf, p...)
	}
	buf = append(buf, end...)
	if _, err := s.f.Write(buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s syncOutput) Read(p []byte) (int, error) { return s.f.Read(p) }
func (s syncOutput) Close() error               { return s.f.Close() }
func (s syncOutput) Fd() uintptr                { return s.f.Fd() }
