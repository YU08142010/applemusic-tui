package main

// Long names scroll, as music players do, in the transport bar and on the
// selected and playing rows. Elsewhere they are cut with "…".

import (
	"strings"
)

const (
	marqueePause = 2.0  // seconds at each end
	marqueeStep  = 0.25 // seconds for each character
)

// marquee remembers when each scrolling place got the text it now shows.
type marquee struct {
	frame int
	slots map[string]marqueeSlot
}

type marqueeSlot struct {
	id    string
	start float64
	frame int
}

// next starts a new frame. A place not drawn in the frame before starts over.
func (s *marquee) next() {
	if s != nil {
		s.frame++
	}
}

func (s *marquee) elapsed(slot, id string, now float64) float64 {
	if s == nil {
		return 0
	}
	e, ok := s.slots[slot]
	if !ok || e.id != id || s.frame-e.frame > 1 {
		e = marqueeSlot{id: id, start: now}
	}
	e.frame = s.frame
	if s.slots == nil {
		s.slots = map[string]marqueeSlot{}
	}
	s.slots[slot] = e
	return now - e.start
}

// window is the part of title and tail that shows in room cells after elapsed
// seconds. Together the two parts are exactly room cells wide.
func window(title, tail string, room int, elapsed float64) (string, string) {
	return windowAt(title, tail, room, elapsed, marqueeStep)
}

// windowAt is window moving a character every pace seconds.
func windowAt(title, tail string, room int, elapsed, pace float64) (string, string) {
	runes, split := []rune(title+tail), len([]rune(title))
	cells := func(r rune) int { return width(string(r)) }
	// last is where the end comes into sight.
	last, left := len(runes), 0
	for last > 0 && left+cells(runes[last-1]) <= room {
		last--
		left += cells(runes[last])
	}
	steps := 0
	for _, r := range runes[:last] {
		if cells(r) > 0 {
			steps++
		}
	}
	cycle := 2*marqueePause + float64(steps)*pace
	at := elapsed - cycle*float64(int(elapsed/cycle))
	step := min(steps, int(max(0, at-marqueePause)/pace+1e-6))

	from := 0
	for ; step > 0; step-- {
		from++
		for from < len(runes) && cells(runes[from]) == 0 {
			from++ // an accent goes with its letter
		}
	}
	to, used := from, 0
	for to < len(runes) && used+cells(runes[to]) <= room {
		used += cells(runes[to])
		to++
	}
	a := string(runes[min(from, split):min(to, split)])
	b := string(runes[max(from, split):max(to, split)])
	return a, b + strings.Repeat(" ", max(0, room-width(a)-width(b)))
}

// rowName lays out a title, its marks and what follows it in room
// cells, to be joined in the order returned. An active row that does not fit
// scrolls, with the mark held at the end.
func (m model) rowName(slot, id string, active bool, title, tail string, mark string, room int) (string, string, string, string) {
	if width(title)+width(mark)+width(tail) <= room {
		return title, mark, tail, ""
	}
	if !active || m.stillTitles {
		title, tail = fitName(title, tail, mark, room)
		return title, mark, tail, ""
	}
	room = max(1, room-width(mark))
	pace := m.scrollStep
	if pace == 0 {
		pace = marqueeStep
	}
	title, tail = windowAt(title, tail, room, m.marq.elapsed(slot, id+"\x00"+title+tail, m.t), pace)
	return title, "", tail, mark
}
