package atomicfile

import (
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

func TestUpdate_RemovesTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testConfigName)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Update(path, []byte("x"), 0o644); err == nil {
		t.Fatal("renaming a file over a directory succeeded")
	}
	assertNoLeftovers(t, dir, 1)
}

func TestUpdate_KeepsModeAndLinks(t *testing.T) {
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

			if err := Update(path, []byte(updated), 0o644); err != nil {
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
