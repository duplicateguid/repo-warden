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

func assertNoLeftovers(t *testing.T, dir string, want int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != want {
		t.Errorf("directory holds %v (%v), want %d entries", entries, err, want)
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

func TestWriteFileAtomic_RemovesTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testConfigName)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("x"), 0o644); err == nil {
		t.Fatal("renaming a file over a directory succeeded")
	}
	assertNoLeftovers(t, dir, 1)
}

func TestWriteFileAtomic_KeepsModeAndLinks(t *testing.T) {
	const updated = "updated\n"
	tests := []struct {
		name     string
		link     func(dir, target string) string
		existing bool
	}{
		{"plain file", nil, true},
		{"absolute symlink", func(_, target string) string { return target }, true},
		{"relative symlink", func(string, string) string { return "real.yaml" }, true},
		{"dangling relative symlink", func(string, string) string { return "real.yaml" }, false},
		{"dangling absolute symlink", func(_, target string) string { return target }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "real.yaml")
			if tc.existing {
				writeOld(t, target, 0o600)
			}
			path, entries := target, 1
			if tc.link != nil {
				path, entries = filepath.Join(dir, testConfigName), 2
				if err := os.Symlink(tc.link(dir, target), path); err != nil {
					t.Fatal(err)
				}
			}

			if err := writeFileAtomic(path, []byte(updated), 0o644); err != nil {
				t.Fatal(err)
			}

			assertContents(t, target, updated)
			assertNoLeftovers(t, dir, entries)
			info, err := os.Lstat(path)
			if err != nil || (info.Mode()&os.ModeSymlink != 0) != (tc.link != nil) {
				t.Errorf("link kept = %v, %v", info.Mode(), err)
			}
			if tc.existing {
				if info, err = os.Stat(target); err != nil || info.Mode().Perm() != 0o600 {
					t.Errorf("mode = %v, %v; want 0600", info.Mode().Perm(), err)
				}
			}
		})
	}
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
