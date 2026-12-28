package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

func TestUpdaterHelperGaps(t *testing.T) {
	t.Run("auto update nil config defaults true", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		loadConfigFn = func() (*config.Config, error) { return nil, nil }
		got, err := autoUpdateEnabled()
		if err != nil {
			t.Fatalf("autoUpdateEnabled() error = %v", err)
		}
		if !got {
			t.Fatalf("autoUpdateEnabled() = false, want true")
		}
	})

	t.Run("auto update load error", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		loadConfigFn = func() (*config.Config, error) { return nil, errors.New("bad config") }
		if _, err := autoUpdateEnabled(); err == nil {
			t.Fatalf("autoUpdateEnabled() error = nil")
		}
	})

	t.Run("record check mkdir failure", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		mkdirAll = func(string, os.FileMode) error { return errors.New("readonly") }
		writeFile = func(string, []byte, os.FileMode) error {
			t.Fatalf("writeFile should not be called")
			return nil
		}
		recordCheckTime()
	})

	t.Run("record check write failure", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		configDirFn = t.TempDir
		writeFile = func(string, []byte, os.FileMode) error { return errors.New("readonly") }
		recordCheckTime()
	})

	t.Run("gh release field includes stderr", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		runCommand = func(context.Context, time.Duration, string, ...string) ([]byte, error) {
			return []byte("not found\n"), errors.New("exit status 1")
		}
		_, err := ghReleaseField(t.Context(), "repos/o/r/releases/latest", jqTagName)
		if err == nil {
			t.Fatalf("ghReleaseField() error = nil")
		}
		if !strings.Contains(err.Error(), "not found") {
			t.Fatalf("error = %q, want command output", err.Error())
		}
	})

	t.Run("latest and release empty tags", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		runCommand = func(context.Context, time.Duration, string, ...string) ([]byte, error) { return []byte("null\n"), nil }
		if _, err := latestReleaseTag(t.Context()); err == nil {
			t.Fatalf("latestReleaseTag(t.Context()) error = nil")
		}
		if releaseExists(t.Context(), "v9.9.9") == nil {
			t.Fatalf("releaseExists() error = nil")
		}
	})

	t.Run("filesystem helpers", func(t *testing.T) {
		restore := captureUpdaterState()
		defer restore()
		dir := t.TempDir()
		path := filepath.Join(dir, unixBinaryName)
		if err := os.WriteFile(path, []byte("arc"), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		if err := ensureExecutable(path); err != nil {
			t.Fatalf("ensureExecutable() error = %v", err)
		}
	})
}

func TestParseVersionGaps(t *testing.T) {
	tests := []struct {
		name  string
		input string
		ok    bool
	}{
		{name: "bad part count", input: "1.2", ok: false},
		{name: "bad major", input: "x.2.3", ok: false},
		{name: "bad minor", input: "1.x.3", ok: false},
		{name: "bad patch", input: "1.2.x", ok: false},
		{name: "empty prerelease treated as release", input: "1.2.3-", ok: true},
		{name: "uppercase prefix", input: "V1.2.3-alpha", ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := parseVersion(tt.input)
			if ok != tt.ok {
				t.Fatalf("parseVersion(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
		})
	}
}

func TestComparePrereleaseIdentifierGaps(t *testing.T) {
	tests := []struct {
		current string
		latest  string
		want    int
	}{
		{current: "2", latest: "10", want: -1},
		{current: "10", latest: "2", want: 1},
		{current: "alpha", latest: "2", want: 1},
		{current: "beta", latest: "alpha", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.current+"/"+tt.latest, func(t *testing.T) {
			got := comparePrereleaseIdentifier(tt.current, tt.latest)
			if got != tt.want {
				t.Fatalf("comparePrereleaseIdentifier() = %d, want %d", got, tt.want)
			}
		})
	}
}
