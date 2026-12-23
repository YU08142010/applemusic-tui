package lyrics

import "testing"

const translated = `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:itunes="http://music.apple.com/lyric-ttml-internal" xml:lang="ko"><head><metadata><iTunesMetadata><translations>` +
	`<translation type="subtitle" xml:lang="en-US"><text for="L1">first line</text><text for="L2">second <span>(echo)</span></text><text for="L3">같은</text></translation>` +
	`<translation type="subtitle" xml:lang="ja-JP"><text for="L1">一行目</text></translation>` +
	`<translation type="subtitle" xml:lang="zh-Hant"><text for="L1">第一行</text></translation>` +
	`</translations></iTunesMetadata></metadata></head><body></body></tt>`

func original() Lyrics {
	return ParseTTML(`<tt xmlns:itunes="x"><body><div>` +
		`<p begin="1.0" itunes:key="L1">하나</p><p begin="2.0" itunes:key="L2">둘</p><p begin="3.0" itunes:key="L3">같은</p></div></body></tt>`)
}

func TestTranslateByLineKey(t *testing.T) {
	for lang, want := range map[string][3]string{
		"en-US":   {"first line", "second (echo)", ""},
		"en":      {"first line", "second (echo)", ""},
		"EN-gb":   {"first line", "second (echo)", ""},
		"ja":      {"一行目", "", ""},
		"zh-Hant": {"第一行", "", ""},
		"zh-Hans": {"", "", ""},
		"fr":      {"", "", ""},
		"":        {"", "", ""},
	} {
		l := original()
		l.Translate(translated, lang)
		for i, w := range want {
			if l.Lines[i].Trans != w {
				t.Errorf("%q line %d = %q, want %q", lang, i, l.Lines[i].Trans, w)
			}
		}
	}
}

func TestTranslateLeavesOtherLyricsAlone(t *testing.T) {
	l := Lyrics{Lines: []Line{{At: -1, Text: "no key"}}}
	l.Translate(translated, "en")
	l.Translate("<tt><broken", "en")
	if l.Lines[0].Trans != "" {
		t.Errorf("trans = %q", l.Lines[0].Trans)
	}
}

func TestAChineseRegionNamesItsWriting(t *testing.T) {
	for want, have := range map[string]string{"zh-TW": "zh-Hans", "zh-HK": "zh-Hans", "zh-CN": "zh-Hant"} {
		if closeness(want, have) != 0 {
			t.Errorf("%s answered by %s", want, have)
		}
	}
	for want, have := range map[string]string{"zh-TW": "zh-Hant", "zh-CN": "zh-Hans", "zh-SG": "zh-Hans", "zh-Hans": "zh-Hans-CN"} {
		if closeness(want, have) == 0 {
			t.Errorf("%s not answered by %s", want, have)
		}
	}
}
