package engine

// What of the song is loaded. MusicKit sets the item's playbackData to the
// asset it chose, which leaves that asset's flavor ("28:ctrp256") and address on
// the item.

import "regexp"

// as Apple's own script reads it, which allows more after the number
var assetFlavor = regexp.MustCompile(`(?i)^\d+:c(?:tr|bc)p(\d+)`)

// qualityLabel is "256kbps AAC" for a flavor, "" when it does not say.
func qualityLabel(flavor string) string {
	m := assetFlavor.FindStringSubmatch(flavor)
	if m == nil {
		return ""
	}
	return m[1] + "kbps AAC"
}

// flavorJS is the flavor of what an item has loaded, "" when it does not say:
// never that of an asset that was merely offered. Once per item it also tells
// the console what there was to read, without the addresses (see AMTUI_DEBUG).
const flavorJS = `const flavorOf = (item) => {
    const assets = item.assets || [];
    const at = assets.find((a) => a && a.URL && a.URL === item.assetURL);
    const flavor = item.flavor || (item.playbackData || {}).flavor || (at && at.flavor) || '';
    const seen = item.id + ' ' + flavor;
    if (window.__amtuiFlavorSeen !== seen) {
      window.__amtuiFlavorSeen = seen;
      console.info('amtui quality: item ' + item.id + ', flavor "' + flavor + '", offered ' +
        (assets.map((a) => a && a.flavor).join(' ') || 'none') + ', loaded one known: ' + !!at);
    }
    return typeof flavor === 'string' ? flavor : '';
  };
  `
