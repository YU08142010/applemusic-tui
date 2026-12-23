package main

// Fonts for drawing text into images: the built-in bold face, and installed
// ones for the characters it lacks.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/sfnt"
)

// fontListTimeout bounds fc-list; drawn text is decoration, never a stall.
const fontListTimeout = 3 * time.Second

// fontsWith loads installed TrueType fonts that have r, bold first.
func fontsWith(r rune) []*sfnt.Font {
	ctx, cancel := context.WithTimeout(context.Background(), fontListTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-list", fmt.Sprintf(":charset=%x:fontformat=TrueType", r),
		"-f", "%{style}\t%{file}\n").Output()
	if err != nil {
		return nil
	}
	var bold, rest []string
	for _, line := range strings.Split(string(out), "\n") {
		style, path, ok := strings.Cut(line, "\t")
		switch {
		case !ok:
		case strings.HasPrefix(style, "Bold"):
			bold = append(bold, path)
		default:
			rest = append(rest, path)
		}
	}
	var fonts []*sfnt.Font
	for _, p := range append(bold, rest...) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if c, err := sfnt.ParseCollection(data); err == nil {
			if f, err := c.Font(0); err == nil {
				fonts = append(fonts, f)
			}
		}
		if len(fonts) == 3 {
			break
		}
	}
	return fonts
}

// The installed fonts found so far, and the characters none was found for.
var (
	fontMu     sync.Mutex
	foundFonts []*sfnt.Font
	noFont     = map[rune]bool{}
)

var goBold = sync.OnceValue(func() *sfnt.Font {
	f, _ := sfnt.Parse(gobold.TTF)
	return f
})

// fontFor is the built-in bold face, or an installed one for runes it lacks.
func fontFor(r rune) *sfnt.Font {
	has := func(f *sfnt.Font) bool {
		var b sfnt.Buffer
		i, err := f.GlyphIndex(&b, r)
		return err == nil && i != 0
	}
	if r == 0 {
		return nil
	}
	if f := goBold(); f != nil && has(f) {
		return f
	}
	fontMu.Lock()
	defer fontMu.Unlock()
	for _, f := range foundFonts {
		if has(f) {
			return f
		}
	}
	if noFont[r] {
		return nil
	}
	for _, f := range fontsWith(r) {
		if has(f) {
			foundFonts = append(foundFonts, f)
			return f
		}
	}
	noFont[r] = true
	return nil
}
