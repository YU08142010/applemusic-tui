package main

import (
	"strings"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

func TestConnectAsksForTheConfiguredLanguage(t *testing.T) {
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	for _, c := range []struct{ value, want string }{
		{"", "en-US"}, {"ja", "ja"}, {"zh-Hans-CN", "zh-Hans-CN"}, {"japanese", "en-US"},
	} {
		var got string
		engineConnect = func(_, _ bool, language, _ string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
			got = language
			return nil, nil
		}
		cfg := map[string]string{}
		if c.value != "" {
			cfg["apple.language"] = c.value
		}
		model{cfg: cfg}.connectCmd()()
		if got != c.want {
			t.Errorf("language %q asked for %q, want %q", c.value, got, c.want)
		}
	}
}

func TestAWrongLanguageIsReported(t *testing.T) {
	if got := configMistakes(strings.NewReader("[apple]\nlanguage = \"ja-JP\"\n")); len(got) != 0 {
		t.Fatalf("ja-JP reported: %v", got)
	}
	got := configMistakes(strings.NewReader("[apple]\nlanguage = \"japanese\"\n"))
	if len(got) != 1 || !strings.Contains(got[0].problem, "en-US") {
		t.Fatalf("mistakes = %v", got)
	}
}

func TestConnectAsksForTheConfiguredCountry(t *testing.T) {
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	for _, c := range []struct{ value, want string }{
		{"", ""}, {"auto", ""}, {"us", "us"}, {"JP", "jp"}, {"japan", ""},
	} {
		var got string
		engineConnect = func(_, _ bool, _, country string, _ func(string), _ engine.Asker) (*engine.Engine, error) {
			got = country
			return nil, nil
		}
		cfg := map[string]string{}
		if c.value != "" {
			cfg["apple.country"] = c.value
		}
		model{cfg: cfg}.connectCmd()()
		if got != c.want {
			t.Errorf("country %q asked for %q, want %q", c.value, got, c.want)
		}
	}
}

func TestAWrongCountryIsReported(t *testing.T) {
	for _, v := range []string{"auto", "us", "JP"} {
		if got := configMistakes(strings.NewReader("[apple]\ncountry = \"" + v + "\"\n")); len(got) != 0 {
			t.Errorf("%q reported: %v", v, got)
		}
	}
	got := configMistakes(strings.NewReader("[apple]\ncountry = \"japan\"\n"))
	if len(got) != 1 || !strings.Contains(got[0].problem, "auto") {
		t.Fatalf("mistakes = %v", got)
	}
}
