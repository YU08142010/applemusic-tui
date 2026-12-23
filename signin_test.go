package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"

	tea "github.com/charmbracelet/bubbletea"
)

func asking(t *testing.T, step, said string) (model, chan []byte) {
	t.Helper()
	reply := make(chan []byte, 1)
	m := model{w: 100, h: 30, phase: phaseBoot, status: "signing in…", cursor: &cursor{}, marq: &marquee{}, askCh: make(chan signMsg)}
	next, _ := m.Update(signMsg{engine.SignInPrompt{Step: step, Error: said}, reply})
	return next.(model), reply
}

func signKeys(m model, keys ...tea.KeyMsg) model {
	for _, k := range keys {
		next, _ := m.Update(k)
		m = next.(model)
	}
	return m
}

func typed(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var signEnter = tea.KeyMsg{Type: tea.KeyEnter}

func TestPasswordIsNeverShown(t *testing.T) {
	m, reply := asking(t, engine.StepPassword, "")
	// q quits elsewhere in the boot screen; here it is part of the password
	m = signKeys(m, typed("qz7"), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, typed("éX"),
		tea.KeyMsg{Type: tea.KeyBackspace})
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "•••••") || strings.Contains(view, "qz7") {
		t.Fatalf("view:\n%s", view)
	}
	m = signKeys(m, signEnter)
	if got := string(<-reply); got != "qz7 é" {
		t.Fatalf("sent %q", got)
	}
	if m.form != nil {
		t.Error("the form is still there")
	}
}

func TestEmailTakesInputMethodText(t *testing.T) {
	m, reply := asking(t, engine.StepEmail, "")
	m = signKeys(m, typed("わたし@example.test"))
	view := m.View()
	if !strings.Contains(ansi.Strip(view), "わたし@example.test") {
		t.Fatalf("view:\n%s", ansi.Strip(view))
	}
	on, x, y := m.cursor.get()
	line := strings.Split(ansi.Strip(view), "\n")[y]
	if before := line[:strings.Index(line, "わたし@example.test")]; !on || x != width(before)+width("わたし@example.test") {
		t.Errorf("cursor %v at %d,%d on %q", on, x, y, line)
	}
	signKeys(m, signEnter)
	if got := string(<-reply); got != "わたし@example.test" {
		t.Fatalf("sent %q", got)
	}
}

func TestSignInCodeErrorAndWindow(t *testing.T) {
	m, reply := asking(t, engine.StepCode, "Incorrect verification code.")
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Incorrect verification code.") {
		t.Fatalf("view:\n%s", view)
	}
	m = signKeys(m, signEnter) // nothing typed: nothing sent
	if m.form == nil || len(reply) != 0 {
		t.Fatal("an empty answer was sent")
	}
	m = signKeys(m, typed("12 ab34\n56"), tea.KeyMsg{Type: tea.KeyEsc})
	if m.form != nil {
		t.Error("the form is still there")
	}
	if got := <-reply; got != nil {
		t.Fatalf("esc sent %q", got)
	}
}

func TestConnectAsksTheScreen(t *testing.T) {
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	got := make(chan string, 1)
	engineConnect = func(_, _ bool, _, _ string, _ func(string), ask engine.Asker) (*engine.Engine, error) {
		v, ok := ask(engine.SignInPrompt{Step: engine.StepEmail})
		if !ok {
			v = []byte("window")
		}
		got <- string(v)
		return nil, nil
	}
	m := model{statusCh: make(chan string, 1), askCh: make(chan signMsg), cfg: map[string]string{}}
	go m.connectCmd()()
	msg := listenAsk(m.askCh)().(signMsg)
	msg.reply <- nil
	if v := <-got; v != "window" {
		t.Fatalf("got %q", v)
	}
}
