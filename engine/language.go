package engine

import (
	"context"
	"fmt"

	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// language is what names are asked for in. Connect sets it, and every browser
// opened after that uses it.
var language = "en-US"

// languageJS adds l=<language> to the player's Apple Music reads. The store has
// to be the account's own (see matchStorefront), but its default language need
// not be the one names are shown in.
const languageJS = `(() => {
  const send = window.fetch;
  window.fetch = function (input, init) {
    try {
      const plain = typeof input === 'string' || input instanceof URL;
      const url = new URL(plain ? input : input.url, location.href);
      const method = (init && init.method) || (!plain && input.method) || 'GET';
      if (method === 'GET' && /^(amp-)?api(-edge)?\.music\.apple\.com$/.test(url.hostname)
          && /^\/v1\/(catalog|me)\//.test(url.pathname)) {
        url.searchParams.set('l', %s);
        input = plain ? url.href : new Request(url.href, input);
      }
    } catch (e) { /* send the request as it was */ }
    return send.call(this, input, init);
  };
})()`

func languageScript(tag string) string { return fmt.Sprintf(languageJS, jsStr(tag)) }

// installLanguage puts languageJS in front of every document the tab loads.
func installLanguage(tag string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := cdppage.AddScriptToEvaluateOnNewDocument(languageScript(tag)).Do(ctx)
		return err
	})
}
