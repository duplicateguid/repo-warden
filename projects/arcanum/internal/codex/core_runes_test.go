package codex

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsCoreRune(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"golem", true},
		{"unknown", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsCoreRune(tt.name); got != tt.want {
				t.Errorf("IsCoreRune(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestCoreRuneNames(t *testing.T) {
	names := CoreRuneNames()
	if len(names) == 0 {
		t.Fatal("expected at least one core rune")
	}

	found := false
	for _, n := range names {
		if n == "golem" {
			found = true
		}
	}
	if !found {
		t.Error("expected golem in core rune names")
	}

	// Verify returned slice is a copy (mutation-safe).
	names[0] = "mutated"
	if CoreRuneNames()[0] == "mutated" {
		t.Error("CoreRuneNames should return a copy")
	}
}

func TestEnsureCoreRunes_CreatesOnDisk(t *testing.T) {
	dir := t.TempDir()

	seedCoreRunes(t, dir)

	// Verify golem rune was written.
	golemPath := filepath.Join(dir, golemManifest)
	info, err := os.Stat(golemPath)
	if err != nil {
		t.Fatalf("expected manifest at %s: %v", golemPath, err)
	}
	if info.Size() == 0 {
		t.Error("expected rune.yaml to be non-empty")
	}
}

func TestIsLockedRune(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"golem", true},
		{"unknown", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLockedRune(tt.name); got != tt.want {
				t.Errorf("IsLockedRune(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

const (
	golemManifest = "golem/rune.yaml"
	golemWrapper  = "golem/bin/golem"

	bundledVersion     = "0.2.0"
	bundledVersionLine = "version: " + bundledVersion

	userStateManifest = `apiVersion: arcanum.dev/v1
name: golem
version: %s
command: ./bin/gol
enabled: false
source:
  type: local
  local-path: /home/dev/arcanum/plugins/runes/golem
`
	bundledOnlyKey = "command: ./bin/golem"
	userPath       = "local-path: /home/dev/arcanum/plugins/runes/golem"
	userDisabled   = "enabled: false"
)

func TestEnsureCoreRunes_Seeding(t *testing.T) {
	bundled := readEmbeddedRuneFile(t, golemManifest)
	sameVersion := fmt.Sprintf(userStateManifest, bundledVersion)
	newerVersion := fmt.Sprintf(userStateManifest, "v1.0.0-rc1")

	tests := []struct {
		name      string
		installed string // manifest on disk before seeding; empty means none
		unchanged bool   // the installed manifest must survive byte for byte
		contains  []string
		excludes  []string
	}{
		{
			name:     "fresh seed writes the bundled manifest",
			contains: []string{string(bundled)},
		},
		{
			name:      "restart keeps the user state",
			installed: sameVersion,
			unchanged: true,
		},
		{
			name:      "a newer installed version is left alone",
			installed: newerVersion,
			unchanged: true,
		},
		{
			name:      "a newer bundled version refreshes and keeps state and source",
			installed: fmt.Sprintf(userStateManifest, "0.1.0"),
			contains:  []string{bundledVersionLine, bundledOnlyKey, userDisabled, userPath},
		},
		{
			name:      "a refresh without user state takes the bundled source",
			installed: "name: golem\nversion: 0.1.9\n",
			contains:  []string{bundledVersionLine, bundledOnlyKey, "type: local"},
			excludes:  []string{"enabled:"},
		},
		{
			name:      "a manifest that is not YAML is replaced",
			installed: "stale-placeholder",
			contains:  []string{string(bundled)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifestPath := filepath.Join(dir, golemManifest)
			if tt.installed != "" {
				writeTestFile(t, manifestPath, tt.installed)
			}

			// Twice: a second daemon start must not change the outcome.
			seedCoreRunes(t, dir)
			seedCoreRunes(t, dir)

			got := readTestFile(t, manifestPath)
			if tt.unchanged && got != tt.installed {
				t.Errorf("manifest changed:\n%s", got)
			}
			assertContains(t, got, tt.contains, tt.excludes)
			assertExecutable(t, filepath.Join(dir, golemWrapper))
		})
	}
}

func TestEnsureCoreRunes_RestoresMissingFileOnly(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, golemManifest)
	installed := fmt.Sprintf(userStateManifest, bundledVersion)
	writeTestFile(t, manifestPath, installed)

	seedCoreRunes(t, dir)

	if got := readTestFile(t, manifestPath); got != installed {
		t.Errorf("manifest changed:\n%s", got)
	}
	assertExecutable(t, filepath.Join(dir, golemWrapper))
}

func TestEnsureCoreRunes_UnreadableTargets(t *testing.T) {
	for name, blocked := range map[string]string{
		"manifest is a directory": golemManifest,
		"wrapper is a directory":  golemWrapper,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, blocked), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := EnsureCoreRunes(dir); err == nil {
				t.Error("EnsureCoreRunes() error = nil")
			}
		})
	}
}

func TestGolemWrapper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the golem wrapper is a POSIX shell script")
	}
	dir := t.TempDir()
	seedCoreRunes(t, dir)
	withGol := t.TempDir()
	fakeGol := filepath.Join(withGol, "gol")
	writeTestFile(t, fakeGol, "#!/bin/sh\necho \"gol $*\"\n")
	if err := os.Chmod(fakeGol, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		path     string
		wantCode int
		want     string
	}{
		{"runs the gol on PATH", withGol, 0, "gol build images"},
		{"explains when gol is missing", t.TempDir(), 127, "'gol' command was not found on your PATH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(filepath.Join(dir, golemWrapper), "build", "images")
			cmd.Env = []string{"PATH=" + tt.path}
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (%s)", code, tt.wantCode, out)
			}
			assertContains(t, string(out), []string{tt.want}, nil)
		})
	}
}

func seedCoreRunes(t *testing.T, dir string) {
	t.Helper()
	if err := EnsureCoreRunes(dir); err != nil {
		t.Fatalf("EnsureCoreRunes() error: %v", err)
	}
}

func readEmbeddedRuneFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := EmbeddedRegistry.ReadFile(path.Join(embeddedRunesDir, rel))
	if err != nil {
		t.Fatalf("reading embedded %s: %v", rel, err)
	}
	return data
}

func writeTestFile(t *testing.T, target, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, target string) string {
	t.Helper()
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertContains(t *testing.T, got string, contains, excludes []string) {
	t.Helper()
	for _, want := range contains {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range excludes {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}
}

func assertExecutable(t *testing.T, target string) {
	t.Helper()
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat %s: %v", target, err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("%s is not executable: %v", target, info.Mode())
	}
}
