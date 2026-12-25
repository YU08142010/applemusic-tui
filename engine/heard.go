package engine

// The voice cut lets the sound out late. When a song runs out and the player
// goes on by itself, the end of that song is still to be heard, and the state
// stays on it until it has been.

import "time"

// jsTail is what of a song that ran out is yet to be heard.
type jsTail struct {
	Left float64 `json:"left"` // seconds
	Held bool    `json:"held"` // the player is paused, and what is left with it
}

// tailNear is how close to its end a song was last seen if it ran out. It
// allows for the sound being late and for the time between two polls.
const tailNear = 3 * time.Second

// stillHeard is the state as the listener has it: st, or while tail is left of
// the song of the last state, that song. e.mu is held. A video is heard as soon
// as it starts, so it is shown at once.
func (e *Engine) stillHeard(st State, tail *jsTail) State {
	was := e.heard
	if tail == nil || was.Now.ID == "" || was.Dur <= 0 || was.Dur-was.Pos > tailNear || st.Now.Kind == "video" {
		e.heard = st
		return st
	}
	st.Now, st.QueuePos, st.Queue = was.Now, was.QueuePos, was.Queue
	st.Dur, st.Live, st.Station, st.Quality = was.Dur, was.Live, was.Station, was.Quality
	st.Pos = max(0, was.Dur-time.Duration(tail.Left*float64(time.Second)))
	st.Playing, st.Initializing, st.Fine = !tail.Held, false, true
	st.Trailing = true
	return st
}
