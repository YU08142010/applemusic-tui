package main

// The Player tab's panels laid out as [ui.layout] says: in columns or in rows,
// each split the other way as deep as asked, with blank space where asked for.

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	panelQueue      = "queue"
	panelLyrics     = "lyrics"
	panelVisualizer = "visualizer"
	panelSpace      = "space"
)

// minPanel is the smallest a panel can be and still show what it is for,
// borders included.
var minPanel = map[string]struct{ w, h int }{
	panelQueue:      {22, 6},
	panelLyrics:     {22, 5},
	panelVisualizer: {22, 6},
}

// An opened album or artist takes the whole area when the panels it would
// stand on leave less than this.
const minPageW, minPageH = 40, 10

// The keys of [ui.layout], and the settings it takes the place of.
const (
	keyColumns = "ui.layout.columns"
	keyRows    = "ui.layout.rows"
	keyWidths  = "ui.layout.widths"
	keyHeights = "ui.layout.heights"
)

var layoutOverrides = []string{"ui.show_queue", "ui.show_lyrics", "ui.queue_width", "visualizer.enabled"}

type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

// union is both rectangles as one, when together they are one.
func (r rect) union(o rect) (rect, bool) {
	switch {
	case r.w == 0:
		return o, o.w > 0
	case o.w == 0:
		return r, true
	case r.x == o.x && r.w == o.w && (r.y+r.h == o.y || o.y+o.h == r.y):
		return rect{r.x, min(r.y, o.y), r.w, r.h + o.h}, true
	case r.y == o.y && r.h == o.h && (r.x+r.w == o.x || o.x+o.w == r.x):
		return rect{min(r.x, o.x), r.y, r.w + o.w, r.h}, true
	}
	return rect{}, false
}

func (r rect) overlaps(o rect) bool {
	return r.x < o.x+o.w && o.x < r.x+r.w && r.y < o.y+o.h && o.y < r.y+r.h
}

type tilePart struct {
	name string
	size int // percent along its group, 0 for a share of the rest
	// the other way: percent of the group's width or height, 0 for all of it,
	// and where in it, 0 the start, 1 the middle, 2 the end
	cross, at int
	sub       []tilePart // a group of its own, split the other way, in place of a panel
}

// tileSpec is a parsed [ui.layout].
type tileSpec struct {
	rows   bool // the groups are rows, else columns
	groups [][]tilePart
	sizes  []int // of the groups, as tilePart.size
}

func (s *tileSpec) has(name string) bool {
	var in func([]tilePart) bool
	in = func(parts []tilePart) bool {
		return slices.ContainsFunc(parts, func(p tilePart) bool { return p.name == name || in(p.sub) })
	}
	return slices.ContainsFunc(s.groups, in)
}

// split shares total cells out by percentages, as start and length. What no
// one asked for stays empty at the end.
func split(total int, sizes []int) [][2]int {
	sum, zeros := 0, 0
	for _, n := range sizes {
		sum += n
		if n == 0 {
			zeros++
		}
	}
	out, at, upTo := make([][2]int, len(sizes)), 0, 0.0
	for i, n := range sizes {
		share := float64(n)
		if n == 0 {
			share = float64(100-sum) / float64(zeros)
		}
		upTo += share
		end := int(math.Round(float64(total) * upTo / 100))
		out[i], at = [2]int{at, end - at}, end
	}
	return out
}

// place is where each panel goes in an area of w by h cells.
func (s *tileSpec) place(w, h int) map[string]rect {
	along := w
	if s.rows {
		along = h
	}
	out := map[string]rect{}
	for i, part := range split(along, s.sizes) {
		if s.rows {
			placeGroup(out, s.groups[i], rect{0, part[0], w, part[1]}, false)
		} else {
			placeGroup(out, s.groups[i], rect{part[0], 0, part[1], h}, true)
		}
	}
	return out
}

// placeGroup splits area among parts, down it when stacked, else across.
func placeGroup(out map[string]rect, parts []tilePart, area rect, stacked bool) {
	along := area.w
	if stacked {
		along = area.h
	}
	sizes := make([]int, len(parts))
	for i, p := range parts {
		sizes[i] = p.size
	}
	for i, share := range split(along, sizes) {
		p, r := parts[i], area
		if stacked {
			r.y, r.h = area.y+share[0], share[1]
		} else {
			r.x, r.w = area.x+share[0], share[1]
		}
		if p.cross > 0 {
			shrink := func(at *int, size *int) {
				n := int(math.Round(float64(*size*p.cross) / 100))
				*at, *size = *at+(*size-n)*p.at/2, n
			}
			if stacked {
				shrink(&r.x, &r.w)
			} else {
				shrink(&r.y, &r.h)
			}
		}
		switch {
		case p.sub != nil:
			placeGroup(out, p.sub, r, !stacked)
		case p.name != panelSpace:
			out[p.name] = r
		}
	}
}

// fits is whether every panel is big enough to be of use.
func fits(panels map[string]rect) bool {
	for name, r := range panels {
		if r.w < minPanel[name].w || r.h < minPanel[name].h {
			return false
		}
	}
	return true
}

// layoutSpec reads [ui.layout]. With nothing set it gives nothing; with a
// mistake, the key it is in and what it is.
func layoutSpec(cfg map[string]string) (spec *tileSpec, key, problem string) {
	columns, hasColumns := cfg[keyColumns]
	rows, hasRows := cfg[keyRows]
	_, hasWidths := cfg[keyWidths]
	_, hasHeights := cfg[keyHeights]
	switch {
	case hasColumns && hasRows:
		return nil, keyRows, "columns or rows, not both"
	case hasWidths && !hasColumns:
		return nil, keyWidths, "widths goes with columns"
	case hasHeights && !hasRows:
		return nil, keyHeights, "heights goes with rows"
	case !hasColumns && !hasRows:
		return nil, "", ""
	}
	key, value, sizesKey := keyColumns, columns, keyWidths
	if hasRows {
		key, value, sizesKey = keyRows, rows, keyHeights
	}
	spec = &tileSpec{rows: hasRows}

	list, ok := parseList(value)
	if !ok || len(list) == 0 {
		return nil, key, "not a list of lists of panels"
	}
	seen := map[string]bool{}
	// group reads one list of entries, stacked in a column or side by side
	var group func(item any, stacked bool) ([]tilePart, string)
	group = func(item any, stacked bool) ([]tilePart, string) {
		const shape = "not a list of lists of panels"
		entries, ok := item.([]any)
		if !ok || len(entries) == 0 {
			return nil, shape
		}
		var parts []tilePart
		sum := 0
		for _, entry := range entries {
			var p tilePart
			switch e := entry.(type) {
			case []any:
				sub, problem := group(e, !stacked)
				if problem != "" {
					return nil, problem
				}
				p.sub = sub
			case string:
				if strings.TrimSpace(e) == "" {
					return nil, shape
				}
				var problem string
				if p, problem = parsePart(e, !stacked); problem != "" {
					return nil, problem
				}
				if p.name != panelSpace {
					if seen[p.name] {
						return nil, p.name + " is there twice"
					}
					seen[p.name] = true
				}
			default:
				return nil, shape
			}
			sum += p.size
			parts = append(parts, p)
		}
		if sum > 100 {
			return nil, "the sizes add up to more than 100"
		}
		return parts, ""
	}
	for _, item := range list {
		parts, problem := group(item, !spec.rows)
		if problem != "" {
			return nil, key, problem
		}
		spec.groups = append(spec.groups, parts)
	}
	if len(seen) == 0 {
		return nil, key, "no panel is named"
	}

	spec.sizes = make([]int, len(spec.groups))
	if value, ok := cfg[sizesKey]; ok {
		list, ok := parseList(value)
		if !ok || len(list) != len(spec.groups) {
			return nil, sizesKey, fmt.Sprintf("needs %d numbers, one for each of %s", len(spec.groups), strings.TrimPrefix(key, "ui.layout."))
		}
		sum := 0
		for i, item := range list {
			text, _ := item.(string)
			n, err := strconv.Atoi(text)
			if err != nil || n < 0 || n > 100 {
				return nil, sizesKey, strconv.Quote(text) + " is not a number from 0 to 100"
			}
			spec.sizes[i] = n
			sum += n
		}
		if sum > 100 {
			return nil, sizesKey, "the sizes add up to more than 100"
		}
	}
	return spec, "", ""
}

// parsePart reads an entry such as "visualizer 60 width=50 right": the panel,
// its size along the group, and its size and place across it. In columns that
// is a width, left to right, and in rows a height, top to bottom.
func parsePart(text string, rows bool) (p tilePart, problem string) {
	cross, wrong, places := "width", "height", []string{"left", "center", "right"}
	if rows {
		cross, wrong, places = "height", "width", []string{"top", "center", "bottom"}
	}
	fields := strings.Fields(strings.ToLower(text))
	p.name, p.at = fields[0], 1
	if _, panel := minPanel[p.name]; !panel && p.name != panelSpace {
		return p, "unknown panel " + strconv.Quote(p.name)
	}
	seen := map[string]bool{}
	for _, f := range fields[1:] {
		name, value, keyed := strings.Cut(f, "=")
		what, at := "size", slices.Index(places, f)
		switch {
		case keyed && name == cross:
			what = cross
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 100 {
				return p, cross + " is a number from 1 to 100"
			}
			p.cross = n
		case keyed && name == wrong:
			return p, "here it is " + cross + "=, not " + wrong + "="
		case at >= 0:
			what, p.at = "position", at
		case slices.Contains([]string{"left", "right", "top", "bottom"}, f):
			return p, "the position here is " + places[0] + ", " + places[1] + " or " + places[2]
		default:
			n, err := strconv.Atoi(f)
			if err != nil || n < 0 || n > 100 {
				return p, strconv.Quote(f) + " is not a number from 0 to 100"
			}
			p.size = n
		}
		if seen[what] {
			return p, "the " + what + " is there twice in " + strconv.Quote(text)
		}
		seen[what] = true
	}
	switch {
	case p.name == panelSpace && (seen[cross] || seen["position"]):
		return p, "space takes a size only"
	case seen["position"] && !seen[cross]:
		return p, "a position needs " + cross + "="
	}
	return p, ""
}

// maxNesting is far more than three panels could use.
const maxNesting = 32

// parseList reads an array such as [["a", ["b"]], ["c"]] or [1, 2]. Its items
// are strings, numbers kept as written, and arrays.
func parseList(s string) ([]any, bool) {
	rest := strings.TrimSpace(s)
	eat := func(c byte) bool {
		if rest == "" || rest[0] != c {
			return false
		}
		rest = strings.TrimSpace(rest[1:])
		return true
	}
	var list func(depth int) ([]any, bool)
	list = func(depth int) ([]any, bool) {
		if depth > maxNesting || !eat('[') {
			return nil, false
		}
		out := []any{}
		for !eat(']') {
			switch {
			case rest == "":
				return nil, false
			case rest[0] == '[':
				inner, ok := list(depth + 1)
				if !ok {
					return nil, false
				}
				out = append(out, inner)
			case rest[0] == '"' || rest[0] == '\'':
				item, after, ok := strings.Cut(rest[1:], rest[:1])
				if !ok {
					return nil, false
				}
				out, rest = append(out, item), strings.TrimSpace(after)
			default:
				end := strings.IndexAny(rest, ",]")
				if end <= 0 {
					return nil, false
				}
				out, rest = append(out, strings.TrimSpace(rest[:end])), rest[end:]
			}
			if !eat(',') && !strings.HasPrefix(rest, "]") {
				return nil, false
			}
		}
		return out, true
	}
	out, ok := list(1)
	return out, ok && rest == ""
}

// tiled is the Player tab laid out as [ui.layout] says, unless the terminal is
// too small for it.
func (m model) tiled(topH int) (layout, bool) {
	panels := m.tile.place(m.w, topH)
	if !fits(panels) {
		return layout{}, false
	}
	at := func(name string) rect {
		r, ok := panels[name]
		if ok {
			r.y += tabBarH
		}
		return r
	}
	l := layout{topH: topH, tiled: true, queue: at(panelQueue), lyr: at(panelLyrics), viz: at(panelVisualizer)}
	for name := range panels {
		if _, extra := panelKinds[name]; extra {
			if l.extra == nil {
				l.extra = map[string]rect{}
			}
			l.extra[name] = at(name)
		}
	}
	if m.rightOpen() {
		side, ok := l.lyr.union(l.viz)
		if !ok || side.w < minPageW || side.h < minPageH {
			side = rect{0, tabBarH, m.w, topH}
		}
		l.side, l.lyr, l.viz = side, rect{}, rect{}
		if l.queue.overlaps(side) {
			l.queue = rect{}
		}
		for name, r := range l.extra {
			if r.overlaps(side) {
				delete(l.extra, name)
			}
		}
	}
	l.qy = l.queue.y
	l.leftW, l.qw, l.qh = l.queue.w, max(0, l.queue.w-2), max(0, l.queue.h-2)
	l.vw, l.vh = max(0, cmp.Or(l.lyr.w, l.viz.w)-2), l.viz.h
	l.lh = max(0, l.lyr.h-2)
	return l, true
}

// forPage is the layout as an opened album or artist sees it: its own place for
// the lists' width and height, and where the pointer finds them.
func (l layout) forPage() layout {
	if !l.tiled {
		return l
	}
	l.leftW, l.qy = l.side.x, l.side.y
	l.qh, l.vw = l.side.h-2, l.side.w-2
	return l
}

// placed is a drawn panel and where it goes.
type placed struct {
	at    rect
	block string
}

// compose puts the panels, which do not overlap, on a blank area w wide and h
// tall that starts under the tab bar.
func compose(blocks []placed, w, h int) string {
	slices.SortFunc(blocks, func(a, b placed) int { return a.at.x - b.at.x })
	lines := make([][]string, len(blocks))
	for i, b := range blocks {
		lines[i] = strings.Split(b.block, "\n")
	}
	out := make([]string, h)
	for row := range out {
		var line strings.Builder
		x := 0
		for i, b := range blocks {
			n := row + tabBarH - b.at.y
			if n < 0 || n >= b.at.h || n >= len(lines[i]) {
				continue
			}
			line.WriteString(strings.Repeat(" ", max(0, b.at.x-x)))
			line.WriteString(pad(lines[i][n], b.at.w))
			x = b.at.x + b.at.w
		}
		line.WriteString(strings.Repeat(" ", max(0, w-x)))
		out[row] = line.String()
	}
	return strings.Join(out, "\n")
}

// tiledTop draws everything between the tab bar and the transport.
func (m model) tiledTop(l layout) string {
	var blocks []placed
	add := func(r rect, draw func(w, h int) string) {
		if r.w > 0 {
			blocks = append(blocks, placed{r, draw(r.w-2, r.h-2)})
		}
	}
	add(l.queue, func(w, h int) string {
		return panel(m.queueTitle(), m.queuePanel(w, h), w, h,
			m.focus == focusQueue && !m.pageHasKeys(), m.pulsedAccent())
	})
	for name, r := range l.extra {
		add(r, func(w, h int) string {
			focused := m.focus == focusPanel && m.panelAt == name
			return panel(m.panelTitle(name, w), m.panelBody(name, w, h), w, h, focused, m.pulsedAccent())
		})
	}
	if m.rightOpen() {
		add(l.side, func(int, int) string { return m.pageSide(l.forPage()) })
	} else {
		viz, lyr := l.viz, l.lyr
		// without lyrics the radio's station stands where the visualizer does
		if m.st.Live && lyr.w == 0 {
			viz, lyr = lyr, viz
		}
		add(viz, m.vizBox)
		add(lyr, m.lyrBox)
	}
	return compose(blocks, m.w, l.topH)
}
