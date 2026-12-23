package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func bottomLine(m model) string {
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	return lines[len(lines)-1]
}

func versionModel(t *testing.T, w int, v string) model {
	t.Helper()
	old := version
	version = v
	t.Cleanup(func() { version = old })
	m := model{phase: phaseReady, w: w, h: 30}
	return m
}

func TestVersionSitsAtTheRightOfTheBottomBorder(t *testing.T) {
	m := versionModel(t, 100, "v0.2.0")
	got := bottomLine(m)
	if !strings.HasSuffix(got, " v0.2.0 ─╯") {
		t.Fatalf("bottom line = %q", got)
	}
	if width(got) != 100 {
		t.Fatalf("bottom line is %d cells wide", width(got))
	}
}

func TestVersionIsLeftOutWithoutABorderOrRoom(t *testing.T) {
	old := borderStyle
	t.Cleanup(func() { borderStyle = old })
	borderStyle = lipgloss.HiddenBorder()
	if got := bottomLine(versionModel(t, 100, "v0.2.0")); strings.Contains(got, "v0.2.0") {
		t.Fatalf("shown without a border: %q", got)
	}
	borderStyle = old
	long := strings.Repeat("9", 90)
	got := bottomLine(versionModel(t, 80, long))
	if strings.Contains(got, "999") || width(got) != 80 {
		t.Fatalf("a version that does not fit: %q", got)
	}
}

// A build from source says which commit it is.
func TestInstallScriptStampsTheVersion(t *testing.T) {
	want := "dev"
	if _, err := os.Stat(".git"); err == nil {
		out, err := exec.Command("git", "describe", "--tags", "--always", "--dirty").Output()
		if err == nil {
			want = strings.TrimSpace(string(out))
		}
	}
	env := newInstallerTestEnv(t, "/bin/sh", "Linux")
	if out, err := env.run(); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if log := string(mustReadFile(t, env.goLog)); !strings.Contains(log, "-X main.version="+want+" ") {
		t.Fatalf("build was not stamped with %q:\n%s", want, log)
	}
}

// Outside a git checkout, as from a source archive, it is "dev".
func TestInstallScriptWithoutGitStampsDev(t *testing.T) {
	env := newInstallerTestEnv(t, "/bin/sh", "Linux")
	dir := t.TempDir()
	for _, name := range []string{"install.sh", "go.mod"} {
		if err := os.WriteFile(filepath.Join(dir, name), mustReadFile(t, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", "./install.sh")
	cmd.Dir, cmd.Env = dir, env.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if log := string(mustReadFile(t, env.goLog)); !strings.Contains(log, "-X main.version=dev ") {
		t.Fatalf("build was not stamped dev:\n%s", log)
	}
}
