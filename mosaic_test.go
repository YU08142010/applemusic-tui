package main

import (
	"strings"
	"testing"
)

func TestMosaicChoosesHowCoversAreDrawn(t *testing.T) {
	for src, want := range map[string]bool{
		"":                            false,
		"[artwork]\nmosaic = false\n": false,
		"[artwork]\nmosaic = true\n":  true,
	} {
		if got := mosaicCovers(parseConfig(strings.NewReader(src))); got != want {
			t.Errorf("%q: mosaic %v", src, got)
		}
	}
	got := configMistakes(strings.NewReader("[artwork]\nmosaic = maybe\n"))
	if len(got) != 1 || got[0].problem != "not true or false, using false" {
		t.Errorf("%+v", got)
	}
}
