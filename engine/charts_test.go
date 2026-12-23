package engine

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The rankings are chart kinds of their own, asked for with "with", and both
// run to more than one page. The storefront is the player's.
func TestChartsReadTheRankings(t *testing.T) {
	ctx := testPage(t)
	var ok bool
	eval(t, ctx, `(() => {
const list = (id, name) => ({ id, type: 'playlists', attributes: { name } });
window.MusicKit = { getInstance: () => ({ storefrontId: 'br', api: { music: async (path, p) => {
	if (path === '/next/city') return { data: { results: { cityCharts: [{ data: [list('c2', 'City two')] }] } } };
	if (path === '/next/daily') return { data: { results: { dailyGlobalTopCharts: [{ data: [list('d2', 'Daily two')] }] } } };
	if (path !== '/v1/catalog/br/charts') throw new Error('asked ' + path);
	const asked = String((p || {}).with || '').split(',');
	if ((p || {}).types !== 'playlists') throw new Error('types ' + (p || {}).types);
	const results = { playlists: [{ data: [list('p', 'Editorial')] }] };
	if (asked.includes('cityCharts')) results.cityCharts = [{ next: '/next/city', data: [list('c1', 'City one')] }];
	if (asked.includes('dailyGlobalTopCharts')) results.dailyGlobalTopCharts = [{ next: '/next/daily', data: [list('d1', 'Daily one')] }];
	return { data: { results } };
} } }) }; return true })()`, &ok)
	var got string
	js := storeJS(storeSections["charts"]) + `.then((s) => JSON.parse(s).value.map((x) => x.group + ':' + x.title).join(', '))`
	if err := chromedp.Run(ctx, chromedp.Evaluate(js, &got, awaitPromise)); err != nil {
		t.Fatal(err)
	}
	want := "Daily Top 100:Daily one, Daily Top 100:Daily two, City Charts:City one, City Charts:City two"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
