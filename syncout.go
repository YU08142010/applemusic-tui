package main

import (
	"os"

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
type syncOutput struct{ f *os.File }

func (s syncOutput) Write(p []byte) (int, error) {
	const begin, end = "\x1b[?2026h", "\x1b[?2026l"
	buf := make([]byte, 0, len(begin)+len(p)+len(end))
	buf = append(append(append(buf, begin...), p...), end...)
	if _, err := s.f.Write(buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s syncOutput) Read(p []byte) (int, error) { return s.f.Read(p) }
func (s syncOutput) Close() error               { return s.f.Close() }
func (s syncOutput) Fd() uintptr                { return s.f.Fd() }
