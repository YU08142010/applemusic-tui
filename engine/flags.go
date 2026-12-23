package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// disableFeatures is the --disable-features switch to start browser with: own,
// and what the user's flags file disables. Chrome heeds the last such switch
// only, and the distribution's launcher puts the file's before amtui's.
func disableFeatures(browser string, own ...string) string {
	const flag = "--disable-features="
	name := "chrome-flags.conf"
	if strings.Contains(filepath.Base(browser), "chromium") {
		name = "chromium-flags.conf"
	}
	all := slices.Clone(own)
	dir, err := os.UserConfigDir()
	if err != nil {
		return flag + strings.Join(all, ",")
	}
	b, _ := os.ReadFile(filepath.Join(dir, name))
	for _, line := range strings.Split(string(b), "\n") {
		for _, word := range strings.Fields(line) {
			if strings.HasPrefix(word, "#") {
				break
			}
			features, ok := strings.CutPrefix(strings.Trim(word, `"'`), flag)
			if !ok {
				continue
			}
			for _, f := range strings.Split(strings.Trim(features, `"'`), ",") {
				if f != "" && !slices.Contains(all, f) {
					all = append(all, f)
				}
			}
		}
	}
	return flag + strings.Join(all, ",")
}
