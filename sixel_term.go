package main

import (
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

// terminalHasSixel asks the terminal for its device attributes. Call it before
// the program starts, or the reply ends up in the key input.
func terminalHasSixel() bool { return hasSixel(ttyQuery("")) }

// attributesReply ends every answer: all terminals reply to it, and in order.
var attributesReply = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)

// ttyQuery sends query followed by a device attributes request and returns what
// comes back up to the reply to the latter.
func ttyQuery(query string) string {
	in := os.Stdin.Fd()
	if !term.IsTerminal(in) || !term.IsTerminal(os.Stdout.Fd()) {
		return ""
	}
	state, err := term.MakeRaw(in)
	if err != nil {
		return ""
	}
	defer term.Restore(in, state)

	if _, err := os.Stdout.WriteString(query + "\x1b[c"); err != nil {
		return ""
	}
	var reply strings.Builder
	deadline := time.Now().Add(500 * time.Millisecond)
	buf := make([]byte, 64)
	for !attributesReply.MatchString(reply.String()) {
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
	return reply.String()
}

// cellPixels is the size of one character cell, or zeros if unknown.
func cellPixels() (w, h int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return 0, 0
	}
	return int(ws.Xpixel / ws.Col), int(ws.Ypixel / ws.Row)
}
