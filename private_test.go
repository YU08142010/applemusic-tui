package main

import (
	"syscall"
	"testing"

	"github.com/YU08142010/applemusic-tui/engine"
)

// A core dump would write whatever is in memory, a password included, to disk.
func TestNoCoreDumps(t *testing.T) {
	noCoreDumps()
	t.Cleanup(func() { syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 1, 0) })
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil || limit.Cur != 0 {
		t.Errorf("core size limit %d, %v", limit.Cur, err)
	}
	if d, _, _ := syscall.Syscall(syscall.SYS_PRCTL, syscall.PR_GET_DUMPABLE, 0, 0); d != 0 {
		t.Errorf("dumpable = %d", d)
	}
}

// What is typed stays in one place, which can then be wiped.
func TestTypedSignInIsWiped(t *testing.T) {
	m, reply := asking(t, engine.StepPassword, "")
	k := typed("secret")
	m = signKeys(m, k)
	if string(k.Runes) == "secret" {
		t.Error("the key message still holds the text")
	}
	buf := m.form.value
	for range 100 {
		m = signKeys(m, typed("xxxxxxxx"))
	}
	if &m.form.value[0] != &buf[0] {
		t.Error("growing the text left copies of it behind")
	}
	m = signKeys(m, signEnter)
	for _, r := range buf[:cap(buf)] {
		if r != 0 {
			t.Fatal("the typed text was not wiped")
		}
	}
	if got := <-reply; len(got) != signMax {
		t.Errorf("sent %d bytes", len(got))
	}
}

func TestTerminalSignInCanBeTurnedOff(t *testing.T) {
	old := engineConnect
	t.Cleanup(func() { engineConnect = old })
	for value, want := range map[string]bool{"": true, "true": true, "false": false} {
		var asks bool
		engineConnect = func(_, _ bool, _, _ string, _ func(string), ask engine.Asker) (*engine.Engine, error) {
			asks = ask != nil
			return nil, nil
		}
		m := model{statusCh: make(chan string, 1), askCh: make(chan signMsg), cfg: map[string]string{}}
		if value != "" {
			m.cfg["browser.terminal_sign_in"] = value
		}
		m.connectCmd()()
		if asks != want {
			t.Errorf("terminal_sign_in = %q: asks = %v", value, asks)
		}
	}
}
