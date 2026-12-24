package engine

// What of the song is loaded: MusicKit leaves the flavor of the asset it chose
// on the item playing, as "28:ctrp256".

import "regexp"

var assetFlavor = regexp.MustCompile(`^\d+:c[a-z]*p(\d+)$`)

// qualityLabel is "256kbps AAC" for a flavor, "" when it does not say.
func qualityLabel(flavor string) string {
	m := assetFlavor.FindStringSubmatch(flavor)
	if m == nil {
		return ""
	}
	return m[1] + "kbps AAC"
}
