package engine

// Signing in from the terminal: Apple's own form is filled in the player's
// browser with what the person types. Anything unexpected hands over to a
// window. What is typed stays in memory, goes only into a form of Apple's, and
// appears in no error or log.

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// The steps of the form a person is asked about.
const (
	StepEmail    = "email"
	StepPassword = "password"
	StepCode     = "code"
)

// SignInPrompt asks for what Apple's form wants next. Error is what the form
// said about the last answer.
type SignInPrompt struct{ Step, Error string }

// Asker returns the answer, or false to sign in in a window instead. The answer
// is wiped after use.
type Asker func(SignInPrompt) ([]byte, bool)

var errUseWindow = errors.New("sign in in the window")

// Vars so tests can put fake pages in Apple's place.
var (
	musicOrigin    = "https://music.apple.com"
	identityOrigin = "https://idmsa.apple.com"
	signInWait     = 30 * time.Second // for the form to answer
	formSignIn     = driveSignIn
)

// screenJS names what a frame of the form is asking for, and keeps the field to
// answer in. The form keeps later fields around unreachable, hence shown.
const screenJS = `(() => {
  const shown = (e) => {
    if (e.disabled || e.getAttribute('aria-hidden') === 'true') return false;
    const s = getComputedStyle(e), r = e.getBoundingClientRect();
    return s.display !== 'none' && s.visibility !== 'hidden' && s.opacity !== '0' && r.width > 0 && r.height > 0;
  };
  const all = (q) => [...document.querySelectorAll(q)].filter(shown);
  const field = (q) => all(q).find((e) => e.tabIndex >= 0);
  const error = all('#errMsg, .form-message-error, .si-error-message, [role="alert"]')
    .map((e) => e.textContent.trim().replace(/\s+/g, ' ')).find(Boolean) || '';
  const found = (step, el) => { globalThis.__amtuiField = el; return JSON.stringify({ step, error }); };
  let el = all('input.form-security-code-input, input[autocomplete="one-time-code"], input[aria-label*="Digit"]')[0];
  if (el) return found('code', el);
  el = field('#password_text_field');
  if (el) return found('password', el);
  el = field('#accountName, #account_name_text_field');
  if (el) return found('email', el);
  el = all('button').find((b) => b.id.startsWith('trust-browser'));
  if (el) return found('trust', el);
  return JSON.stringify({ step: '', error });
})()`

// screen is what one frame of the form is showing.
type screen struct {
	Step  string `json:"step"`
	Error string `json:"error"`
	frame cdp.FrameID
	world runtime.ExecutionContextID
}

func (s screen) key() string { return string(s.frame) + " " + s.Step }

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// frameShown is whether the frame element holding this frame can be seen.
func frameShown(ctx context.Context, id cdp.FrameID) bool {
	node, _, err := dom.GetFrameOwner(id).Do(ctx)
	if err != nil {
		return false
	}
	obj, err := dom.ResolveNode().WithBackendNodeID(node).Do(ctx)
	if err != nil {
		return false
	}
	r, _, err := runtime.CallFunctionOn(`function () {
	  const s = this.ownerDocument.defaultView.getComputedStyle(this), r = this.getBoundingClientRect();
	  return s.visibility !== 'hidden' && s.display !== 'none' && r.width > 0 && r.height > 0;
	}`).WithObjectID(obj.ObjectID).WithReturnByValue(true).Do(ctx)
	return err == nil && r != nil && string(r.Value) == "true"
}

// look finds the step the form is at. Only frames of Apple's two origins are
// read or typed into; the deepest one asking for something wins, and the
// identity server over the player's own dialog.
func look(ctx context.Context) (screen, error) {
	var best screen
	rank := func(s screen, origin string) int {
		n := map[string]int{StepCode: 8, "trust": 6, StepPassword: 4, StepEmail: 2}[s.Step]
		if origin == identityOrigin {
			n++
		}
		return n
	}
	bestRank := 0
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		tree, err := page.GetFrameTree().Do(ctx)
		if err != nil {
			return err
		}
		var walk func(t *page.FrameTree, root bool)
		walk = func(t *page.FrameTree, root bool) {
			if !root && !frameShown(ctx, t.Frame.ID) {
				return
			}
			if o := originOf(t.Frame.URL); o == musicOrigin || o == identityOrigin {
				if world, err := page.CreateIsolatedWorld(t.Frame.ID).Do(ctx); err == nil {
					r, _, err := runtime.Evaluate(screenJS).WithContextID(world).WithReturnByValue(true).Do(ctx)
					var raw string
					var s screen
					if err == nil && json.Unmarshal(r.Value, &raw) == nil && json.Unmarshal([]byte(raw), &s) == nil {
						s.frame, s.world = t.Frame.ID, world
						if n := rank(s, o); n > bestRank {
							best, bestRank = s, n
						} else if bestRank == 0 && s.Error != "" {
							best = s
						}
					}
				}
			}
			for _, child := range t.ChildFrames {
				walk(child, false)
			}
		}
		walk(tree, true)
		return nil
	}))
	return best, err
}

// inField evaluates js beside the field look found.
func inField(ctx context.Context, s screen, js string) (*runtime.RemoteObject, error) {
	r, _, err := runtime.Evaluate(js).WithContextID(s.world).Do(ctx)
	return r, err
}

// clickField clicks the field, or the button, of this screen.
func clickField(ctx context.Context, s screen) error {
	obj, err := inField(ctx, s, `__amtuiField.scrollIntoViewIfNeeded(), __amtuiField`)
	if err != nil {
		return err
	}
	quads, err := dom.GetContentQuads().WithObjectID(obj.ObjectID).Do(ctx)
	if err != nil || len(quads) == 0 || len(quads[0]) != 8 {
		return errUseWindow
	}
	q := quads[0]
	return chromedp.MouseClickXY((q[0]+q[4])/2, (q[1]+q[5])/2).Do(ctx)
}

// enter types value into the field of this screen. Nothing is typed unless the
// field really has the focus, so it cannot land anywhere else.
func enter(ctx context.Context, s screen, value []byte) error {
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		if err := clickField(ctx, s); err != nil {
			return err
		}
		focused, err := inField(ctx, s, `document.hasFocus() && document.activeElement === __amtuiField && (__amtuiField.select(), true)`)
		if err != nil || string(focused.Value) != "true" {
			return errUseWindow
		}
		if err := chromedp.KeyEvent(string(value)).Do(ctx); err != nil {
			return errUseWindow
		}
		if s.Step == StepCode {
			return nil // the form sends itself on the last digit
		}
		return chromedp.KeyEvent(kb.Enter).Do(ctx)
	}))
}

// driveSignIn fills Apple's sign-in form, asking for each answer. errUseWindow
// means the window has to take over.
func driveSignIn(ctx context.Context, ask Asker, status func(string)) error {
	status("opening the sign-in form…")
	if err := poll(ctx, `(() => { const b = document.querySelector('[data-testid="sign-in-button"]'); if (b) b.click(); return !!b; })()`,
		signInWait, "the sign-in button"); err != nil {
		return errUseWindow
	}

	var email []byte
	defer func() { clear(email) }()
	emailGiven := map[cdp.FrameID]bool{}
	var sent screen // what was last answered
	var sentAt time.Time
	since := time.Now()
	for {
		var authed bool
		if err := chromedp.Run(ctx, chromedp.Evaluate(mkAuthorized, &authed)); err == nil && authed {
			return nil
		}
		if time.Since(since) > signInWait {
			return errUseWindow
		}
		time.Sleep(500 * time.Millisecond)
		s, err := look(ctx)
		if err != nil {
			continue
		}
		if s.Step == "" {
			continue
		}
		// The same step again means it is still being checked, unless the form
		// says what was wrong with the answer.
		if s.key() == sent.key() && (s.Error == "" || time.Since(sentAt) < 1500*time.Millisecond) {
			continue
		}
		if s.Step == "trust" {
			if err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error { return clickField(ctx, s) })); err != nil {
				return errUseWindow
			}
			sent, sentAt, since = s, time.Now(), time.Now()
			continue
		}
		var value []byte
		if s.Step == StepEmail && s.Error == "" && len(email) > 0 && !emailGiven[s.frame] {
			// the identity server's frame may want the email once more
			value = append(value, email...)
		} else {
			v, ok := ask(SignInPrompt{s.Step, s.Error})
			if !ok {
				return errUseWindow
			}
			value = v
			status("signing in…")
		}
		if s.Step == StepEmail {
			clear(email)
			email = append([]byte(nil), value...)
			emailGiven[s.frame] = true
		}
		// The form may have moved on while the person was typing.
		if now, err := look(ctx); err == nil && now.key() == s.key() {
			s = now
		}
		err = enter(ctx, s, value)
		clear(value)
		if err != nil {
			return errUseWindow
		}
		sent, sentAt, since = s, time.Now(), time.Now()
	}
}
