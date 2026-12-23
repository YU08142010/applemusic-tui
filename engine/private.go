package engine

// Keeping what is typed into a sign-in form off the disk.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// forgetful are the Chromium preferences that stop it keeping what is typed: no
// saved passwords, no remembered form fields, no spelling service.
var forgetful = map[string]any{
	"credentials_enable_service":              false,
	"credentials_enable_autosignin":           false,
	"profile.password_manager_enabled":        false,
	"profile.password_manager_leak_detection": false,
	"autofill.enabled":                        false,
	"autofill.profile_enabled":                false,
	"autofill.credit_card_enabled":            false,
	"search.suggest_enabled":                  false,
	"spellcheck.use_spelling_service":         false,
	// no offer to translate: the popup covers a music video
	"translate.enabled": false,
}

// keepNothing sets the profile up so, before the browser starts. Session files
// hold the contents of form fields and have no preference, so their folder is
// left empty and read-only.
func keepNothing(profile string) error {
	def := filepath.Join(profile, "Default")
	if err := os.MkdirAll(def, 0o700); err != nil {
		return err
	}
	sessions := filepath.Join(def, "Sessions")
	_ = os.Chmod(sessions, 0o700)
	if err := os.RemoveAll(sessions); err != nil {
		return err
	}
	if err := os.Mkdir(sessions, 0o500); err != nil {
		return err
	}
	path := filepath.Join(def, "Preferences")
	prefs := map[string]any{}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		// one Chromium cannot read either is started over
		if json.Unmarshal(b, &prefs) != nil || prefs == nil {
			prefs = map[string]any{}
		}
	}
	for name, value := range forgetful {
		setPref(prefs, name, value)
	}
	if b, err = json.Marshal(prefs); err != nil {
		return err
	}
	if err := os.WriteFile(path+".amtui", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".amtui", path)
}

// setPref sets a dotted preference name.
func setPref(prefs map[string]any, name string, value any) {
	head, rest, nested := strings.Cut(name, ".")
	if !nested {
		prefs[head] = value
		return
	}
	child, ok := prefs[head].(map[string]any)
	if !ok {
		child = map[string]any{}
		prefs[head] = child
	}
	setPref(child, rest, value)
}
