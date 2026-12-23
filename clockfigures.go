package main

import "strings"

// The clock's other looks, chosen with [ui] clock_style: a matrix of dots and
// figlet's standard figures, as in the banner. "text" is the plain clock.

const (
	keyClockStyle = "ui.clock_style"
	clockDots     = "dots"
	clockASCII    = "ascii"
	clockText     = "text"
)

var asciiDigits = map[rune][5]string{
	'0': {`  ___  `, ` / _ \ `, `| | | |`, `| |_| |`, ` \___/ `},
	'1': {` _ `, `/ |`, `| |`, `| |`, `|_|`},
	'2': {` ____  `, `|___ \ `, `  __) |`, ` / __/ `, `|_____|`},
	'3': {` _____ `, `|___ / `, `  |_ \ `, ` ___) |`, `|____/ `},
	'4': {` _  _   `, `| || |  `, `| || |_ `, `|__   _|`, `   |_|  `},
	'5': {` ____  `, `| ___| `, `|___ \ `, ` ___) |`, `|____/ `},
	'6': {`  __   `, ` / /_  `, `| '_ \ `, `| (_) |`, ` \___/ `},
	'7': {` _____ `, `|___  |`, `   / / `, `  / /  `, ` /_/   `},
	'8': {`  ___  `, ` ( _ ) `, ` / _ \ `, `| (_) |`, ` \___/ `},
	'9': {`  ___  `, ` / _ \ `, `| (_) |`, ` \__, |`, `   /_/ `},
	':': {`   `, ` _ `, `(_)`, ` _ `, `(_)`},
}

// figureRows sets the characters of at side by side, gap cells apart.
func figureRows(at string, figure map[rune][5]string, gap int) []string {
	rows := make([]string, 5)
	for i, r := range at {
		for n := range rows {
			if i > 0 {
				rows[n] += strings.Repeat(" ", gap)
			}
			rows[n] += figure[r][n]
		}
	}
	return rows
}

// dotRows draws at in dots, spread out if w has room for that.
func dotRows(at string, w int) []string {
	spread := make(map[rune][5]string, len(digits))
	for r, glyph := range digits {
		for n, line := range glyph {
			cells := strings.Split(strings.ReplaceAll(line, "█", "●"), "")
			glyph[n] = strings.Join(cells, " ")
		}
		spread[r] = glyph
	}
	if rows := figureRows(at, spread, 2); width(rows[0]) <= w {
		return rows
	}
	rows := figureRows(at, digits, 1)
	for n := range rows {
		rows[n] = strings.ReplaceAll(rows[n], "█", "●")
	}
	return rows
}

// clockFigures is the time in the chosen look, nil for "text" and for a panel
// too small for the figures.
func (m model) clockFigures(at string, w, rows int) []string {
	var lines []string
	switch lowerSetting(m.cfg, keyClockStyle) {
	case clockText:
		return nil
	case clockASCII:
		lines = figureRows(at, asciiDigits, 0)
	default:
		lines = dotRows(at, w)
	}
	if rows < len(lines) || width(lines[0]) > w {
		return nil
	}
	return lines
}
