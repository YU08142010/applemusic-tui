package main

// The visualizers drawn on a canvas. Each is a function of what was heard and
// of a clock that runs only while something plays, so that silence holds still.

import (
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/YU08142010/applemusic-tui/visualizer"
)

const (
	vizWaveLen = visualizer.WaveLen
	vizHistory = 256 // ticks of spectrum kept, about 8 seconds
)

// vizState is what the visualizers keep from tick to tick. It is shared by the
// copies of the model, which is why it is held by pointer.
type vizState struct {
	wave    [vizWaveLen]float32
	levels  [2]float64
	peaks   [2]float64 // of the levels, falling slowly
	flow    float64    // the animations' clock: the louder, the faster
	history [vizHistory][32]float64
	newest  int
	filled  int
	canvas  canvas // reused from frame to frame
}

// vizHeard takes in the waveform and levels of a captured frame.
func (m model) vizHeard(wave [vizWaveLen]float32, levels [2]float64) {
	if m.viz != nil {
		m.viz.wave, m.viz.levels = wave, levels
	}
}

// stepViz moves the visualizers on one tick. With nothing captured the
// waveform and levels are made up from the simulated spectrum.
func (m model) stepViz() {
	s := m.viz
	if s == nil {
		return
	}
	level := bandsLevel(m.vizBands)
	if !m.vizLive {
		s.wave, s.levels = [vizWaveLen]float32{}, [2]float64{}
		if m.st.Playing {
			low, mid, high := bandsMean(m.vizBands, 0, 8), bandsMean(m.vizBands, 8, 20), bandsMean(m.vizBands, 20, 32)
			for i := range s.wave {
				x := float64(i) / vizWaveLen * 2 * math.Pi
				s.wave[i] = float32(0.55*low*math.Sin(3*x+s.flow*5) +
					0.3*mid*math.Sin(11*x-s.flow*9) + 0.15*high*math.Sin(29*x+s.flow*13))
			}
			sway := 0.12 * math.Sin(s.flow*3)
			s.levels = [2]float64{min(1, level*(1.15+sway)), min(1, level*(1.05-sway))}
		}
	}
	for i, v := range s.levels {
		s.peaks[i] = max(v, s.peaks[i]-0.012)
	}
	if !m.st.Playing {
		return
	}
	s.flow += 0.006 + 0.05*level
	s.newest = (s.newest + 1) % vizHistory
	s.history[s.newest] = m.vizBands
	s.filled = min(vizHistory, s.filled+1)
}

func bandsMean(bands [32]float64, from, to int) float64 {
	sum := 0.0
	for _, v := range bands[from:to] {
		sum += v
	}
	return sum / float64(to-from)
}

// bandAt is the spectrum at x from 0, the lowest, to 1, between bands eased.
func bandAt(bands [32]float64, x float64) float64 {
	p := max(0, min(1, x)) * float64(len(bands)-1)
	i := min(len(bands)-2, int(p))
	f := p - float64(i)
	return bands[i]*(1-f) + bands[i+1]*f
}

// The colors of a cell: the accent from dim to bright, and the faint of marks.
const (
	inkLo uint8 = iota
	inkMid
	inkHi
	inkFaint
)

type canvasCell struct {
	r   rune // 0 is blank
	ink uint8
}

// canvas is a grid of cells to draw on.
type canvas struct {
	w, h  int
	cells []canvasCell
	out   []byte
}

func (c *canvas) reset(w, h int) {
	c.w, c.h = w, h
	if cap(c.cells) < w*h {
		c.cells = make([]canvasCell, w*h)
	}
	c.cells = c.cells[:w*h]
	clear(c.cells)
}

func (c *canvas) set(x, y int, r rune, ink uint8) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		c.cells[y*c.w+x] = canvasCell{r, ink}
	}
}

// dot lights one of the 2 by 4 braille dots of a cell: x counts to 2w, y to 4h.
func (c *canvas) dot(x, y int, ink uint8) {
	if x < 0 || y < 0 || x >= 2*c.w || y >= 4*c.h {
		return
	}
	bits := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	cell := &c.cells[(y/4)*c.w+x/2]
	if cell.r < 0x2800 || cell.r > 0x28ff {
		*cell = canvasCell{0x2800, ink}
	}
	cell.r |= bits[y%4][x%2]
	cell.ink = max(cell.ink, ink)
}

// line draws a run of dots from one point to another.
func (c *canvas) line(x0, y0, x1, y1 float64, ink uint8) {
	n := int(max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		c.dot(int(math.Round(x0+(x1-x0)*t)), int(math.Round(y0+(y1-y0)*t)), ink)
	}
}

// String is the rows, a color code only where the color changes.
func (c *canvas) String() string {
	var open, shut [4]string
	for i, color := range [4]lipgloss.Color{accentLo, accent, accentHi, fgFaint} {
		open[i], shut[i], _ = strings.Cut(lipgloss.NewStyle().Foreground(color).Render("x"), "x")
	}
	out := c.out[:0]
	for y := range c.h {
		if y > 0 {
			out = append(out, '\n')
		}
		cur := -1
		for _, cell := range c.cells[y*c.w : (y+1)*c.w] {
			want := -1
			if cell.r != 0 {
				want = int(cell.ink)
			}
			if want != cur {
				if cur >= 0 {
					out = append(out, shut[cur]...)
				}
				if want >= 0 {
					out = append(out, open[want]...)
				}
				cur = want
			}
			if cell.r == 0 {
				out = append(out, ' ')
			} else {
				out = utf8.AppendRune(out, cell.r)
			}
		}
		if cur >= 0 {
			out = append(out, shut[cur]...)
		}
	}
	c.out = out
	return string(out)
}

// canvasKind is a vizKinds entry for a drawing on a canvas, one row short of
// the panel like the other visualizers.
func canvasKind(draw func(m model, s *vizState, c *canvas)) func(model, int, int) string {
	return func(m model, w, h int) string {
		s := m.viz
		if s == nil {
			s = &vizState{}
		}
		if w < 1 || h < 2 {
			return strings.Repeat(" ", max(0, w))
		}
		s.canvas.reset(w, h-1)
		draw(m, s, &s.canvas)
		return s.canvas.String()
	}
}

func inkFor(level float64) uint8 {
	switch {
	case level > 0.66:
		return inkHi
	case level > 0.33:
		return inkMid
	default:
		return inkLo
	}
}

// noise is a fixed scatter of numbers from 0 to 1.
func noise(a, b int) float64 {
	n := uint32(a)*374761393 + uint32(b)*668265263
	n = (n ^ (n >> 13)) * 1274126177
	return float64(n^(n>>16)) / math.MaxUint32
}

func frac(x float64) float64 { return x - math.Floor(x) }

// mirror: the spectrum from the middle outwards, growing both up and down.
func drawMirror(m model, _ *vizState, c *canvas) {
	lower := []rune(" ▁▂▃▄▅▆▇█")
	half := float64(c.h) / 2
	for x := range c.w {
		col := x
		if c.w > 12 {
			if x%3 == 2 {
				continue
			}
			col = x / 3 * 3
		}
		away := math.Abs(float64(col)+1-float64(c.w)/2) / (float64(c.w) / 2)
		height := bandAt(m.vizBands, away) * half
		for y := range c.h {
			// how much of this row, counted from the middle line, the bar fills
			top, bottom := half-float64(y), float64(y)+1-half
			if top > 0 {
				if fill := height - (top - 1); fill > 0.05 {
					c.set(x, y, lower[max(1, min(8, int(min(1, fill)*8)))], inkFor((top-0.5)/half))
				}
			} else if fill := height - (bottom - 1); fill > 0.6 {
				c.set(x, y, '█', inkFor((bottom-0.5)/half))
			} else if fill > 0.12 {
				c.set(x, y, '▀', inkFor((bottom-0.5)/half))
			}
		}
		if height <= 0.05 {
			c.set(x, c.h/2, '─', inkFaint)
		}
	}
}

// waveGain fits the waveform to the panel, without blowing up near silence.
func waveGain(wave *[vizWaveLen]float32) float64 {
	peak := 0.2
	for _, v := range wave {
		peak = max(peak, math.Abs(float64(v)))
	}
	return 0.95 / peak
}

// wave: the signal as one thin line.
func drawWave(_ model, s *vizState, c *canvas) {
	gain, mid := waveGain(&s.wave), float64(4*c.h-1)/2
	px, py := 0.0, 0.0
	for x := range 2 * c.w {
		v := float64(s.wave[x*vizWaveLen/(2*c.w)]) * gain
		y := mid - v*mid
		if x > 0 {
			c.line(px, py, float64(x), y, inkFor(0.35+math.Abs(v)))
		}
		px, py = float64(x), y
	}
}

// wave_filled: the signal's envelope as a solid shape about the middle.
func drawWaveFilled(_ model, s *vizState, c *canvas) {
	gain, mid := waveGain(&s.wave), float64(4*c.h-1)/2
	dots := 2 * c.w
	for x := range dots {
		from := x * vizWaveLen / dots
		to := min(vizWaveLen, max(from+1, (x+3)*vizWaveLen/dots))
		peak := 0.0
		for i := from; i < to; i++ {
			peak = max(peak, math.Abs(float64(s.wave[i])))
		}
		reach := peak * gain * mid
		for y := int(math.Round(mid - reach)); y <= int(math.Round(mid+reach)); y++ {
			c.dot(x, y, inkFor(1-math.Abs(float64(y)-mid)/(mid+1)))
		}
	}
}

// spectrogram: time runs from right to left, the low notes at the bottom.
func drawSpectrogram(_ model, s *vizState, c *canvas) {
	shades := []rune("░▒▓█")
	for x := range c.w {
		age := c.w - 1 - x
		if age >= s.filled {
			continue
		}
		bands := &s.history[(s.newest-age+vizHistory)%vizHistory]
		for y := range c.h {
			v := bandAt(*bands, (float64(c.h-1-y)+0.5)/float64(c.h))
			if v > 0.08 {
				c.set(x, y, shades[min(3, int((v-0.08)*4.6))], inkFor(v))
			}
		}
	}
}

// radial: the spectrum as spokes around a ring, the same on both sides.
func drawRadial(m model, _ *vizState, c *canvas) {
	cx, cy := float64(c.w)-0.5, float64(4*c.h)/2-0.5
	radius := min(cx, cy)
	inner := radius * (0.28 + 0.1*m.orbKick)
	const spokes = 72
	for i := range spokes {
		at := float64(i) / spokes
		v := bandAt(m.vizBands, 1-math.Abs(2*at-1))
		sin, cos := math.Sincos(2*math.Pi*at + math.Pi/2)
		reach := inner + v*(radius-inner)
		c.line(cx+inner*cos, cy+inner*sin, cx+reach*cos, cy+reach*sin, inkFor(v))
		c.dot(int(math.Round(cx+inner*cos)), int(math.Round(cy+inner*sin)), inkFaint)
	}
}

// ellipse: rings one inside another, low notes inside, each bent by its part
// of the spectrum.
func drawEllipse(m model, s *vizState, c *canvas) {
	cx, cy := float64(c.w)-0.5, float64(4*c.h)/2-0.5
	rings := max(2, min(5, c.h/3))
	for k := range rings {
		from := float64(k) / float64(rings)
		level := bandAt(m.vizBands, from+0.5/float64(rings))
		scale := (float64(k) + 0.6 + 0.7*level) / (float64(rings) + 0.5)
		px, py := 0.0, 0.0
		for i := 0; i <= 120; i++ {
			a := 2 * math.Pi * float64(i) / 120
			// whole numbers of waves, so that the ring closes
			bend := 1 + 0.16*level*math.Sin(float64(k+3)*a+s.flow*float64(2+k))
			x, y := cx+cx*scale*bend*math.Cos(a), cy+cy*scale*bend*math.Sin(a)
			if i > 0 {
				c.line(px, py, x, y, inkFor(level+0.15*from))
			}
			px, py = x, y
		}
	}
}

const lorenzPoints = 4096

// lorenzPath is the butterfly curve, worked out once.
var lorenzPath = sync.OnceValue(func() *[lorenzPoints][3]float64 {
	var path [lorenzPoints][3]float64
	x, y, z := 0.1, 0.0, 25.0
	for i := -500; i < lorenzPoints; i++ {
		const dt = 0.008
		dx, dy, dz := 10*(y-x), x*(28-z)-y, x*y-8.0/3*z
		x, y, z = x+dx*dt, y+dy*dt, z+dz*dt
		if i >= 0 {
			path[i] = [3]float64{x, y, z}
		}
	}
	return &path
})

// lorenz: a comet running along the butterfly, which turns and breathes.
func drawLorenz(m model, s *vizState, c *canvas) {
	path := lorenzPath()
	cx, cy := float64(c.w)-0.5, float64(4*c.h)/2-0.5
	sin, cos := math.Sincos(0.5 * math.Sin(s.flow*0.4))
	swell := 1 + 0.18*m.orbKick + 0.1*bandsLevel(m.vizBands)
	at := func(i int) (float64, float64) {
		p := path[i%lorenzPoints]
		return cx + (p[0]*cos-p[1]*sin)/26*cx*swell, cy - (p[2]-25)/27*cy*swell
	}
	tail := 250 + int(900*bandsLevel(m.vizBands))
	head := int(s.flow*260) % lorenzPoints
	px, py := at(head)
	for i := 1; i < tail; i++ {
		x, y := at(head + i)
		ink := inkLo
		if i > tail*3/4 {
			ink = inkHi
		} else if i > tail/3 {
			ink = inkMid
		}
		c.line(px, py, x, y, ink)
		px, py = x, y
	}
}

// particles: sparks thrown up from the bottom, higher where the band is loud.
func drawParticles(m model, s *vizState, c *canvas) {
	n := min(600, max(12, c.w*c.h/10))
	for i := range n {
		home := noise(i, 1)
		v := bandAt(m.vizBands, home)
		if v < 0.04 {
			continue
		}
		age := frac(noise(i, 2) + s.flow*(0.25+0.35*noise(i, 3)))
		x := home*float64(c.w-1) + (noise(i, 4)-0.5)*age*float64(c.w)/5
		rise := 4 * age * (1.25 - age) / 1.5625 * v * float64(c.h) * (0.6 + 0.8*noise(i, 5))
		r := '✦'
		switch {
		case age > 0.66:
			r = '·'
		case age > 0.33:
			r = '•'
		}
		c.set(int(math.Round(x)), c.h-1-int(rise), r, inkFor(1-age))
	}
}

// starfield: stars coming at the viewer, faster and streaked on a beat.
func drawStarfield(m model, s *vizState, c *canvas) {
	cx, cy := float64(c.w-1)/2, float64(c.h-1)/2
	n := min(400, max(10, c.w*c.h/14))
	for i := range n {
		depth := 1 - frac(noise(i, 1)+s.flow*(0.12+0.1*noise(i, 2)))
		sin, cos := math.Sincos(2 * math.Pi * noise(i, 3))
		far := (0.08 + 0.9*noise(i, 4)) * 0.22 / (depth + 0.04)
		x, y := int(math.Round(cx+cos*far*cx)), int(math.Round(cy+sin*far*cy))
		r, ink := '·', inkFaint
		switch {
		case depth < 0.2:
			r, ink = '✦', inkHi
		case depth < 0.5:
			r, ink = '+', inkMid
		}
		c.set(x, y, r, ink)
		if m.orbKick > 0.25 && depth < 0.45 {
			tail := '─'
			if math.Abs(sin) > 0.7 {
				tail = '│'
			}
			c.set(x-int(math.Round(cos*1.6)), y-int(math.Round(sin*1.2)), tail, inkLo)
		}
	}
}

// waterfall: characters raining down each column, longer where it is loud.
func drawWaterfall(m model, s *vizState, c *canvas) {
	glyphs := []rune("0123456789:=+*<>|¦")
	step := 2
	if c.w < 12 {
		step = 1
	}
	for x := 0; x < c.w; x += step {
		v := bandAt(m.vizBands, float64(x)/float64(max(1, c.w-1)))
		if v < 0.04 {
			continue
		}
		tail := 1 + int(v*float64(c.h)*0.9)
		loop := float64(c.h + tail)
		head := int(frac(noise(x, 1)+s.flow*(10+14*noise(x, 2))/loop) * loop)
		for i := range tail {
			y := head - i
			// a glyph stays where it is, changing now and then
			pick := noise(x*131+y, int(s.flow*4+noise(x, y)*5))
			ink := inkLo
			if i == 0 {
				ink = inkHi
			} else if i < tail/2 {
				ink = inkMid
			}
			c.set(x, y, glyphs[int(pick*float64(len(glyphs)))%len(glyphs)], ink)
		}
	}
}

// fire: flames standing on the bottom edge, the bass in the middle.
func drawFire(m model, s *vizState, c *canvas) {
	shades := []rune("░▒▓█")
	flicker := func(x, y float64) float64 {
		ix, iy := int(math.Floor(x)), int(math.Floor(y))
		fx, fy := x-math.Floor(x), y-math.Floor(y)
		top := noise(ix, iy)*(1-fx) + noise(ix+1, iy)*fx
		low := noise(ix, iy+1)*(1-fx) + noise(ix+1, iy+1)*fx
		return top*(1-fy) + low*fy
	}
	for x := range c.w {
		v := bandAt(m.vizBands, math.Abs(2*float64(x)/float64(max(1, c.w-1))-1))
		height := 0.6 + v*float64(c.h)
		for y := range c.h {
			up := float64(c.h - 1 - y)
			n := flicker(float64(x)/3, up/2-s.flow*9)*0.65 + flicker(float64(x)/1.4, up-s.flow*17)*0.35
			heat := 1 - up/height + (n-0.5)*0.9
			if heat <= 0.12 {
				continue
			}
			c.set(x, y, shades[min(3, int((heat-0.12)*4))], inkFor(heat*0.9))
		}
	}
}

// pulse: rings leaving the middle, each as strong as the bass was when it left.
func drawPulse(m model, s *vizState, c *canvas) {
	shades := []rune("░▒▓█")
	cx, cy := float64(c.w-1)/2, float64(c.h-1)/2
	reach := math.Hypot(cx/2, cy) + 1
	for y := range c.h {
		for x := range c.w {
			// a cell is about twice as tall as wide
			d := math.Hypot((float64(x)-cx)/2, float64(y)-cy)
			age := int(d / reach * 60)
			if age >= s.filled {
				continue
			}
			then := &s.history[(s.newest-age+vizHistory)%vizHistory]
			before := &s.history[(s.newest-age-6+2*vizHistory)%vizHistory]
			low := bandsMean(*then, 0, 6)
			// rings keep leaving, each as strong as the bass was then, and
			// stronger where it had just risen
			ring := math.Pow(0.5+0.5*math.Cos(2*math.Pi*(d/5-s.flow*4)), 3)
			strength := low*ring + max(0, low-bandsMean(*before, 0, 6))*3
			strength *= 1 - d/reach*0.5
			if strength > 0.1 {
				c.set(x, y, shades[min(3, int((strength-0.1)*5))], inkFor(strength+0.2))
			}
		}
	}
	r := '○'
	if m.orbKick > 0.2 {
		r = '●'
	}
	c.set(int(math.Round(cx)), int(math.Round(cy)), r, inkHi)
}

// vu: a level meter for the left and the right, with the loudest of late.
func drawVU(_ model, s *vizState, c *canvas) {
	left := 0
	if c.w >= 6 {
		left = 3
	}
	room := c.w - left - min(1, left)
	thick := max(1, min(5, (c.h-2)/3))
	gap := min(2, max(0, c.h-2*thick-1))
	top := max(0, (c.h-2*thick-gap-1)/2)
	channels := 2
	if c.h < 2 {
		channels = 1
	}
	for ch := range channels {
		y0 := top + ch*(thick+gap)
		lit := int(s.levels[ch]*float64(room) + 0.5)
		peak := int(s.peaks[ch]*float64(room)+0.5) - 1
		for row := range thick {
			for i := range room {
				r, ink := '░', inkFaint
				switch {
				case i < lit:
					r, ink = '█', inkFor(float64(i)/float64(room))
				case i == peak:
					r, ink = '▌', inkHi
				}
				c.set(left+i, y0+row, r, ink)
			}
		}
		if left > 0 {
			c.set(1, y0+thick/2, rune("LR"[ch]), inkHi)
		}
	}
	// the scale under the meters
	if y := top + 2*thick + gap; y < c.h && room >= 10 {
		for i := range room {
			r := '─'
			if i%max(1, room/6) == 0 {
				r = '┴'
			}
			c.set(left+i, y, r, inkFaint)
		}
	}
}
