package engine

import (
	"context"

	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// englishJS adds l=en-US to the player's Apple Music reads. The store has to be
// the account's own (see matchStorefront), but its default language need not be
// the one names are shown in; the page's ?l= parameter leaves the data alone.
const englishJS = `(() => {
  const send = window.fetch;
  window.fetch = function (input, init) {
    try {
      const plain = typeof input === 'string' || input instanceof URL;
      const url = new URL(plain ? input : input.url, location.href);
      const method = (init && init.method) || (!plain && input.method) || 'GET';
      if (method === 'GET' && /^(amp-)?api(-edge)?\.music\.apple\.com$/.test(url.hostname)
          && /^\/v1\/(catalog|me)\//.test(url.pathname)) {
        url.searchParams.set('l', 'en-US');
        input = plain ? url.href : new Request(url.href, input);
      }
    } catch (e) { /* send the request as it was */ }
    return send.call(this, input, init);
  };
})()`

// installEnglish puts englishJS in front of every document the tab loads.
func installEnglish() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := cdppage.AddScriptToEvaluateOnNewDocument(englishJS).Do(ctx)
		return err
	})
}
