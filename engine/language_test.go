package engine

import (
	"slices"
	"testing"

	"github.com/chromedp/chromedp"
)

// The Japanese store answers in Japanese ("ボン・ジョヴィ") unless each request
// asks for English, and lrclib knows the song under its English name.
func TestEnglishJSAsksAppleForEnglish(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `window.seen = []; window.fetch = async (input) => { seen.push(typeof input === 'string' ? input : input.url || input.href); }`, nil)
	eval(t, ctx, englishJS, nil)
	eval(t, ctx, `(() => {
	  fetch('https://amp-api.music.apple.com/v1/catalog/jp/songs/1');
	  fetch(new URL('https://api.music.apple.com/v1/me/recent/played?limit=10'));
	  fetch(new Request('https://amp-api-edge.music.apple.com/v1/catalog/jp/search?term=a&l=ja'));
	  fetch('https://amp-api.music.apple.com/v1/me/ratings', { method: 'PUT' });
	  fetch('https://amp-api.music.apple.com/v1/play/assets');
	  fetch('https://example.com/v1/catalog/jp');
	})()`, nil)
	var got []string
	eval(t, ctx, `seen`, &got)
	want := []string{
		"https://amp-api.music.apple.com/v1/catalog/jp/songs/1?l=en-US",
		"https://api.music.apple.com/v1/me/recent/played?limit=10&l=en-US",
		"https://amp-api-edge.music.apple.com/v1/catalog/jp/search?term=a&l=en-US",
		"https://amp-api.music.apple.com/v1/me/ratings",
		"https://amp-api.music.apple.com/v1/play/assets",
		"https://example.com/v1/catalog/jp",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("fetched\n%q\nwant\n%q", got, want)
	}
}

// It has to be in place before the page's own scripts, on every load.
func TestInstallEnglishSurvivesNavigation(t *testing.T) {
	ctx := testPage(t)
	if err := chromedp.Run(ctx, installEnglish(), chromedp.Navigate("data:text/html,<p>one"), chromedp.Navigate("data:text/html,<p>two")); err != nil {
		t.Fatal(err)
	}
	var wrapped bool
	eval(t, ctx, `String(window.fetch).includes('en-US')`, &wrapped)
	if !wrapped {
		t.Fatal("fetch is not wrapped after navigating")
	}
}
