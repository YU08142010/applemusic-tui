package main

// The headers of the library's lists: A to Z, then one for each writing system,
// under its own name, then "#".

import "unicode"

const headOther = "#"

// scripts are in the order their headers come. A new one is a line here.
var scripts = []struct {
	head   string
	tables []*unicode.RangeTable
}{
	{"Ελληνικά", []*unicode.RangeTable{unicode.Greek}},
	{"Кириллица", []*unicode.RangeTable{unicode.Cyrillic}},
	{"Հայերեն", []*unicode.RangeTable{unicode.Armenian}},
	{"ქართული", []*unicode.RangeTable{unicode.Georgian}},
	{"עברית", []*unicode.RangeTable{unicode.Hebrew}},
	{"العربية", []*unicode.RangeTable{unicode.Arabic}},
	{"ግዕዝ", []*unicode.RangeTable{unicode.Ethiopic}},
	{"देवनागरी", []*unicode.RangeTable{unicode.Devanagari}},
	{"বাংলা", []*unicode.RangeTable{unicode.Bengali}},
	{"ਗੁਰਮੁਖੀ", []*unicode.RangeTable{unicode.Gurmukhi}},
	{"ગુજરાતી", []*unicode.RangeTable{unicode.Gujarati}},
	{"ଓଡ଼ିଆ", []*unicode.RangeTable{unicode.Oriya}},
	{"தமிழ்", []*unicode.RangeTable{unicode.Tamil}},
	{"తెలుగు", []*unicode.RangeTable{unicode.Telugu}},
	{"ಕನ್ನಡ", []*unicode.RangeTable{unicode.Kannada}},
	{"മലയാളം", []*unicode.RangeTable{unicode.Malayalam}},
	{"සිංහල", []*unicode.RangeTable{unicode.Sinhala}},
	{"ไทย", []*unicode.RangeTable{unicode.Thai}},
	{"ລາວ", []*unicode.RangeTable{unicode.Lao}},
	{"မြန်မာ", []*unicode.RangeTable{unicode.Myanmar}},
	{"ខ្មែរ", []*unicode.RangeTable{unicode.Khmer}},
	{"한글", []*unicode.RangeTable{unicode.Hangul}},
	{"かな", []*unicode.RangeTable{unicode.Hiragana, unicode.Katakana}},
	{"漢字", []*unicode.RangeTable{unicode.Han}},
}

// Latin letters that carry their mark inside, filed with the letter they are.
var plainLatin = map[rune]rune{'ø': 'o', 'ł': 'l', 'đ': 'd', 'ð': 'd', 'æ': 'a', 'œ': 'o', 'ß': 's', 'þ': 't', 'ħ': 'h', 'ı': 'i'}

// headRank is where a header stands: A to Z first, "#" last.
func headRank(head string) int {
	if head == headOther {
		return len(scripts) + 1
	}
	for i, s := range scripts {
		if s.head == head {
			return i + 1
		}
	}
	return 0
}
