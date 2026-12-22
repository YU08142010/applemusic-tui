package main

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// overlayBlock draws block over base with its top left corner at (x, y).
// A wide character cut by either edge is replaced by spaces, so everything
// outside the block stays in its column.
func overlayBlock(base, block string, x, y int) string {
	lines := strings.Split(base, "\n")
	for i, top := range strings.Split(block, "\n") {
		n := y + i
		if n < 0 || n >= len(lines) {
			continue
		}
		left := ansi.Truncate(lines[n], x, "")
		left += strings.Repeat(" ", max(0, x-ansi.StringWidth(left)))
		end := x + ansi.StringWidth(top)
		right := ""
		if want := ansi.StringWidth(lines[n]) - end; want > 0 {
			cut := end
			right = ansi.TruncateLeft(lines[n], cut, "")
			for ansi.StringWidth(right) > want {
				cut++
				right = ansi.TruncateLeft(lines[n], cut, "")
			}
			right = strings.Repeat(" ", want-ansi.StringWidth(right)) + right
		}
		lines[n] = left + "\x1b[0m" + top + "\x1b[0m" + right
	}
	return strings.Join(lines, "\n")
}
