package engine

import (
	"slices"
	"testing"
	"time"
)

// restored is a queue put back and not yet played: b of a, b, c at 100s.
func restored(t *testing.T) (*Engine, func() []string) {
	t.Helper()
	ctx := testPage(t)
	eval(t, ctx, resumeMock, nil)
	e := &Engine{ctx: ctx}
	if err := e.ResumeQueue([]string{"a", "b", "c"}, 1, 100*time.Second); err != nil {
		t.Fatal(err)
	}
	return e, func() []string {
		time.Sleep(600 * time.Millisecond) // a jump waits for the presses to stop
		var log []string
		eval(t, ctx, `__log.slice(1)`, &log)
		return log
	}
}

func TestSkipAfterRestoreStaysSkipped(t *testing.T) {
	e, log := restored(t)
	if err := e.Next(); err != nil {
		t.Fatal(err)
	}
	if got := log(); !slices.Equal(got, []string{"play 2"}) {
		t.Fatalf("%q", got)
	}
	st, err := e.State()
	if err != nil || st.Now.ID != "c" || st.Pos != 0 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestChoosingTheRestoredSongPlaysIt(t *testing.T) {
	e, log := restored(t)
	if err := e.JumpTo(1); err != nil {
		t.Fatal(err)
	}
	if got := log(); !slices.Equal(got, []string{"play 1"}) {
		t.Fatalf("%q", got)
	}
}

func TestPreviousAfterRestoreStartsTheSongAgain(t *testing.T) {
	e, log := restored(t)
	if err := e.Prev(); err != nil {
		t.Fatal(err)
	}
	st, err := e.State()
	if err != nil || st.Now.ID != "b" || st.Pos != 0 {
		t.Fatalf("%+v %v", st, err)
	}
	if got := log(); len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

func TestRestoreKeepsShuffleOnForLater(t *testing.T) {
	e, _ := restored(t)
	st, err := e.State()
	if err != nil || !st.Shuffle {
		t.Fatalf("shuffle was on: %+v %v", st, err)
	}
}

// The restored song is found by what it is, should the queue have been mixed
// before it was played.
func TestRestoredSongIsFoundAfterTheQueueMoved(t *testing.T) {
	e, log := restored(t)
	eval(t, e.ctx, `MusicKit.getInstance().queue.items.reverse(); MusicKit.getInstance().queue.items.push(MusicKit.getInstance().queue.items.shift()); true`, nil)
	// b is no longer at place 1
	if err := e.PlayPause(); err != nil {
		t.Fatal(err)
	}
	log()
	st, err := e.State()
	if err != nil || st.Now.ID != "b" {
		t.Fatalf("%+v %v", st.Now, err)
	}
}

// A song chosen before the restore got its turn is not replaced by it.
func TestRestoreGivesWayToWhatWasPlayed(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, resumeMock, nil)
	eval(t, ctx, `window.__amtuiPlayGeneration = 1; true`, nil)
	if err := (&Engine{ctx: ctx}).ResumeQueue([]string{"a"}, 0, 0); err != nil {
		t.Fatal(err)
	}
	var log []string
	eval(t, ctx, `__log`, &log)
	if len(log) != 0 {
		t.Fatalf("%q", log)
	}
}
