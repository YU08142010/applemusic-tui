package main

import (
	"io"
	"os"
	"testing"

	"github.com/charmbracelet/x/term"
)

// Each frame erases the cover's cells before drawing it again, so the terminal
// must not show a frame until all of it has arrived.
func TestSyncOutputHoldsTheScreenUntilAWriteIsComplete(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var out term.File = syncOutput{f: w} // Bubble Tea needs a terminal file, not just a writer

	if n, err := out.Write([]byte("frame")); n != 5 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	// io.WriteString must not slip past through a method of the file.
	if n, err := io.WriteString(out, "next"); n != 4 || err != nil {
		t.Fatalf("WriteString = %d, %v", n, err)
	}
	w.Close()
	got, _ := io.ReadAll(r)
	want := "\x1b[?2026hframe\x1b[?2026l\x1b[?2026hnext\x1b[?2026l"
	if string(got) != want {
		t.Fatalf("wrote %q, want %q", got, want)
	}
}
