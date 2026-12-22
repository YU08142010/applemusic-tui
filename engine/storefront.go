package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/chromedp/chromedp"
)

// storefrontURLJS returns the page to open when the current one belongs to
// another country than the account, "" when there is nothing to do, and "?"
// while a signed-in player does not know the account's country yet. Apple's web
// app switches MusicKit to preview only on a mismatch: every track becomes a 90
// second excerpt taken from the middle of the song.
const storefrontURLJS = `(() => {
  const mk = MusicKit.getInstance();
  if (!mk.isAuthorized) return '';
  const account = String(mk.storefrontCountryCode || '').toLowerCase();
  if (!account) return '?';
  const page = String(mk.storefrontId || '').toLowerCase();
  if (!/^[a-z]{2}$/.test(account) || account === page) return '';
  return 'https://music.apple.com/' + account + '/new';
})()`

// storefrontWait bounds the wait for the account's country; past it the player
// is used as it is rather than not at all.
const storefrontWait = 10 * time.Second

// navigatePage is a var so tests can watch where the page is sent.
var navigatePage = func(ctx context.Context, url string) error {
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return chromedp.Run(tctx, chromedp.Navigate(url))
}

// matchStorefront reopens the page in the account's own storefront if needed.
// The account's country is only known once MusicKit is signed in.
func matchStorefront(ctx context.Context) error {
	var url string
	for deadline := time.Now().Add(storefrontWait); ; time.Sleep(200 * time.Millisecond) {
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := chromedp.Run(tctx, chromedp.Evaluate(storefrontURLJS, &url))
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
