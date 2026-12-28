package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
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

// Write puts a file of its own in place: nothing of the old one carries over.
func TestWrite(t *testing.T) {
	const updated = "updated\n"
	tests := []struct {
		name    string
		prepare func(t *testing.T, path string)
	}{
		{"new file", func(*testing.T, string) {}},
		{"existing file with looser permissions", func(t *testing.T, path string) { writeOld(t, path, 0o644) }},
		{"existing read-only file", func(t *testing.T, path string) { writeOld(t, path, 0o400) }},
		{"symlink", func(t *testing.T, path string) {
			target := filepath.Join(t.TempDir(), "real.yaml")
			writeOld(t, target, 0o644)
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { assertContents(t, target, testOldContents) })
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, testConfigName)
			tc.prepare(t, path)

			if err := Write(path, []byte(updated), 0o600); err != nil {
				t.Fatal(err)
			}

			assertContents(t, path, updated)
			assertNoLeftovers(t, dir, 1)
			info, err := os.Lstat(path)
			if err != nil || info.Mode() != 0o600 {
				t.Errorf("mode = %v, %v; want a regular file with 0600", info.Mode(), err)
			}
		})
	}
}

// Writers of one path must each use a temporary file of their own, or one
// renames the other's away.
func TestWrite_Concurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, testConfigName)
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if err := Write(path, []byte(testOldContents), 0o600); err != nil {
				t.Errorf("Write() = %v", err)
			}
		})
	}
	group.Wait()
	assertContents(t, path, testOldContents)
	assertNoLeftovers(t, dir, 1)
}

func TestFailureLeavesNoTemp(t *testing.T) {
	writers := map[string]func(string, []byte, os.FileMode) error{"Write": Write, "Update": Update}
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, testConfigName)
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := write(path, []byte("x"), 0o644); err == nil {
				t.Fatal("renaming a file over a directory succeeded")
			}
			assertNoLeftovers(t, dir, 1)

			if err := write(filepath.Join(dir, "missing", testConfigName), nil, 0o644); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("writing into a missing directory = %v, want not-exist", err)
			}
		})
	}
}

func TestUpdate_StatError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	writeOld(t, file, 0o600)
	if err := Update(filepath.Join(file, testConfigName), nil, 0o600); err == nil {
		t.Error("updating a path below a file succeeded")
	}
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
