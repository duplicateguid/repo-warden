package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

const (
	testOldContents = "server_port: 1234\n"
	testConfigName  = "config.yaml"
)

func writeOld(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(testOldContents), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func assertContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("contents = %q, %v; want %q", got, err, want)
	}
}

// A write that fails must leave the previous file whole.
func TestSaveTo_FailureKeepsOldFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only directory")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, testConfigName)
	writeOld(t, path, 0o644)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := SaveTo(&Config{ServerPort: 9}, path); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("SaveTo() = %v, want a permission error", err)
	}
	assertContents(t, path, testOldContents)
}

func TestReloadFrom(t *testing.T) {
	tests := []struct {
		name, contents string
		ok             bool
	}{
		{"empty", "", false},
		{"whitespace", " \n\t\n", false},
		{"unparsable", "repos: [", false},
		{"settings", testOldContents, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), testConfigName)
			if err := os.WriteFile(path, []byte(tc.contents), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := ReloadFrom(path)
			if (err == nil) != tc.ok {
				t.Fatalf("ReloadFrom() error = %v, want ok = %v", err, tc.ok)
			}
			if tc.ok && cfg.ServerPort != 1234 {
				t.Errorf("port = %d", cfg.ServerPort)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if _, err := Reload(); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Reload() = %v, want not-exist", err)
		}
	})
}
