package engine

import (
	"context"
	"testing"
)

// A browser holding a fresh sign-in or sign-out is quit, not killed: killing it
// loses what it has not yet written.
func TestCloseQuitsAFreshSessionCleanly(t *testing.T) {
	old := quitBrowser
	defer func() { quitBrowser = old }()
	for _, fresh := range []bool{true, false} {
		quit := false
		quitBrowser = func(context.Context, []context.CancelFunc) error { quit = true; return nil }
		(&Engine{ctx: context.Background(), fresh: fresh}).Close()
		if quit != fresh {
			t.Errorf("fresh %v: quit %v", fresh, quit)
		}
	}
}
