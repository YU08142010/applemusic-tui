package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

// country is a store chosen in place of the account's own, "" for the account's.
// Connect sets it.
var country string

// storefrontURLJS returns the page to open when the current one belongs to
// another country than the wanted one (the account's unless one is given), ""
// when there is nothing to do, and "?"
// while a signed-in player does not know the account's country yet. Apple's web
// app switches MusicKit to preview only on a mismatch: every track becomes a 90
// second excerpt taken from the middle of the song.
const storefrontURLJS = `((chosen) => {
  const mk = MusicKit.getInstance();
  if (!mk.isAuthorized) return '';
  const want = chosen || String(mk.storefrontCountryCode || '').toLowerCase();
  if (!want) return '?';
  const page = String(mk.storefrontId || '').toLowerCase();
  if (!/^[a-z]{2}$/.test(want) || want === page) return '';
  return 'https://music.apple.com/' + want + '/new';
})`

// storefrontWait bounds the wait for the account's country; past it the player
// is used as it is rather than not at all.
const storefrontWait = 10 * time.Second

// navigatePage is a var so tests can watch where the page is sent.
var navigatePage = func(ctx context.Context, url string) error {
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return chromedp.Run(tctx, chromedp.Navigate(url))
}

// matchStorefront reopens the page in the account's own storefront, or the
// chosen one, if needed. The account's country is only known once MusicKit is
// signed in.
func matchStorefront(ctx context.Context) error {
	var url string
	for deadline := time.Now().Add(storefrontWait); ; time.Sleep(200 * time.Millisecond) {
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := chromedp.Run(tctx, chromedp.Evaluate(storefrontURLJS+"("+jsStr(country)+")", &url))
		cancel()
		if err != nil {
			return fmt.Errorf("reading the account storefront: %w", err)
		}
		if url != "?" || time.Now().After(deadline) {
			break
		}
	}
	if url == "" || url == "?" {
		return nil
	}
	if err := navigatePage(ctx, url); err != nil {
		return fmt.Errorf("opening %s: %w", url, err)
	}
	return poll(ctx, mkAuthorized, 60*time.Second, "your Apple Music storefront")
}
