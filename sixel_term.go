package main

import (
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

// terminalHasSixel asks the terminal what it can do. It has to run before
// Bubble Tea starts reading stdin.
func terminalHasSixel() bool {
	in := os.Stdin.Fd()
	if !term.IsTerminal(in) || !term.IsTerminal(os.Stdout.Fd()) {
		return false
	}
	state, err := term.MakeRaw(in)
	if err != nil {
		return false
	}
	defer term.Restore(in, state)

	if _, err := os.Stdout.WriteString("\x1b[c"); err != nil {
		return false
	}
	var reply strings.Builder
	deadline := time.Now().Add(500 * time.Millisecond)
	buf := make([]byte, 64)
	for !strings.HasSuffix(reply.String(), "c") {
		left := int(time.Until(deadline).Milliseconds())
		fds := []unix.PollFd{{Fd: int32(in), Events: unix.POLLIN}}
		if left <= 0 {
			break
		}
		if n, err := unix.Poll(fds, left); err != nil || n == 0 {
			break
		}
		n, err := unix.Read(int(in), buf)
		if err != nil || n <= 0 {
			break
		}
		reply.Write(buf[:n])
	}
	return hasSixel(reply.String())
}

// cellPixels is the size of one character cell, or zeros if unknown.
func cellPixels() (w, h int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return 0, 0
	}
	return int(ws.Xpixel / ws.Col), int(ws.Ypixel / ws.Row)
}
