package engine

import (
	"slices"
	"testing"
)

const libraryMock = `(() => {
  window.calls = [];
  const item = (i, type) => ({ id: 'i.' + i, type, attributes: { name: 'n' + i, artistName: 'a', durationInMillis: 1000, playParams: i % 2 ? { catalogId: String(i) } : {} },
    relationships: { artists: { data: [{ id: 'r.' + (i % 3) }] } } });
  window.MusicKit = { getInstance: () => ({ api: { music: async (path, params) => {
    window.calls.push(path + ' ' + (params.offset || 0));
    if (path.includes('p.empty')) throw Object.assign(new Error('NOT_FOUND'), { errorCode: 'NOT_FOUND' });
    if (path.includes('p.denied')) return { data: { errors: [{ detail: 'no subscription' }] } };
    const total = 230, offset = params.offset || 0;
    const data = Array.from({ length: Math.min(100, total - offset) }, (_, i) => item(offset + i, 'library-songs'));
    return { data: { data, meta: { total }, next: offset + 100 < total ? 'more' : undefined } };
  } } }) };
  return true;
})()`

func TestLibraryLoadsEveryPage(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, libraryMock, &ok)
	e := &Engine{ctx: ctx}
	// A library read must not wait for whatever holds the engine.
	e.mu.Lock()
	defer e.mu.Unlock()

	got, err := e.LibrarySection("songs")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 230 || got[229].ID != "i.229" {
		t.Fatalf("got %d songs, want all 230 in order", len(got))
	}
	if got[1].ID != "i.1" || got[1].Kind != "song" {
		t.Errorf("ids: %+v %+v", got[1], got[2])
	}
	if !slices.Equal(got[4].Artists, []string{"r.1"}) {
		t.Errorf("artists = %v", got[4].Artists)
	}

	if got, err := e.LibraryTracks("playlist", "p.empty"); err != nil || len(got) != 0 {
		t.Errorf("an empty playlist: %d songs, %v", len(got), err)
	}
	if _, err := e.LibraryTracks("album", "p.denied"); err == nil || err.Error() != "no subscription" {
		t.Errorf("refusal = %v", err)
	}
	if _, err := e.LibrarySection("nope"); err == nil {
		t.Error("unknown section accepted")
	}
}

// What was just deleted is still listed for a while, with nothing but its id.
func TestADeletedItemWithNoNameIsLeftOut(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => {
	  window.MusicKit = { getInstance: () => ({ api: { music: async () => ({ data: { data: [
	    { id: 'p.1', type: 'library-playlists', attributes: { name: 'Rock' } },
	    { id: 'p.2', type: 'library-playlists' },
	  ], meta: { total: 2 } } }) } }) };
	  return true;
	})()`, &ok)
	got, err := (&Engine{ctx: ctx}).LibrarySection("playlists")
	if err != nil || len(got) != 1 || got[0].ID != "p.1" {
		t.Errorf("got %+v, %v", got, err)
	}
}
