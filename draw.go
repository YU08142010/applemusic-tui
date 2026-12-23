package main

// The screen is redrawn 30 times a second. lipgloss measures and re-parses
// everything it is given on every call, which made drawing cost more CPU than
// the rest of the app. These helpers produce the same bytes for the shapes the
// layout uses, without that work.

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// memo keeps the results of work that repeats from frame to frame. It is only
// touched while drawing, on one goroutine, and is emptied when full so that a
// long session cannot grow it without bound.
type memo[K comparable, V any] map[K]V

const memoLimit = 2048

func (m memo[K, V]) get(key K, compute func() V) V {
	if v, ok := m[key]; ok {
		return v
	}
	if len(m) >= memoLimit {
		clear(m)
	}
	v := compute()
	m[key] = v
	return v
}

type inkKey struct {
	profile termenv.Profile
	fg      lipgloss.Color
	bold    bool
	text    string
}

var (
	inks   = memo[inkKey, string]{}
	widths = memo[string, int]{}
)

// colored colours a single line of text, like a lipgloss style with a foreground.
func colored(fg lipgloss.Color, bold bool, text string) string {
	return inks.get(inkKey{profile: lipgloss.ColorProfile(), fg: fg, bold: bold, text: text}, func() string {
		return lipgloss.NewStyle().Foreground(fg).Bold(bold).Render(text)
	})
}

// slowWidth is ansi.StringWidth, remembered.
func slowWidth(s string) int {
	return widths.get(s, func() int { return ansi.StringWidth(s) })
}

// width is ansi.StringWidth with a fast path for what most of the screen is
// made of: ASCII, colour sequences, box drawing and block characters.
func width(s string) int {
	n := 0
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c >= 0x20 && c < 0x7f:
			n++
			i++
		case c == 0x1b && i+1 < len(s) && s[i+1] == '[':
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			i++
		case c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(s[i:])
			if r < 0x2500 || r > 0x259f {
				return slowWidth(s)
			}
			n++
			i += size
		default:
			return slowWidth(s)
		}
	}
	return n
}

// boxEdges are the pieces of an empty box as lipgloss draws it.
type boxEdges struct{ top, left, right, bottom string }

type boxKey struct {
	profile termenv.Profile
	corner  string // of the border style it is drawn with
	w       int
	border  lipgloss.Color
}

var edges = memo[boxKey, boxEdges]{}

func edgesFor(w int, border lipgloss.Color) boxEdges {
	return edges.get(boxKey{lipgloss.ColorProfile(), borderStyle.TopLeft, w, border}, func() boxEdges {
		lines := strings.Split(lipgloss.NewStyle().
			Border(borderStyle).BorderForeground(border).
			Width(w).Render(""), "\n")
		left, right, _ := strings.Cut(lines[1], strings.Repeat(" ", w))
		return boxEdges{top: lines[0], left: left, right: right, bottom: lines[2]}
	})
}

// box puts a rounded border round content, w cells wide inside and at least h
// rows tall.
func box(content string, w, h int, border lipgloss.Color) string {
	lines := strings.Split(content, "\n")
	widths := make([]int, len(lines))
	for i, line := range lines {
		widths[i] = width(line)
		if widths[i] > w || strings.ContainsAny(line, "\r\t") {
			// Wrapping is lipgloss's business.
			return lipgloss.NewStyle().
				Border(borderStyle).BorderForeground(border).
				Width(w).Height(h).Render(content)
		}
	}
	e := edgesFor(w, border)
	blank := strings.Repeat(" ", w)
	var b strings.Builder
	b.Grow((max(h, len(lines)) + 2) * (len(e.left) + w*4 + len(e.right) + 1))
	b.WriteString(e.top)
	for i := range max(h, len(lines)) {
		b.WriteByte('\n')
		b.WriteString(e.left)
		if i < len(lines) {
			b.WriteString(lines[i])
			b.WriteString(blank[widths[i]:])
		} else {
			b.WriteString(blank)
		}
		b.WriteString(e.right)
	}
	b.WriteByte('\n')
	b.WriteString(e.bottom)
	return b.String()
}

// stampVersion writes the version into the right end of a box's bottom border,
// where there is one drawn and it fits.
func stampVersion(box string, w int, border lipgloss.Color) string {
	edge := []rune(ansi.Strip(edgesFor(w, border).bottom))
	label := " " + version + " "
	rest := len(edge) - width(label) - 2 // the corners, and a dash after the label
	if borderStyle == lipgloss.HiddenBorder() || rest < 2 {
		return box
	}
	line := lipgloss.NewStyle().Foreground(border)
	return box[:strings.LastIndexByte(box, '\n')+1] +
		line.Render(string(edge[:rest])) + colored(fgFaint, false, label) + line.Render(string(edge[len(edge)-2:]))
}

// beside joins two blocks whose lines are each of one width, side by side.
func beside(left, right string) string {
	l, r := strings.Split(left, "\n"), strings.Split(right, "\n")
	if len(l) != len(r) {
		return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	for i := range l {
		l[i] += r[i]
	}
	return strings.Join(l, "\n")
}

// stack puts blocks of one common width on top of each other.
func stack(blocks ...string) string { return strings.Join(blocks, "\n") }
