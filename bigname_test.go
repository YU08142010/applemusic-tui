package main

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// pixels turns half blocks back into the pixels they stand for.
func pixels(lines []string) map[image.Point]bool {
	on := map[image.Point]bool{}
	for row, line := range lines {
		for x, r := range []rune(ansi.Strip(line)) {
			if r == '█' || r == '▀' {
				on[image.Pt(x, row*2)] = true
			}
			if r == '█' || r == '▄' {
				on[image.Pt(x, row*2+1)] = true
			}
		}
	}
	return on
}

func pieces(on map[image.Point]bool) int {
	n := 0
	seen := map[image.Point]bool{}
	for p := range on {
		if seen[p] {
			continue
		}
		n++
		seen[p] = true
		stack := []image.Point{p}
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if q := c.Add(image.Pt(dx, dy)); on[q] && !seen[q] {
						seen[q] = true
						stack = append(stack, q)
					}
				}
			}
		}
	}
	return n
}

func TestBigNameDrawsQWithItsTail(t *testing.T) {
	lines := bigName("Q", 60)
	if len(lines) == 0 {
		t.Fatal("nothing drawn")
	}
	if n := pieces(pixels(lines)); n != 1 {
		t.Errorf("Q is in %d pieces:\n%s", n, strings.Join(lines, "\n"))
	}
}

func TestBigNameShapesTheRows(t *testing.T) {
	lines := bigName("Queen", 80)
	if len(lines) < 4 || len(lines) > 8 {
		t.Fatalf("%d rows", len(lines))
	}
	for _, l := range lines {
		if ansi.StringWidth(l) != ansi.StringWidth(lines[0]) {
			t.Errorf("uneven rows:\n%s", strings.Join(lines, "\n"))
		}
	}
	if strings.TrimSpace(lines[0]) == "" || strings.TrimSpace(lines[len(lines)-1]) == "" {
		t.Errorf("blank row at an end:\n%s", strings.Join(lines, "\n"))
	}
}

func TestBigNameGivesUp(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		w    int
	}{"too wide": {"Queen", 10}, "no name": {"", 80}, "blank": {"  ", 80}, "no glyph": {"a\U0010FFFD", 80}} {
		if got := bigName(c.text, c.w); got != nil {
			t.Errorf("%s: drew\n%s", name, strings.Join(got, "\n"))
		}
	}
}

func TestBigNameDrawsKana(t *testing.T) {
	if fontFor('リ') == nil {
		t.Skip("no Japanese font installed")
	}
	if got := bigName("リアーナ", 100); len(got) < 5 || len(got) > 9 {
		t.Errorf("%d rows:\n%s", len(got), strings.Join(got, "\n"))
	}
}
