package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const (
	startMarker = "# >>> amtui installer >>>"
	endMarker   = "# <<< amtui installer <<<"
)

type installerTestEnv struct {
	root    string
	home    string
	fakeBin string
	tempDir string
	goLog   string
	env     []string
}

func TestInstallScriptInstallsAndConfiguresShellPath(t *testing.T) {
	tests := []struct {
		name       string
		shell      string
		configPath string
		pathLine   string
		guarded    bool
	}{
		{
			name:       "zsh",
			shell:      "/bin/zsh",
			configPath: ".zshrc",
			pathLine:   `export PATH="$HOME/.local/bin:$PATH"`,
			guarded:    true,
		},
		{
			name:       "fish",
			shell:      "/usr/bin/fish",
			configPath: ".config/fish/config.fish",
			pathLine:   `fish_add_path -g "$HOME/.local/bin"`,
		},
		{
			name:       "unknown shell",
			shell:      "/opt/local/bin/nushell",
			configPath: ".profile",
			pathLine:   `export PATH="$HOME/.local/bin:$PATH"`,
			guarded:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testEnv := newInstallerTestEnv(t, tt.shell, "Linux")
			for range 2 {
				output, err := testEnv.run()
				if err != nil {
					t.Fatalf("install.sh failed: %v\n%s", err, output)
				}
			}

			assertInstalledCommands(t, filepath.Join(testEnv.home, ".local", "bin"))
			configPath := filepath.Join(testEnv.home, tt.configPath)
			config := mustReadFile(t, configPath)
			assertManagedBlock(t, configPath, config)
			if !strings.Contains(string(config), tt.pathLine) {
				t.Fatalf("%s lacks %q:\n%s", configPath, tt.pathLine, config)
			}
			if tt.guarded && !strings.Contains(string(config), `case ":$PATH:" in`) {
				t.Fatalf("%s PATH block is not guarded:\n%s", configPath, config)
			}
		})
	}
}

func TestInstallScriptConfiguresBashInteractiveAndLoginShells(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/bash", "Linux")
	for range 2 {
		output, err := testEnv.run()
		if err != nil {
			t.Fatalf("install.sh failed: %v\n%s", err, output)
		}
	}

	bashrc := filepath.Join(testEnv.home, ".bashrc")
	bashProfile := filepath.Join(testEnv.home, ".bash_profile")
	for _, configPath := range []string{bashrc, bashProfile} {
		config := mustReadFile(t, configPath)
		assertManagedBlock(t, configPath, config)
		if !strings.Contains(string(config), `case ":$PATH:" in`) {
			t.Fatalf("%s PATH block is not guarded:\n%s", configPath, config)
		}
	}

	wantEntry := filepath.Join(testEnv.home, ".local", "bin")
	sourcedPath := sourcePOSIXConfigs(t, testEnv.env, bashrc, bashProfile, bashrc, bashProfile)
	if count := pathEntryCount(sourcedPath, wantEntry); count != 1 {
		t.Fatalf("sourcing bash configs twice produced %d PATH entries, want 1: %s", count, sourcedPath)
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is unavailable")
	}
	t.Run("interactive non-login", func(t *testing.T) {
		cmd := exec.Command(bash, "--noprofile", "--rcfile", bashrc, "-i", "-c",
			`printf '__AMTUI_PATH__%s\n' "$PATH"`)
		cmd.Env = replaceEnv(testEnv.env, "PATH=/usr/bin:/bin", "PS1=")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("interactive bash failed: %v\n%s", err, output)
		}
		got := markedValue(t, string(output), "__AMTUI_PATH__")
		if count := pathEntryCount(got, wantEntry); count != 1 {
			t.Fatalf("interactive bash PATH has %d entries, want 1: %s\n%s", count, got, output)
		}
	})
	t.Run("login", func(t *testing.T) {
		cmd := exec.Command(bash, "--norc", "--login", "-c",
			`printf '__AMTUI_PATH__%s\n' "$PATH"`)
		cmd.Env = replaceEnv(testEnv.env, "PATH=/usr/bin:/bin")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("login bash failed: %v\n%s", err, output)
		}
		got := markedValue(t, string(output), "__AMTUI_PATH__")
		if count := pathEntryCount(got, wantEntry); count != 1 {
			t.Fatalf("login bash PATH has %d entries, want 1: %s\n%s", count, got, output)
		}
	})
}

func TestInstallScriptUsesExistingProfileForBashLogin(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/bash", "Linux")
	profilePath := filepath.Join(testEnv.home, ".profile")
	original := []byte("# existing login settings\nexport KEEP=1\n")
	if err := os.WriteFile(profilePath, original, 0o644); err != nil {
		t.Fatal(err)
	}

	output, err := testEnv.run()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	profile := mustReadFile(t, profilePath)
	if !bytes.HasPrefix(profile, original) {
		t.Fatalf("existing .profile contents were not preserved:\n%s", profile)
	}
	assertManagedBlock(t, profilePath, profile)
	bashrcPath := filepath.Join(testEnv.home, ".bashrc")
	assertManagedBlock(t, bashrcPath, mustReadFile(t, bashrcPath))
	if _, statErr := os.Lstat(filepath.Join(testEnv.home, ".bash_profile")); !os.IsNotExist(statErr) {
		t.Fatalf("installer shadowed existing .profile with .bash_profile: %v", statErr)
	}

	wantEntry := filepath.Join(testEnv.home, ".local", "bin")
	sourcedPath := sourcePOSIXConfigs(t, testEnv.env, bashrcPath, profilePath)
	if count := pathEntryCount(sourcedPath, wantEntry); count != 1 {
		t.Fatalf("bash config fallback produced %d PATH entries, want 1: %s", count, sourcedPath)
	}
}

func TestInstallScriptPreservesSymlinkedShellConfig(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	targetDir := filepath.Join(testEnv.home, "shell config")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	targetPath := filepath.Join(targetDir, "real.zshrc")
	original := []byte("# existing settings\nexport KEEP=1\n")
	if err := os.WriteFile(targetPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(testEnv.home, ".zshrc")
	if err := os.Symlink(filepath.Join("shell config", "real.zshrc"), configPath); err != nil {
		t.Fatal(err)
	}

	output, err := testEnv.run()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}

	info, err := os.Lstat(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a symlink", configPath)
	}
	target := mustReadFile(t, targetPath)
	if !bytes.HasPrefix(target, original) {
		t.Fatalf("symlink target lost existing contents:\n%s", target)
	}
	assertManagedBlock(t, targetPath, target)
}

func TestInstallScriptRejectsUnterminatedManagedBlockWithoutChanges(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	configPath := filepath.Join(testEnv.home, ".zshrc")
	original := []byte("# keep this byte-for-byte\n" + startMarker + "\nexport BROKEN=1")
	if err := os.WriteFile(configPath, original, 0o640); err != nil {
		t.Fatal(err)
	}

	output, err := testEnv.run()
	if err == nil {
		t.Fatalf("install.sh accepted an unterminated managed block:\n%s", output)
	}
	if !strings.Contains(strings.ToLower(string(output)), "unterminated") {
		t.Fatalf("error does not explain the unterminated block:\n%s", output)
	}
	if got := mustReadFile(t, configPath); !bytes.Equal(got, original) {
		t.Fatalf("malformed config changed\nwant: %q\n got: %q", original, got)
	}
	if strings.Contains(readFileIfExists(t, testEnv.goLog), "build") {
		t.Fatalf("build ran before shell config preflight:\n%s", readFileIfExists(t, testEnv.goLog))
	}
	if _, statErr := os.Stat(filepath.Join(testEnv.home, ".local", "bin")); !os.IsNotExist(statErr) {
		t.Fatalf("failed preflight created install directory: %v", statErr)
	}
}

func TestInstallScriptPreflightsEveryDestinationConflict(t *testing.T) {
	tests := []struct {
		name     string
		conflict string
		symlink  bool
	}{
		{name: "main binary symlink", conflict: "amtui", symlink: true},
		{name: "main binary directory", conflict: "amtui"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
			prefix := filepath.Join(testEnv.root, "prefix")
			if err := os.MkdirAll(prefix, 0o755); err != nil {
				t.Fatal(err)
			}
			conflictPath := filepath.Join(prefix, tt.conflict)
			if tt.symlink {
				victim := filepath.Join(testEnv.root, "victim")
				if err := os.WriteFile(victim, []byte("do not overwrite"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(victim, conflictPath); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(conflictPath, 0o755); err != nil {
				t.Fatal(err)
			}

			output, err := testEnv.run("--prefix", prefix, "--no-path")
			if err == nil {
				t.Fatalf("install.sh accepted destination conflict:\n%s", output)
			}
			if !strings.Contains(string(output), "already exists") {
				t.Fatalf("conflict error is unclear:\n%s", output)
			}
			if strings.Contains(readFileIfExists(t, testEnv.goLog), "build") {
				t.Fatalf("build ran before conflict preflight:\n%s", readFileIfExists(t, testEnv.goLog))
			}
			if tt.symlink {
				if _, readlinkErr := os.Readlink(conflictPath); readlinkErr != nil {
					t.Fatalf("main conflict symlink was replaced: %v", readlinkErr)
				}
			}
		})
	}
}

func TestInstallScriptPreflightsInvalidPrefixBeforeBuild(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	prefix := filepath.Join(testEnv.root, "prefix-is-a-file")
	if err := os.WriteFile(prefix, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err == nil {
		t.Fatalf("install.sh accepted a non-directory prefix:\n%s", output)
	}
	if !strings.Contains(string(output), "already exists") {
		t.Fatalf("invalid-prefix error is unclear:\n%s", output)
	}
	if strings.Contains(readFileIfExists(t, testEnv.goLog), "build") {
		t.Fatalf("build ran before prefix preflight:\n%s", readFileIfExists(t, testEnv.goLog))
	}
	if got := mustReadFile(t, prefix); string(got) != "keep" {
		t.Fatalf("invalid prefix changed: %q", got)
	}
}

// The installer no longer owns these names, so whatever is there stays.
func TestInstallScriptLeavesOtherCommandsAlone(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	prefix := filepath.Join(testEnv.root, "prefix")
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{"applemusic", "applemusic-tui"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(prefix, name), []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	for _, name := range names {
		if got := mustReadFile(t, filepath.Join(prefix, name)); string(got) != "keep" {
			t.Fatalf("%s changed to %q", name, got)
		}
	}
}

func TestInstallScriptCleansShellTempFileOnFailure(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	writeExecutable(t, filepath.Join(testEnv.fakeBin, "mv"), `#!/bin/sh
set -eu
for arg in "$@"; do
  case "$arg" in
    */.amtui-shell.*|*/amtui-shell.*) exit 23 ;;
  esac
done
exec /bin/mv "$@"
`)

	output, err := testEnv.run()
	if err == nil {
		t.Fatalf("install.sh unexpectedly survived shell-config mv failure:\n%s", output)
	}
	for _, pattern := range []string{
		filepath.Join(testEnv.home, ".amtui-shell.*"),
		filepath.Join(testEnv.tempDir, ".amtui-shell.*"),
		filepath.Join(testEnv.tempDir, "amtui-shell.*"),
	} {
		matches, globErr := filepath.Glob(pattern)
		if globErr != nil {
			t.Fatal(globErr)
		}
		if len(matches) != 0 {
			t.Fatalf("shell temp file leaked after failure: %v", matches)
		}
	}
}

func TestInstallScriptPathGuardHandlesQuotedPrefixAndRepeatedSource(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	prefix := filepath.Join(testEnv.root, "custom apps", "it's", "bin")
	output, err := testEnv.run("--prefix", prefix)
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}

	configPath := filepath.Join(testEnv.home, ".zshrc")
	sourcedPath := sourcePOSIXConfigs(t, testEnv.env, configPath, configPath, configPath)
	if count := pathEntryCount(sourcedPath, prefix); count != 1 {
		t.Fatalf("repeated source produced %d custom-prefix entries, want 1: %s", count, sourcedPath)
	}
}

func TestInstallScriptUsesZDOTDIRAndPrintsSafeSourceInstruction(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	zdotdir := filepath.Join(testEnv.root, `z dot's "$HOME" directory`)
	testEnv.env = replaceEnv(testEnv.env, "ZDOTDIR="+zdotdir)

	output, err := testEnv.run()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	configPath := filepath.Join(zdotdir, ".zshrc")
	if _, statErr := os.Stat(configPath); statErr != nil {
		t.Fatalf("ZDOTDIR config: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(testEnv.home, ".zshrc")); !os.IsNotExist(statErr) {
		t.Fatalf("installer ignored nonempty ZDOTDIR: %v", statErr)
	}

	instruction := sourceInstruction(t, string(output))
	cmd := exec.Command("sh", "-c", instruction+`; printf '__AMTUI_PATH__%s\n' "$PATH"`)
	cmd.Env = replaceEnv(testEnv.env, "PATH=/usr/bin:/bin")
	sourceOutput, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("printed source instruction is unsafe or ambiguous: %q\n%v\n%s",
			instruction, err, sourceOutput)
	}
	gotPath := markedValue(t, string(sourceOutput), "__AMTUI_PATH__")
	wantEntry := filepath.Join(testEnv.home, ".local", "bin")
	if count := pathEntryCount(gotPath, wantEntry); count != 1 {
		t.Fatalf("source instruction produced %d PATH entries, want 1: %s", count, gotPath)
	}
}

func TestInstallScriptHelpWorksWithoutHome(t *testing.T) {
	cmd := exec.Command("sh", "./install.sh", "--help")
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=C", "LC_ALL=C"}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("--help requires HOME: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "Usage:") || !strings.Contains(string(output), "--prefix") {
		t.Fatalf("unexpected help output:\n%s", output)
	}
}

func TestInstallScriptBuildsStaticLinuxBinary(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	prefix := filepath.Join(testEnv.root, "prefix")
	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	log := readFileIfExists(t, testEnv.goLog)
	if !strings.Contains(log, "CGO_ENABLED=0\n") {
		t.Fatalf("build has wrong CGO environment:\n%s", log)
	}
}

func TestInstallScriptRejectsOtherSystems(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Darwin")
	prefix := filepath.Join(testEnv.root, "prefix")
	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err == nil || !strings.Contains(string(output), "unsupported operating system: Darwin") {
		t.Fatalf("Darwin was not rejected: %v\n%s", err, output)
	}
}

func TestInstallScriptTreatsGoVersionFailureAsFatal(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	testEnv.env = replaceEnv(testEnv.env, "FAKE_GO_VERSION_FAIL=1")
	prefix := filepath.Join(testEnv.root, "prefix")

	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err == nil {
		t.Fatalf("install.sh ignored go version failure:\n%s", output)
	}
	if !strings.Contains(strings.ToLower(string(output)), "go version") {
		t.Fatalf("go version failure is unclear:\n%s", output)
	}
	log := readFileIfExists(t, testEnv.goLog)
	if strings.Contains(log, "build") {
		t.Fatalf("build ran after go version failed:\n%s", log)
	}
	if _, statErr := os.Stat(prefix); !os.IsNotExist(statErr) {
		t.Fatalf("go version failure created install prefix: %v", statErr)
	}
}

func TestInstallScriptFallsBackFromReadOnlyGoModuleCacheAndCleansIt(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	moduleCache := filepath.Join(testEnv.root, "readonly-module-cache")
	if err := os.MkdirAll(moduleCache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(moduleCache, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(moduleCache, 0o755)
	})
	testEnv.env = replaceEnv(testEnv.env,
		"GOMODCACHE="+moduleCache,
		"FAKE_GO_READONLY_CACHE=1",
	)

	output, err := testEnv.run("--prefix", filepath.Join(testEnv.root, "prefix"), "--no-path")
	if err != nil {
		t.Fatalf("install.sh failed instead of using a temporary module cache: %v\n%s", err, output)
	}
	lowerOutput := strings.ToLower(string(output))
	if !strings.Contains(lowerOutput, "not writable") ||
		!strings.Contains(lowerOutput, "temporary module cache") {
		t.Fatalf("module-cache fallback was not reported:\n%s", output)
	}
	log := readFileIfExists(t, testEnv.goLog)
	usedCache := logValue(log, "GOMODCACHE")
	if usedCache == "" || usedCache == moduleCache {
		t.Fatalf("build did not use a fallback GOMODCACHE:\n%s", log)
	}
	if _, statErr := os.Stat(usedCache); !os.IsNotExist(statErr) {
		t.Fatalf("temporary module cache was not cleaned: %s (%v)", usedCache, statErr)
	}
	info, err := os.Stat(moduleCache)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o555 {
		t.Fatalf("installer chmodded configured module cache: %v", got)
	}
}

func TestInstallScriptStagesMainBinaryBeforeAtomicMove(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	fsLog := filepath.Join(testEnv.root, "fs.log")
	testEnv.env = replaceEnv(testEnv.env, "FAKE_FS_LOG="+fsLog)
	writeExecutable(t, filepath.Join(testEnv.fakeBin, "install"), `#!/bin/sh
set -eu
printf 'install-destination=%s\n' "$4" >> "$FAKE_FS_LOG"
/bin/cp "$3" "$4"
/bin/chmod 755 "$4"
`)
	writeExecutable(t, filepath.Join(testEnv.fakeBin, "mv"), `#!/bin/sh
set -eu
previous=
last=
for arg in "$@"; do
  previous=$last
  last=$arg
done
printf 'mv-source=%s\nmv-destination=%s\n' "$previous" "$last" >> "$FAKE_FS_LOG"
exec /bin/mv "$@"
`)
	prefix := filepath.Join(testEnv.root, "prefix")

	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	log := readFileIfExists(t, fsLog)
	finalPath := filepath.Join(prefix, "amtui")
	if strings.Contains(log, "install-destination="+finalPath+"\n") {
		t.Fatalf("install wrote directly to final destination:\n%s", log)
	}
	if !strings.Contains(log, "install-destination="+filepath.Join(prefix, ".amtui-install.")) {
		t.Fatalf("install did not stage inside the destination directory:\n%s", log)
	}
	if !strings.Contains(log, "mv-destination="+finalPath+"\n") {
		t.Fatalf("staged binary was not atomically moved into place:\n%s", log)
	}
	assertInstalledCommands(t, prefix)
}

func TestInstallScriptSupportsCustomPrefixWithoutPathMutation(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	prefix := filepath.Join(testEnv.root, "custom", "bin")
	output, err := testEnv.run("--prefix", prefix, "--no-path")
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	assertInstalledCommands(t, prefix)
	if _, statErr := os.Stat(filepath.Join(testEnv.home, ".zshrc")); !os.IsNotExist(statErr) {
		t.Fatalf("--no-path created shell config: %v", statErr)
	}
}

func newInstallerTestEnv(t *testing.T, shell, osName string) *installerTestEnv {
	t.Helper()
	root := t.TempDir()
	testEnv := &installerTestEnv{
		root:    root,
		home:    filepath.Join(root, "home"),
		fakeBin: filepath.Join(root, "fake-bin"),
		tempDir: filepath.Join(root, "tmp"),
		goLog:   filepath.Join(root, "go.log"),
	}
	for _, dir := range []string{testEnv.home, testEnv.fakeBin, testEnv.tempDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFakeGo(t, filepath.Join(testEnv.fakeBin, "go"))
	writeExecutable(t, filepath.Join(testEnv.fakeBin, "uname"), `#!/bin/sh
set -eu
printf '%s\n' "${FAKE_UNAME:?}"
`)
	testEnv.env = []string{
		"HOME=" + testEnv.home,
		"SHELL=" + shell,
		"ZDOTDIR=",
		"TMPDIR=" + testEnv.tempDir,
		"PATH=" + testEnv.fakeBin + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"FAKE_UNAME=" + osName,
		"FAKE_GO_LOG=" + testEnv.goLog,
		"LANG=C",
		"LC_ALL=C",
	}
	return testEnv
}

func (testEnv *installerTestEnv) run(args ...string) ([]byte, error) {
	commandArgs := append([]string{"./install.sh"}, args...)
	cmd := exec.Command("sh", commandArgs...)
	cmd.Env = testEnv.env
	return cmd.CombinedOutput()
}

func writeFakeGo(t *testing.T, path string) {
	t.Helper()
	const script = `#!/bin/sh
set -eu
: "${FAKE_GO_LOG:?}"
case "${1-}" in
  version)
    printf 'version\n' >> "$FAKE_GO_LOG"
    if [ "${FAKE_GO_VERSION_FAIL-0}" = 1 ]; then
      printf 'fake go version failed\n' >&2
      exit 9
    fi
    printf 'go version go1.26.0 test/arch\n'
    ;;
  env)
    if [ "${2-}" != GOMODCACHE ]; then
      printf 'unexpected go env query: %s\n' "${2-}" >&2
      exit 2
    fi
    printf 'env GOMODCACHE\n' >> "$FAKE_GO_LOG"
    printf '%s\n' "${FAKE_DEFAULT_GOMODCACHE-}"
    ;;
  build)
    printf 'build\nCGO_ENABLED=%s\nGOCACHE=%s\nGOMODCACHE=%s\n' \
      "${CGO_ENABLED-}" "${GOCACHE-}" "${GOMODCACHE-}" \
      >> "$FAKE_GO_LOG"
    shift
    out=
    while [ "$#" -gt 0 ]; do
      if [ "$1" = "-o" ]; then
        out=$2
        shift 2
      else
        shift
      fi
    done
    test -n "$out"
    if [ "${FAKE_GO_READONLY_CACHE-0}" = 1 ]; then
      test -n "${GOMODCACHE-}"
      mkdir -p "$GOMODCACHE/locked"
      printf 'readonly module data\n' > "$GOMODCACHE/locked/module"
      chmod 400 "$GOMODCACHE/locked/module"
      chmod 500 "$GOMODCACHE/locked" "$GOMODCACHE"
    fi
    printf '#!/bin/sh\nexit 0\n' > "$out"
    chmod 755 "$out"
    ;;
  *)
    printf 'unexpected go command: %s\n' "$*" >&2
    exit 2
    ;;
esac
`
	writeExecutable(t, path, script)
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
}

func assertInstalledCommands(t *testing.T, installDir string) {
	t.Helper()
	mainBinary := filepath.Join(installDir, "amtui")
	info, err := os.Stat(mainBinary)
	if err != nil {
		t.Fatalf("installed binary: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("installed binary mode = %v, want executable", info.Mode())
	}
	entries, err := os.ReadDir(installDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "amtui" {
			t.Fatalf("installer created %s besides amtui", entry.Name())
		}
	}
}

func assertManagedBlock(t *testing.T, path string, contents []byte) {
	t.Helper()
	text := string(contents)
	if count := strings.Count(text, startMarker); count != 1 {
		t.Fatalf("%s start marker count = %d, want 1\n%s", path, count, text)
	}
	if count := strings.Count(text, endMarker); count != 1 {
		t.Fatalf("%s end marker count = %d, want 1\n%s", path, count, text)
	}
}

func sourcePOSIXConfigs(t *testing.T, env []string, paths ...string) string {
	t.Helper()
	var script strings.Builder
	script.WriteString("PATH=/usr/bin:/bin\n")
	for _, path := range paths {
		script.WriteString(". ")
		script.WriteString(shellQuote(path))
		script.WriteByte('\n')
	}
	script.WriteString(`printf '__AMTUI_PATH__%s\n' "$PATH"`)
	cmd := exec.Command("sh", "-c", script.String())
	cmd.Env = replaceEnv(env, "PATH=/usr/bin:/bin")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sourcing shell configs failed: %v\n%s\nscript:\n%s", err, output, script.String())
	}
	return markedValue(t, string(output), "__AMTUI_PATH__")
}

func sourceInstruction(t *testing.T, output string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, ". ") {
			return trimmed
		}
	}
	t.Fatalf("installer output has no source instruction:\n%s", output)
	return ""
}

func markedValue(t *testing.T, output, marker string) string {
	t.Helper()
	index := strings.LastIndex(output, marker)
	if index < 0 {
		t.Fatalf("output lacks marker %q:\n%s", marker, output)
	}
	value := output[index+len(marker):]
	if newline := strings.IndexByte(value, '\n'); newline >= 0 {
		value = value[:newline]
	}
	return value
}

func pathEntryCount(pathValue, entry string) int {
	count := 0
	for _, candidate := range strings.Split(pathValue, ":") {
		if candidate == entry {
			count++
		}
	}
	return count
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func replaceEnv(env []string, replacements ...string) []string {
	keys := make(map[string]struct{}, len(replacements))
	for _, replacement := range replacements {
		key, _, _ := strings.Cut(replacement, "=")
		keys[key] = struct{}{}
	}
	result := make([]string, 0, len(env)+len(replacements))
	for _, variable := range env {
		key, _, _ := strings.Cut(variable, "=")
		if _, replaced := keys[key]; !replaced {
			result = append(result, variable)
		}
	}
	return append(result, replacements...)
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func readFileIfExists(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func logValue(log, key string) string {
	prefix := key + "="
	for _, line := range strings.Split(log, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}

// Chrome is asked for in the machine's own architecture.
func TestInstallScriptDownloadsChromeForThisArchitecture(t *testing.T) {
	script := string(mustReadFile(t, "install.sh"))
	start := strings.Index(script, "install_chrome_linux() {")
	end := strings.Index(script, "ensure_browser() {")
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			stubs := `BUILD_DIR=` + shellQuote(t.TempDir()) + `
confirm() { return 0; }
die() { exit 1; }
dpkg() { echo ` + arch + `; }
curl() { echo "$4"; exit 0; }
`
			// apt-get is a file: dash, Ubuntu's sh, takes no "-" in a function name.
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "apt-get"), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", "-c", stubs+script[start:end]+"install_chrome_linux")
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			want := "https://dl.google.com/linux/direct/google-chrome-stable_current_" + arch + ".deb"
			if err != nil || strings.TrimSpace(string(out)) != want {
				t.Errorf("asked for %q (%v), want %s", out, err, want)
			}
		})
	}
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func (testEnv *installerTestEnv) mustRun(t *testing.T, args ...string) string {
	t.Helper()
	output, err := testEnv.run(args...)
	if err != nil {
		t.Fatalf("install.sh %v failed: %v\n%s", args, err, output)
	}
	return string(output)
}

func TestInstallScriptKeepsShellConfigModeAndBlankLines(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	configPath := filepath.Join(testEnv.home, ".zshrc")
	if err := os.WriteFile(configPath, []byte("# mine\n\nexport A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(configPath, 0o640); err != nil {
		t.Fatal(err)
	}
	testEnv.mustRun(t)
	first := string(mustReadFile(t, configPath))
	testEnv.mustRun(t)
	testEnv.mustRun(t)
	if got := string(mustReadFile(t, configPath)); got != first {
		t.Errorf("reruns changed the config:\nfirst: %q\n  now: %q", first, got)
	}
	if !strings.HasPrefix(first, "# mine\n\nexport A=1\n\n"+startMarker) {
		t.Errorf("unexpected layout: %q", first)
	}
	if got := modeOf(t, configPath); got != 0o640 {
		t.Errorf("mode %o, want 640", got)
	}
	testEnv.mustRun(t, "--uninstall")
	if got := string(mustReadFile(t, configPath)); got != "# mine\n\nexport A=1\n" {
		t.Errorf("uninstall left %q", got)
	}
	if got := modeOf(t, configPath); got != 0o640 {
		t.Errorf("mode after uninstall %o, want 640", got)
	}
}

// Blank lines piled up by the old installer go away.
func TestInstallScriptDropsBlankLinesBeforeItsBlock(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	configPath := filepath.Join(testEnv.home, ".zshrc")
	old := "# mine\n\n\n\n" + startMarker + "\nold\n" + endMarker + "\n"
	if err := os.WriteFile(configPath, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	testEnv.mustRun(t)
	if got := string(mustReadFile(t, configPath)); !strings.HasPrefix(got, "# mine\n\n"+startMarker) {
		t.Errorf("got %q", got)
	}
}

func TestInstallScriptResolvesRelativePrefixFromTheCallersDirectory(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
	script, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(testEnv.root, "cwd")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--prefix", "./tools"}, {"--uninstall", "--prefix", "tools"}} {
		cmd := exec.Command("sh", append([]string{script}, args...)...)
		cmd.Dir, cmd.Env = cwd, testEnv.env
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("install.sh %v: %v\n%s", args, err, output)
		}
		installed := filepath.Join(cwd, "tools", "amtui")
		_, statErr := os.Stat(installed)
		if args[0] == "--uninstall" {
			if !os.IsNotExist(statErr) {
				t.Fatalf("uninstall left %s\n%s", installed, output)
			}
			continue
		}
		if statErr != nil {
			t.Fatalf("not installed beside the caller: %v\n%s", statErr, output)
		}
		sourced := sourcePOSIXConfigs(t, testEnv.env, filepath.Join(testEnv.home, ".zshrc"))
		if pathEntryCount(sourced, filepath.Join(cwd, "tools")) != 1 {
			t.Fatalf("PATH lacks the absolute prefix: %s", sourced)
		}
	}
}

// runWithBrowsers hides the machine's own browsers and terminal.
func (testEnv *installerTestEnv) runWithBrowsers(t *testing.T, browsers []string, extra ...string) string {
	t.Helper()
	tools := filepath.Join(testEnv.root, "tools-only")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sh", "dirname", "awk", "sed", "readlink", "mktemp", "mkdir", "mv", "rm", "chmod", "install", "cp", "stat", "grep"} {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(tools, name)); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	for _, name := range browsers {
		writeExecutable(t, filepath.Join(testEnv.fakeBin, name), "#!/bin/sh\n")
	}
	cmd := exec.Command("sh", "./install.sh", "--prefix", filepath.Join(testEnv.root, "prefix"), "--no-path")
	cmd.Env = append(replaceEnv(testEnv.env, "PATH="+testEnv.fakeBin+":"+tools), extra...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, output)
	}
	return string(output)
}

func TestInstallScriptBrowserMessages(t *testing.T) {
	for _, tt := range []struct {
		name              string
		browsers          []string
		chrome            bool
		required, widvine bool
	}{
		{name: "none", required: true},
		{name: "chrome", browsers: []string{"google-chrome-stable"}},
		{name: "both", browsers: []string{"chromium", "google-chrome"}},
		{name: "chromium only", browsers: []string{"chromium"}, widvine: true},
		{name: "AMTUI_CHROME", chrome: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
			var extra []string
			if tt.chrome {
				own := filepath.Join(testEnv.root, "my browser")
				writeExecutable(t, own, "#!/bin/sh\n")
				extra = []string{"AMTUI_CHROME=" + own}
			}
			out := testEnv.runWithBrowsers(t, tt.browsers, extra...)
			if got := strings.Contains(out, "is required"); got != tt.required {
				t.Errorf("browser asked for = %v\n%s", got, out)
			}
			if got := strings.Contains(out, "only Chromium"); got != tt.widvine {
				t.Errorf("Widevine warning = %v\n%s", got, out)
			}
		})
	}
}

func TestInstallScriptUninstall(t *testing.T) {
	testEnv := newInstallerTestEnv(t, "/bin/bash", "Linux")
	testEnv.mustRun(t)
	kept := filepath.Join(testEnv.home, ".config", "amtui", "config.toml")
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(testEnv.fakeBin, "go")); err != nil {
		t.Fatal(err)
	}
	// from another shell than the one that installed it
	testEnv.env = replaceEnv(testEnv.env, "SHELL=/usr/bin/fish")
	binary := filepath.Join(testEnv.home, ".local", "bin", "amtui")
	for run := range 2 {
		out := testEnv.mustRun(t, "--uninstall")
		if _, err := os.Stat(binary); !os.IsNotExist(err) {
			t.Fatalf("run %d: binary left: %v\n%s", run, err, out)
		}
		for _, name := range []string{".bashrc", ".bash_profile"} {
			if got := string(mustReadFile(t, filepath.Join(testEnv.home, name))); strings.Contains(got, "amtui") {
				t.Errorf("run %d: %s still has %q", run, name, got)
			}
		}
		if !strings.Contains(out, filepath.Dir(kept)) {
			t.Errorf("run %d does not say what was kept:\n%s", run, out)
		}
	}
	if got := string(mustReadFile(t, kept)); got != "keep" {
		t.Errorf("config changed: %q", got)
	}
}

func TestInstallScriptUninstallIsCareful(t *testing.T) {
	t.Run("no-path leaves the shell config", func(t *testing.T) {
		testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
		testEnv.mustRun(t)
		configPath := filepath.Join(testEnv.home, ".zshrc")
		before := mustReadFile(t, configPath)
		testEnv.mustRun(t, "--uninstall", "--no-path")
		if !bytes.Equal(before, mustReadFile(t, configPath)) {
			t.Error("config changed")
		}
	})
	t.Run("malformed block changes nothing", func(t *testing.T) {
		testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
		testEnv.mustRun(t)
		if err := os.WriteFile(filepath.Join(testEnv.home, ".profile"), []byte(startMarker+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := testEnv.run("--uninstall"); err == nil {
			t.Fatalf("accepted:\n%s", out)
		}
		assertInstalledCommands(t, filepath.Join(testEnv.home, ".local", "bin"))
		assertManagedBlock(t, ".zshrc", mustReadFile(t, filepath.Join(testEnv.home, ".zshrc")))
	})
	t.Run("symlinked command is left", func(t *testing.T) {
		testEnv := newInstallerTestEnv(t, "/bin/zsh", "Linux")
		prefix := filepath.Join(testEnv.root, "prefix")
		if err := os.MkdirAll(prefix, 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(prefix, "amtui")
		if err := os.Symlink(testEnv.goLog, link); err != nil {
			t.Fatal(err)
		}
		if out, err := testEnv.run("--uninstall", "--prefix", prefix); err == nil {
			t.Fatalf("accepted:\n%s", out)
		}
		if _, err := os.Readlink(link); err != nil {
			t.Errorf("link gone: %v", err)
		}
	})
}
