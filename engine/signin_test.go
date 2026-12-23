package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// fakeApple stands in for the sign-in form as it was found on the real site: a
// dialog of the player's own asks for the email, then a frame of another origin
// (the identity server) takes over.
func fakeApple(t *testing.T, afterEmail string) context.Context {
	t.Helper()
	id := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, idmsaPage)
	}))
	t.Cleanup(id.Close)
	music := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/authenticate" {
			fmt.Fprint(w, strings.ReplaceAll(authenticatePage, "NEXT", strings.ReplaceAll(afterEmail, "IDMSA", id.URL)))
			return
		}
		fmt.Fprint(w, playerPage)
	}))
	t.Cleanup(music.Close)

	oldMusic, oldID, oldWait := musicOrigin, identityOrigin, signInWait
	t.Cleanup(func() { musicOrigin, identityOrigin, signInWait = oldMusic, oldID, oldWait })
	musicOrigin, identityOrigin, signInWait = music.URL, id.URL, 4*time.Second

	ctx := testPage(t)
	if err := chromedp.Run(ctx, chromedp.Navigate(music.URL+"/")); err != nil {
		t.Fatal(err)
	}
	return ctx
}

const playerPage = `<!DOCTYPE html><script>
  const mk = { isAuthorized: false };
  window.MusicKit = { getInstance: () => mk };
  addEventListener('message', (e) => { if (e.data === 'authed') mk.isAuthorized = true; });
  function open_() { const f = document.createElement('iframe'); f.src = '/authenticate';
    f.style.cssText = 'width:600px;height:500px'; document.body.append(f); }
</script><button data-testid="sign-in-button" onclick="open_()">Sign In</button>`

const authenticatePage = `<!DOCTYPE html><form id="f"><input id="accountName" type="text"><button>Continue</button></form>
<script>
  document.getElementById('f').onsubmit = (e) => {
    e.preventDefault();
    const email = document.getElementById('accountName').value;
    if (email === 'nobody@example.test') { document.body.insertAdjacentHTML('beforeend', '<p role="alert">No such account.</p>'); return; }
    document.getElementById('f').style.display = 'none';
    NEXT
  };
</script>`

const nextIDMSA = `const f = document.createElement('iframe'); f.src = 'IDMSA/auth';
    f.style.cssText = 'width:500px;height:400px'; document.body.append(f);`

const idmsaPage = `<!DOCTYPE html><form id="f">
  <input id="account_name_text_field" type="text">
  <input id="password_text_field" type="password" tabindex="-1" style="opacity:0">
  <p id="errMsg"></p><button>Continue</button>
</form><div id="more"></div>
<script>
  const f = document.getElementById('f'), acc = document.getElementById('account_name_text_field'),
    pw = document.getElementById('password_text_field'), err = document.getElementById('errMsg');
  let step = 'email';
  f.onsubmit = (e) => {
    e.preventDefault();
    if (step === 'email') {
      if (acc.value !== 'me@example.test') { err.textContent = 'bad email'; return; }
      step = 'password'; pw.tabIndex = 0; pw.style.opacity = 1; return;
    }
    if (pw.value !== 'p@ss word é') { err.textContent = 'Check the account information you entered and try again.'; return; }
    f.remove(); code();
  };
  pw.oninput = acc.oninput = () => { err.textContent = ''; };
  function code() {
    const more = document.getElementById('more');
    more.innerHTML = '<p id="errMsg"></p>' + '<input class="form-security-code-input" maxlength="1">'.repeat(6);
    const boxes = [...more.querySelectorAll('input')];
    boxes.forEach((b, i) => b.oninput = () => {
      more.querySelector('p').textContent = '';
      if (boxes[i + 1]) return boxes[i + 1].focus();
      if (boxes.map((x) => x.value).join('') === '123456') {
        more.innerHTML = '<button id="trust-browser-1">Trust</button>';
        more.querySelector('button').onclick = () => top.postMessage('authed', '*');
      } else {
        more.querySelector('p').textContent = 'Incorrect verification code.';
        boxes.forEach((x) => { x.value = ''; });
      }
    });
  }
</script>`

// answers replies to the prompts in turn and notes what was asked.
func answers(asked *[]SignInPrompt, replies ...string) Asker {
	return func(p SignInPrompt) ([]byte, bool) {
		*asked = append(*asked, p)
		if len(replies) == 0 {
			return nil, false
		}
		r := replies[0]
		replies = replies[1:]
		return []byte(r), true
	}
}

func steps(asked []SignInPrompt) (out []string) {
	for _, p := range asked {
		s := p.Step
		if p.Error != "" {
			s += "!"
		}
		out = append(out, s)
	}
	return out
}

func TestFormSignInTypesWhatIsAskedFor(t *testing.T) {
	ctx := fakeApple(t, nextIDMSA)
	var asked []SignInPrompt
	err := driveSignIn(ctx, answers(&asked,
		"nobody@example.test", "me@example.test", "wrong", "p@ss word é", "000000", "123456"), func(string) {})
	if err != nil {
		t.Fatalf("%v after %v", err, steps(asked))
	}
	want := []string{"email", "email!", "password", "password!", "code", "code!"}
	if got := steps(asked); !slices.Equal(got, want) {
		t.Fatalf("asked %v, want %v", got, want)
	}
}

func TestFormSignInLeavesToTheWindow(t *testing.T) {
	for name, test := range map[string]struct {
		next    string
		replies []string
		want    []string
	}{
		"the person says so": {nextIDMSA, nil, []string{"email"}},
		"a screen it does not know": {
			`document.body.textContent = 'Please complete this puzzle';`,
			[]string{"me@example.test"}, []string{"email"},
		},
		"a look-alike from another address": {
			strings.ReplaceAll(nextIDMSA, "IDMSA/auth", "data:text/html,<input id=password_text_field type=password>"),
			[]string{"me@example.test"}, []string{"email"},
		},
		"a form somewhere else": {
			`const f = document.createElement('iframe'); f.srcdoc = '<input id="password_text_field" type="password">';
			 f.sandbox = ''; f.style.cssText = 'width:300px;height:200px'; document.body.append(f);`,
			[]string{"me@example.test"}, []string{"email"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := fakeApple(t, test.next)
			var asked []SignInPrompt
			err := driveSignIn(ctx, answers(&asked, test.replies...), func(string) {})
			if !errors.Is(err, errUseWindow) {
				t.Fatalf("err = %v", err)
			}
			if got := steps(asked); !slices.Equal(got, test.want) {
				t.Fatalf("asked %v, want %v", got, test.want)
			}
		})
	}
}

func TestSignInUsesTheFormBeforeAWindow(t *testing.T) {
	for _, test := range []struct {
		name string
		mode browserMode
		form error
		want []string
	}{
		{"headless, typed", modeHeadless, nil, []string{"open headless", "form", "quit", "open headless"}},
		{"parked, typed", modeParked, nil, []string{"open parked", "form"}},
		{"headless, window wanted", modeHeadless, errUseWindow,
			[]string{"open headless", "form", "close", "open visible", "quit", "open headless"}},
		{"debugging shows the window", modeVisible, nil, []string{"open visible", "close", "open visible"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var log []string
			oldOpen, oldQuit, oldForm := openBrowser, quitBrowser, formSignIn
			t.Cleanup(func() { openBrowser, quitBrowser, formSignIn = oldOpen, oldQuit, oldForm })
			signedIn := false
			openBrowser = func(_ string, mode browserMode) (context.Context, []context.CancelFunc, error) {
				log = append(log, "open "+map[browserMode]string{modeHeadless: "headless", modeVisible: "visible", modeParked: "parked"}[mode])
				// a window the person signs in to by hand is signed in
				authed := signedIn || (mode == modeVisible && slices.Contains(log, "close"))
				ctx := testPage(t)
				eval(t, ctx, fmt.Sprintf(`(() => { const mk = { isAuthorized: %t };
				  window.MusicKit = { getInstance: () => mk }; })()`, authed), nil)
				if mode == modeVisible {
					signedIn = signedIn || authed
				}
				return ctx, []context.CancelFunc{func() { log = append(log, "close") }}, nil
			}
			quitBrowser = func(context.Context, []context.CancelFunc) error {
				log = append(log, "quit")
				return nil
			}
			formSignIn = func(context.Context, Asker, func(string)) error {
				log = append(log, "form")
				signedIn = test.form == nil
				return test.form
			}
			var asked []SignInPrompt
			if _, _, err := signIn("dir", test.mode, func(string) {}, answers(&asked)); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(log, test.want) {
				t.Fatalf("browsers = %q, want %q", log, test.want)
			}
		})
	}
}
