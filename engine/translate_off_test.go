package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Chrome offers to translate a page over a music video; amtui's browser does not.
func TestTranslationIsNotOffered(t *testing.T) {
	dir := t.TempDir()
	if err := keepNothing(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "Default", "Preferences"))
	if err != nil {
		t.Fatal(err)
	}
	var prefs struct {
		Translate struct {
			Enabled *bool `json:"enabled"`
		} `json:"translate"`
	}
	if err := json.Unmarshal(b, &prefs); err != nil {
		t.Fatal(err)
	}
	if on := prefs.Translate.Enabled; on == nil || *on {
		t.Fatalf("translate.enabled is %v", on)
	}
}
