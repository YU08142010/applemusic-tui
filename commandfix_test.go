package main

import (
	"strings"
	"testing"
	"time"
)

func TestSignedValuesAreRelative(t *testing.T) {
	m := everything(t)
	m.sysOK = false
	m.st.Volume, m.st.Pos, m.st.Dur = 50, time.Minute, 4*time.Minute
	for q, want := range map[string]int{
		"volume +10": 60, "vol -5": 45, "vol - 5": 45, "volume +80%": 100, "volume -100": 0, "volume 10": 10,
	} {
		if got := runTyped(t, m, q); got.st.Volume != want {
			t.Errorf("%q: volume %d, want %d", q, got.st.Volume, want)
		}
	}
	for q, want := range map[string]time.Duration{
		"seek +30": 90 * time.Second, "seek -10": 50 * time.Second, "seek +1:30": 150 * time.Second,
		"seek +1h": 4 * time.Minute, "seek -5m": 0,
	} {
		if got := runTyped(t, m, q); got.st.Pos != want {
			t.Errorf("%q: %v, want %v", q, got.st.Pos, want)
		}
	}
	for q, want := range map[string]string{
		"volume +10": "Volume +10%", "vol -5": "Volume -5%", "seek +30": "Seek +0:30", "seek -1:30": "Seek -1:30",
		"volume +200": "vol", "seek +-3": "seek takes", "seek -+3": "seek takes", "sleep +10": "sleep takes",
	} {
		if got := matches(m, q); len(got) != 1 || !strings.HasPrefix(strings.ToLower(got[0]), strings.ToLower(want)) {
			t.Errorf("%q shows %q, want %q", q, got, want)
		}
	}
}

func TestLayoutsFromTheLibraryArePreviewed(t *testing.T) {
	open := func() model {
		m := layoutsModel(t)
		m.lib.open = true
		m = runTyped(t, m, "Layouts…")
		if m.layoutPick == nil || m.lib.open {
			t.Fatalf("picking: list %v, library %v", m.layoutPick != nil, m.lib.open)
		}
		return hit(t, m, "down")
	}
	if m := hit(t, open(), "esc"); !m.lib.open || m.layoutName() != "standard" {
		t.Errorf("esc: library %v, %s", m.lib.open, m.layoutName())
	}
	if m := hit(t, open(), "enter"); m.lib.open || m.layoutName() != "work" {
		t.Errorf("enter: library %v, %s", m.lib.open, m.layoutName())
	}
}

func TestAliasGoesOnAfterAConfirmedQuestion(t *testing.T) {
	m := aliasModel(t, "[commands]\nboth = [\"clear queue\", \"volume 90\"]\nasks = [\"sign out…\", \"volume 90\", \"next song\"]\n")
	m.sysOK = false
	asked := runTyped(t, m, "both")
	if asked.confirm == nil || asked.st.Volume == 90 {
		t.Fatal("ran past the question")
	}
	if got := hit(t, asked, "y"); got.st.Volume != 90 || got.confirm != nil {
		t.Errorf("yes: volume %d", got.st.Volume)
	}
	if got := hit(t, asked, "n"); got.st.Volume == 90 {
		t.Error("cancel ran the rest")
	}
	// what cannot be waited for says what was left out
	got := runTyped(t, m, "asks")
	if got.st.Volume == 90 || got.note != "not run: volume 90, next song" {
		t.Errorf("%d %q", got.st.Volume, got.note)
	}
}
