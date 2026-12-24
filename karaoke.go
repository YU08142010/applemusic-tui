package main

// Karaoke: the song's instrumental version where there is one, else the singing
// voice turned down. It stays on until turned off.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/YU08142010/applemusic-tui/lyrics"
	"github.com/YU08142010/applemusic-tui/separator"
)

type vocalCutter interface {
	SetVocalModel(model, ortJS, ortWasm string) error // before the first cut
	SetVocalCut(amount float64) error
}

type instrumentalPlayer interface {
	FindInstrumental(id string) (string, error) // "" is none
	SwapSong(fromID, toID string) error         // same place, same queue
}

type karaokePlayer interface {
	vocalCutter
	instrumentalPlayer
}

var _ karaokePlayer = (*engine.Engine)(nil)

// passing are why a swap is given up that are no failure: it is asked for again
// while still wanted.
var passing = []string{"something else was chosen", "that song is not playing", "the player is busy"}

const (
	karInstrumental = "instrumental"
	karVocalCut     = "vocal cut"
	karDownloading  = "downloading voice model"
	karLoading      = "loading voice model"
	karBad          = "vocal cut failed"
)

// fetchWait is how long the model and what runs it may take to arrive.
const fetchWait = 10 * time.Minute

// karSender tells one player about the voice cut, one thing at a time: only the
// latest wish is carried out, however long loading the model takes.
type karSender struct {
	mu     sync.Mutex
	last   atomic.Int64
	loaded bool // the player has the model
}

var errOvertaken = errors.New("overtaken")

// send is to be called in the order the wishes are made, and what it returns
// later, anywhere.
func (s *karSender) send(p vocalCutter, f separator.Files, amount float64) func() error {
	n := s.last.Add(1)
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if n != s.last.Load() {
			return errOvertaken
		}
		if amount > 0 && !s.loaded {
			if err := p.SetVocalModel(f.Model, f.OrtJS, f.OrtWasm); err != nil {
				return err
			}
			s.loaded = true
		}
		return p.SetVocalCut(amount)
	}
}

func fetchVocalFiles(ctx context.Context) (separator.Files, error) {
	s, err := separator.Default()
	if err != nil {
		return separator.Files{}, err
	}
	return s.Fetch(ctx)
}

// stand is an instrumental in the player's queue standing for a song.
type stand struct {
	song engine.Track
	ly   lyrics.Lyrics
	seen bool // the player has had it in its queue

	// The queue may hold the instrumental as itself too, so which of its entries
	// stand for the song is kept, counting only the entries with its id.
	at      []int
	pending int // +1 or -1 while a swap has not shown in the queue
	n, need int // the entry it adds or takes, and how many there are then
}

// expect notes the swap asked for on the playing entry, raw[pos].
func (s *stand) expect(raw []string, pos int, id string, by int) {
	s.pending, s.n = by, count(raw[:max(0, min(pos, len(raw)))], id)
	s.need = count(raw, id) + by
}

// follow keeps at in step with the queue the player now has.
func (s *stand) follow(raw []string, id string) {
	n := count(raw, id)
	switch {
	case s.pending > 0 && n >= s.need:
		for i := range s.at {
			if s.at[i] >= s.n {
				s.at[i]++
			}
		}
		s.at, s.pending = append(s.at, s.n), 0
	case s.pending < 0 && n <= s.need:
		s.at = slices.DeleteFunc(s.at, func(i int) bool { return i == s.n })
		for i := range s.at {
			if s.at[i] > s.n {
				s.at[i]--
			}
		}
		s.pending = 0
	}
	// entries taken out of the queue
	for i := range s.at {
		s.at[i] = min(s.at[i], n-1)
	}
	s.at = slices.DeleteFunc(s.at, func(i int) bool { return i < 0 })
}

// holds is whether the queue's entry i is one that stands for the song.
func (s *stand) holds(raw []string, i int) bool {
	return i >= 0 && i < len(raw) && slices.Contains(s.at, count(raw[:i], raw[i]))
}

func count(ids []string, id string) (n int) {
	for _, x := range ids {
		if x == id {
			n++
		}
	}
	return n
}

type karaoke struct {
	on     bool
	player any // for tests; else the engine

	effect  string  // what is in effect, "" for nothing
	cut     float64 // what the engine was last told
	applied float64 // what it has said it does

	fetch    func(context.Context) (separator.Files, error) // for tests
	files    *separator.Files                               // once they are here
	fetching bool
	bad      string // why the voice cannot be cut, until toggled again
	send     *karSender
	heard    bool              // the player has cut a voice, so its model is loaded
	inst     map[string]string // song to its instrumental, "" for none
	stands   map[string]*stand // by instrumental
	raw      []string          // the queue as the player has it
	rawNow   string
	rawPos   int
	asked    string // a lookup under way
	busy     bool   // a swap under way
	swapped  string // replaced, until a poll shows it gone
	failed   string // the song whose instrumental could not be had
	stuck    string // an instrumental that could not be replaced
}

type (
	karFoundMsg struct {
		id, inst string
		err      error
	}
	karSwappedMsg struct {
		from, to string
		back     bool
		err      error
	}
	karCutMsg struct {
		to     *karSender
		amount float64
		err    error
	}
	karFilesMsg struct {
		files separator.Files
		err   error
	}
)

// shown is the player's state with every standing instrumental as its song, so
// that all else counts, lists and saves the song.
func (k *karaoke) shown(st, was engine.State) engine.State {
	if k.busy && st.Now.ID == "" { // between the two songs
		st.Now, st.Queue, st.QueuePos = was.Now, was.Queue, was.QueuePos
		return st
	}
	was0, wasNow := k.raw, k.rawNow
	k.raw, k.rawNow, k.rawPos = queueIDs(st.Queue), st.Now.ID, st.QueuePos
	for id, s := range k.stands {
		s.follow(k.raw, id)
		// the song itself chosen anew, with its instrumental behind it
		if s.pending == 0 && k.rawNow == s.song.ID && wasNow != k.rawNow &&
			count(k.raw, s.song.ID) > count(was0, s.song.ID) {
			s.at = nil
		}
		switch {
		case id == st.Now.ID || slices.Contains(k.raw, id):
			s.seen = true
		case s.seen && !k.busy:
			delete(k.stands, id) // gone: chosen again, it is itself
		}
	}
	song := func(t engine.Track, stands bool) engine.Track {
		if !stands {
			return t
		}
		out := k.stands[t.ID].song
		out.Next, out.Last = t.Next, t.Last
		return out
	}
	now := k.stands[st.Now.ID]
	switch {
	case now == nil:
	case st.QueuePos >= 0 && st.QueuePos < len(k.raw) && k.raw[st.QueuePos] == st.Now.ID:
		st.Now = song(st.Now, now.holds(k.raw, st.QueuePos))
	default:
		st.Now = song(st.Now, len(now.at) > 0)
	}
	st.Queue = slices.Clone(st.Queue)
	for i, t := range st.Queue {
		s := k.stands[t.ID]
		st.Queue[i] = song(t, s != nil && s.holds(k.raw, i))
	}
	return st
}

// engineID is what the player holds where the song id is listed at i.
func (k karaoke) engineID(i int, id string) string {
	if i >= 0 && i < len(k.raw) {
		if s := k.stands[k.raw[i]]; s != nil && s.song.ID == id && s.holds(k.raw, i) {
			return k.raw[i]
		}
	}
	return id
}

// standFor is the instrumental's record for a song, nil for none.
func (k karaoke) standFor(id string) *stand {
	for _, s := range k.stands {
		if s.song.ID == id {
			return s
		}
	}
	return nil
}

// forgetPlayer is for a new browser, which has none of the old one's state.
func (k *karaoke) forgetPlayer() {
	for _, s := range k.stands { // its queue is made of the songs themselves
		s.at, s.pending, s.seen = nil, 0, false
	}
	*k = karaoke{
		on: k.on, player: k.player, inst: k.inst, stands: k.stands,
		fetch: k.fetch, files: k.files, fetching: k.fetching,
	}
}

func (m model) karaokePlayer() any {
	switch {
	case m.kar.player != nil:
		return m.kar.player
	case m.eng != nil:
		return m.eng
	}
	return nil
}

func (m model) toggleKaraoke() (model, tea.Cmd) {
	m.kar.on = !m.kar.on
	m.kar.failed, m.kar.stuck, m.kar.bad = "", "", ""
	m.st.VocalErr = ""
	return m.karaokeStep()
}

// karaokeSwitch is "karaoke on", "off" or "toggle".
func karaokeSwitch(word string) (paletteAction, bool) {
	if word != "on" && word != "off" && word != "toggle" {
		return paletteAction{}, false
	}
	return paletteAction{name: "Karaoke " + word, run: func(m model) (tea.Model, tea.Cmd) {
		if word != "toggle" && m.kar.on == (word == "on") {
			return m, nil
		}
		return m.toggleKaraoke()
	}}, true
}

// setVocalCut is how much of the voice is taken away, until amtui quits or the
// settings are read again.
func (m model) setVocalCut(percent int) (model, tea.Cmd) {
	m.cfg = maps.Clone(m.cfg)
	if m.cfg == nil {
		m.cfg = map[string]string{}
	}
	m.cfg["playback.vocal_cut"] = strconv.Itoa(percent)
	m.note, m.noteAt = fmt.Sprintf("karaoke voice cut %d%%", percent), m.t
	return m.karaokeStep()
}

// karaokeStep asks the player for whatever is missing for the playing song to
// be as karaoke wants it.
func (m model) karaokeStep() (model, tea.Cmd) {
	k := &m.kar
	p := m.karaokePlayer()
	now := m.st.Now
	if p == nil || k.busy || m.skipping || now.ID == "" {
		return m, nil
	}
	if k.swapped != "" {
		if k.rawNow == k.swapped {
			return m, nil // a poll from before the swap
		}
		k.swapped = ""
	}
	if now.Kind == videoKind {
		k.effect = ""
		return m, nil
	}
	if k.failed != now.ID {
		k.failed = ""
	}
	swapper, _ := p.(instrumentalPlayer)
	standing := k.rawNow != "" && k.rawNow != now.ID && k.stands[k.rawNow] != nil
	want := 0.0
	amount := float64(rangeSetting(m.cfg, "playback.vocal_cut", 100, 1, 100)) / 100
	switch {
	case !k.on:
		k.effect = ""
		if standing && swapper != nil && k.stuck != k.rawNow {
			k.stands[k.rawNow].expect(k.raw, k.rawPos, k.rawNow, -1)
			return m.karSwap(swapper, k.rawNow, now.ID, true)
		}
	case standing:
		k.effect = karInstrumental
	default:
		inst, known := k.inst[now.ID]
		switch {
		case swapper == nil || m.st.Live || k.failed == now.ID || (known && inst == ""):
			k.effect, want = karVocalCut, amount
		case !known:
			if k.asked == now.ID {
				return m, nil
			}
			k.asked = now.ID
			id := now.ID
			return m, func() tea.Msg {
				inst, err := swapper.FindInstrumental(id)
				return karFoundMsg{id, inst, err}
			}
		case inst == now.ID:
			k.effect = karInstrumental
		default:
			if k.stands == nil {
				k.stands = map[string]*stand{}
			}
			s := &stand{song: now}
			if m.lyFor == now.ID && !m.lyBusy {
				s.ly = m.ly
			}
			if old := k.stands[inst]; old != nil {
				s.at, s.seen = old.at, old.seen
			}
			s.expect(k.raw, k.rawPos, inst, 1)
			k.stands[inst] = s
			k.effect = karInstrumental
			return m.karSwap(swapper, now.ID, inst, false)
		}
	}
	return m.karCut(p, want)
}

// karCut has the player take away that much of the voice, fetching the model
// first if it is not here yet, and says how far that has got.
func (m model) karCut(p any, want float64) (model, tea.Cmd) {
	k := &m.kar
	cutter, ok := p.(vocalCutter)
	if !ok {
		return m, nil
	}
	var fetch tea.Cmd
	if want > 0 {
		if k.applied > 0 && m.st.VocalErr != "" { // failed since it began
			m = m.karFail(m.st.VocalErr)
			k = &m.kar
		}
		switch {
		case k.bad != "":
			k.effect, want = karBad, 0
		case k.files == nil:
			k.effect, want = karDownloading, 0
			if !k.fetching {
				k.fetching = true
				get := k.fetch
				if get == nil {
					get = fetchVocalFiles
				}
				fetch = func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), fetchWait)
					defer cancel()
					f, err := get(ctx)
					return karFilesMsg{f, err}
				}
			}
		case k.applied > 0:
			k.effect = karVocalCut
		case !k.heard:
			k.effect = karLoading
		default:
			k.effect = ""
		}
	}
	if want == k.cut {
		return m, fetch
	}
	k.cut = want
	if want == 0 {
		k.applied = 0
	}
	return m, tea.Batch(fetch, k.tell(cutter, want))
}

func (k *karaoke) tell(p vocalCutter, amount float64) tea.Cmd {
	if k.send == nil {
		k.send = &karSender{}
	}
	to, files := k.send, separator.Files{}
	if k.files != nil {
		files = *k.files
	}
	run := to.send(p, files, amount)
	return func() tea.Msg { return karCutMsg{to, amount, run()} }
}

func (m model) karFail(why string) model {
	m.kar.bad = why
	m.note, m.noteAt = "vocal cut: "+why, m.t
	return m
}

func (m model) karFiles(msg karFilesMsg) (model, tea.Cmd) {
	m.kar.fetching = false
	if msg.err != nil {
		m = m.karFail(msg.err.Error())
	} else {
		m.kar.files = &msg.files
	}
	return m.karaokeStep()
}

func (m model) karCutDone(msg karCutMsg) (model, tea.Cmd) {
	switch {
	case msg.to != m.kar.send || errors.Is(msg.err, errOvertaken):
		return m, nil
	case msg.err != nil && msg.amount > 0:
		m = m.karFail(msg.err.Error())
	case msg.err != nil:
		m.note, m.noteAt = msg.err.Error(), m.t
		return m, nil
	default:
		m.kar.applied = msg.amount
		if msg.amount > 0 {
			m.kar.heard = true
		}
	}
	return m.karaokeStep()
}

// karSwap replaces the playing song, without the voice cut on top.
func (m model) karSwap(p instrumentalPlayer, from, to string, back bool) (model, tea.Cmd) {
	cutter, _ := m.karaokePlayer().(vocalCutter)
	var uncut tea.Cmd
	if cutter != nil && m.kar.cut != 0 {
		uncut = m.kar.tell(cutter, 0)
	}
	m.kar.busy, m.kar.cut, m.kar.applied = true, 0, 0
	return m, func() tea.Msg {
		if uncut != nil {
			if err := uncut().(karCutMsg).err; err != nil && !errors.Is(err, errOvertaken) {
				return karSwappedMsg{from, to, back, err}
			}
		}
		return karSwappedMsg{from, to, back, p.SwapSong(from, to)}
	}
}

func (m model) karFound(msg karFoundMsg) (model, tea.Cmd) {
	if m.kar.asked == msg.id {
		m.kar.asked = ""
	}
	switch {
	case msg.err != nil:
		m.kar.failed = msg.id
	case m.kar.inst == nil:
		m.kar.inst = map[string]string{msg.id: msg.inst}
	default:
		m.kar.inst[msg.id] = msg.inst
	}
	if msg.id != m.st.Now.ID {
		m.kar.failed = ""
	}
	return m.karaokeStep()
}

func (m model) karSwapDone(msg karSwappedMsg) (model, tea.Cmd) {
	m.kar.busy = false
	switch {
	case msg.err == nil:
		m.kar.swapped = msg.from
		return m, nil // the next poll shows what plays now
	}
	// nothing of the swap will show
	inst := msg.to
	if msg.back {
		inst = msg.from
	}
	if s := m.kar.stands[inst]; s != nil {
		s.pending = 0
		if !msg.back && len(s.at) == 0 {
			delete(m.kar.stands, inst) // never got there
		}
	}
	switch {
	case slices.Contains(passing, msg.err.Error()):
		m.kar.effect = ""
		return m, nil
	case msg.back:
		m.kar.stuck = msg.from
		m.note, m.noteAt = msg.err.Error(), m.t
		return m, nil
	}
	m.kar.failed = msg.from
	return m.karaokeStep()
}
