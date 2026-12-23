package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A second amtui says so, and leaves the running one's profile alone.
func TestSecondPlayerIsRefused(t *testing.T) {
	dir := t.TempDir()
	host, _ := os.Hostname()
	// stands for the running browser: its command line names the profile
	held := exec.Command("sh", "-c", "sleep 30; true", "chrome", "--user-data-dir="+dir)
	if err := held.Start(); err != nil {
		t.Fatal(err)
	}
	defer held.Process.Kill()
	lock := filepath.Join(dir, "SingletonLock")
	if err := os.Symlink(fmt.Sprintf("%s-%d", host, held.Process.Pid), lock); err != nil {
		t.Fatal(err)
	}
	// a program's command line shows a moment after it starts
	for i := 0; !inUse(dir) && i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	_, _, err := open(dir, modeHeadless)
	if err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Default")); !os.IsNotExist(err) {
		t.Error("the profile was written to")
	}
	held.Process.Kill()
	held.Wait()
	if inUse(dir) {
		t.Error("a lock left by a dead browser counts")
	}
}
