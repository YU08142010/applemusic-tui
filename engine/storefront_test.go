package engine

import (
	"context"
	"fmt"
	"testing"
)

// Apple's web app plays 90 second previews when the page belongs to another
// country than the account, and https://music.apple.com/ can land on /us/.
func TestMatchStorefrontReopensTheAccountsOwnStore(t *testing.T) {
	for _, test := range []struct {
		name, account, page string
		authorized          bool
		want                string
	}{
		{"other country", "jp", "us", true, "https://music.apple.com/jp/new"},
		{"upper case code", "JP", "us", true, "https://music.apple.com/jp/new"},
		{"same country", "jp", "jp", true, ""},
		{"same country, other case", "JP", "jp", true, ""},
		{"signed out", "jp", "us", false, ""},
		{"not a country code", "../x", "us", true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := testPage(t)
			eval(t, ctx, fmt.Sprintf(`(() => {
			  const mk = { isAuthorized: %t, storefrontCountryCode: %s, storefrontId: %s };
			  window.MusicKit = { getInstance: () => mk };
			})()`, test.authorized, jsStr(test.account), jsStr(test.page)), nil)

			var got string
			old := navigatePage
			t.Cleanup(func() { navigatePage = old })
			navigatePage = func(_ context.Context, url string) error {
				got = url
				return nil
			}

			if err := matchStorefront(ctx); err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("navigated to %q, want %q", got, test.want)
			}
		})
	}
}

// Right after sign-in the account's country can still be empty. Giving up there
// leaves the page in the wrong store, playing previews.
func TestMatchStorefrontWaitsForTheAccountCountry(t *testing.T) {
	ctx := testPage(t)
	eval(t, ctx, `(() => {
	  const mk = { isAuthorized: true, storefrontCountryCode: '', storefrontId: 'us' };
	  window.MusicKit = { getInstance: () => mk };
	  setTimeout(() => { mk.storefrontCountryCode = 'jp'; }, 300);
	})()`, nil)

	var got string
	old := navigatePage
	t.Cleanup(func() { navigatePage = old })
	navigatePage = func(_ context.Context, url string) error {
		got = url
		return nil
	}
	if err := matchStorefront(ctx); err != nil {
		t.Fatal(err)
	}
	if got != "https://music.apple.com/jp/new" {
		t.Fatalf("navigated to %q, want the jp store", got)
	}
}

// A country chosen in the config wins over the account's, without waiting to
// learn the account's.
func TestMatchStorefrontOpensTheChosenCountry(t *testing.T) {
	for _, c := range []struct {
		chosen, account, page, want string
	}{
		{"us", "jp", "jp", "https://music.apple.com/us/new"},
		{"us", "jp", "us", ""},
		{"gb", "", "us", "https://music.apple.com/gb/new"},
	} {
		ctx := testPage(t)
		eval(t, ctx, fmt.Sprintf(`(() => {
		  const mk = { isAuthorized: true, storefrontCountryCode: %s, storefrontId: %s };
		  window.MusicKit = { getInstance: () => mk };
		})()`, jsStr(c.account), jsStr(c.page)), nil)

		var got string
		old, oldCountry := navigatePage, country
		t.Cleanup(func() { navigatePage, country = old, oldCountry })
		country = c.chosen
		navigatePage = func(_ context.Context, url string) error {
			got = url
			return nil
		}
		if err := matchStorefront(ctx); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("chosen %q, account %q, page %q: navigated to %q, want %q", c.chosen, c.account, c.page, got, c.want)
		}
	}
}
