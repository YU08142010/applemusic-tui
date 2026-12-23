package engine

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// inUse is whether a browser is running on this profile. Chromium's lock is a
// link to "host-pid", which a killed browser leaves behind.
func inUse(dir string) bool {
	to, err := os.Readlink(filepath.Join(dir, "SingletonLock"))
	if err != nil {
		return false
	}
	at := strings.LastIndex(to, "-")
	host, _ := os.Hostname()
	if at < 0 || to[:at] != host {
		return false
	}
	pid, err := strconv.Atoi(to[at+1:])
	if err != nil {
		return false
	}
	// the number may be another program's by now
	cmd, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	return err == nil && strings.Contains(string(cmd), dir)
}
