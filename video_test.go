package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/YU08142010/applemusic-tui/engine"
	"github.com/charmbracelet/x/ansi"
)

func videoEntry(kind, id, title string) libEntry {
	return libEntry{LibraryItem: engine.LibraryItem{Track: engine.Track{Kind: kind, ID: id, Title: title}}}
}

func TestVideoSettingNeedsAWindow(t *testing.T) {
	before, video := engineConnect, engine.Video
	t.Cleanup(func() { engineConnect, engine.Video = before, video })
	for _, test := range []struct {
		config          string
		video, headless bool
	}{
		{"", false, true},
		{"[browser]\nheadless = true\n[ui]\nvideo = true\n", true, false},
	} {
		var headless bool
		engineConnect = func(_, h bool, _, _ string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
			headless = h
			return &engine.Engine{}, nil
		}
		m := model{cfg: parseConfig(strings.NewReader(test.config)), statusCh: make(chan string, 8)}
		m.connectCmd()()
		if engine.Video != test.video || headless != test.headless {
			t.Errorf("%q: video %v, headless %v", test.config, engine.Video, headless)
		}
	}
}

func TestVideoSettingIsKnown(t *testing.T) {
	if got := configMistakes(strings.NewReader("[ui]\nvideo = true\n")); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestSongQueuesLeaveVideosOut(t *testing.T) {
	list := []libEntry{videoEntry("video", "1", "A"), videoEntry("song", "2", "B"), videoEntry("", "3", "C")}
	songs, at := withoutVideos(list, 2)
	if len(songs) != 2 || at != 1 || songs[at].ID != "3" {
		t.Errorf("%v %d", songs, at)
	}
	if got := songIDs(list); !slices.Equal(got, []string{"2", "3"}) {
		t.Errorf("%v", got)
	}
}

func TestAChosenVideoPlaysByItself(t *testing.T) {
	m := mouseModel(120, 40, 5)
	m.eng = &engine.Engine{}
	next, cmd := m.playSongs([]libEntry{videoEntry("song", "2", "B"), videoEntry("video", "1", "A")}, 1, "A", "Songs", nil)
	got := next.(model)
	if cmd == nil || got.loading != "A" || got.source != "" {
		t.Errorf("loading %q, source %q", got.loading, got.source)
	}
}

func TestSearchHistoryHidesVideosWhenOff(t *testing.T) {
	m := model{history: []engine.Track{{Kind: "video", ID: "1"}, {Kind: "song", ID: "2"}}}
	if got := m.curList(); len(got) != 1 || got[0].ID != "2" {
		t.Errorf("off: %v", got)
	}
	m.videos = true
	if got := m.curList(); len(got) != 2 {
		t.Errorf("on: %v", got)
	}
}

func TestLibraryHasMusicVideosOnlyWhenOn(t *testing.T) {
	for _, on := range []string{"false", "true"} {
		m := model{cfg: parseConfig(strings.NewReader("[ui]\nvideo = " + on + "\n"))}
		m = m.applyUI()
		at := slices.Index(m.lib.sections(), secVideos)
		if on == "false" && at >= 0 {
			t.Error("shown while off")
		}
		if on == "true" && (at < 1 || m.lib.sections()[at-1] != secSongs) {
			t.Errorf("sections %v", m.lib.sections())
		}
	}
	m := model{cfg: parseConfig(strings.NewReader("[ui]\nlibrary = \"music videos, songs\"\n"))}
	if got := m.applyUI().lib.sections(); !slices.Equal(got, []int{secSongs}) {
		t.Errorf("listed while off: %v", got)
	}
}

func TestArtistPageListsMusicVideos(t *testing.T) {
	m := mouseModel(120, 40, 5)
	m.eng = &engine.Engine{}
	m.artist = &artistView{id: "1", page: engine.ArtistPage{Name: "Drake",
		TopSongs: []engine.Track{{Kind: "song", ID: "2", Title: "Song"}},
		Videos:   []engine.Track{{Kind: "video", ID: "3", Title: "Hotline Video"}}}}
	lines, _, _ := m.artistBody(m.artist, 80, 30)
	text := strings.Join(lines, "\n")
	if !strings.Contains(text, "Music Videos") || !strings.Contains(text, "Hotline Video") {
		t.Fatalf("%s", text)
	}
	m.artist.sel = 1
	if got, ok := m.artist.chosen(); !ok || got.ID != "3" {
		t.Fatalf("chosen %+v", got)
	}
	next, cmd := m.artistEnter()
	if cmd == nil || next.(model).loading != "Hotline Video" {
		t.Errorf("loading %q", next.(model).loading)
	}
}

func TestNoSongMenuForAVideo(t *testing.T) {
	m := mouseModel(120, 40, 5)
	m.eng = &engine.Engine{}
	m.st.Queue[0].Kind, m.st.Queue[0].ID, m.selIdx = "video", "9", 0
	if got, _ := m.openSongMenu(); got.menu != nil {
		t.Error("menu opened")
	}
}

func TestResumeLeavesVideosOut(t *testing.T) {
	t.Setenv("AMTUI_CONFIG_DIR", t.TempDir())
	m := model{resume: true, st: engine.State{QueuePos: 2, Pos: 30 * time.Second, Queue: []engine.Track{
		{ID: "1", Kind: "video"}, {ID: "2"}, {ID: "3"}}}}
	m.saveResume()
	r, ok := loadResume()
	if !ok || !slices.Equal(r.IDs, []string{"2", "3"}) || r.Index != 1 || r.Pos != 30 {
		t.Fatalf("%v %+v", ok, r)
	}
	// a video playing leaves what was saved of the songs
	m.st.QueuePos, m.st.Pos = 0, 5*time.Second
	m.saveResume()
	if after, _ := loadResume(); !slices.Equal(after.IDs, r.IDs) || after.Index != 1 {
		t.Errorf("%+v", after)
	}
	_ = os.Remove(resumePath())
}

func TestVideoSizeKeyIsListedOnlyWhenOn(t *testing.T) {
	listed := func(m model) bool {
		for _, s := range m.helpFor() {
			for _, e := range s.entries {
				if e.keys == "V" {
					return true
				}
			}
		}
		return false
	}
	if listed(model{keys: allBound()}) || !listed(model{videos: true, keys: allBound()}) || listed(model{videos: true}) {
		t.Error("V is listed wrongly")
	}
}

func TestListeningRecordIsOfSongs(t *testing.T) {
	m, _ := panelModel(t, 200, 40, "queue", "stats")
	m.st.Now.Kind = "video"
	m.listen(time.Minute)
	if got := m.panelData().stats.Seconds; got != 0 {
		t.Errorf("%v seconds counted", got)
	}
}

func TestHelpStillFitsWithItsOptionalKeys(t *testing.T) {
	m := mouseModel(70, 22, 5)
	m.videos, m.keys = true, allBound()
	m.cfg = parseConfig(strings.NewReader("[ui]\nlyrics_translation = \"ja\"\n"))
	m.helpOpen = true
	view := ansi.Strip(m.View())
	for _, want := range []string{"video size", "translation", "quit"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q is cut off:\n%s", want, view)
		}
	}
}

func TestAmtuiSaysWhatRoomItNeeds(t *testing.T) {
	m := mouseModel(208, 54, 5)
	if w, h := m.videoRoom(); w != 70.0/208 || h != 22.0/54 {
		t.Errorf("standard layout: %v %v", w, h)
	}
	// a layout of one's own keeps its place where it can
	wide, _ := panelModel(t, 208, 54, "queue", "lyrics", "visualizer", "cover", "info")
	w, _ := wide.videoRoom()
	need := wide
	need.w = int(w*208 + 0.5)
	if need.w <= 70 || !need.layout().tiled {
		t.Errorf("keeps %d columns, tiled %v", need.w, need.layout().tiled)
	}
	need.w--
	if need.layout().tiled {
		t.Errorf("asks for more than the layout needs")
	}
}

func TestSigningOutKeepsTheMusicVideosSection(t *testing.T) {
	m := model{cfg: parseConfig(strings.NewReader("[ui]\nvideo = true\n"))}
	m = m.applyUI()
	m.forgetAccount()
	if !slices.Contains(m.lib.sections(), secVideos) {
		t.Error("section gone")
	}
}
