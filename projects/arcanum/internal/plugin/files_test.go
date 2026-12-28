package plugin

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTarget(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "src"), filepath.Join(t.TempDir(), destName)
	tests := []struct {
		name string
		path string
		want string // empty means refused
	}{
		{name: "the source itself", path: src, want: dst},
		{name: "nested file", path: filepath.Join(src, "a", "b"), want: filepath.Join(dst, "a", "b")},
		{name: "name starting with dots", path: filepath.Join(src, "..a"), want: filepath.Join(dst, "..a")},
		{name: "parent", path: filepath.Dir(src)},
		{name: "sibling sharing the prefix", path: src + "-other"},
		{name: "unrelatable", path: "relative"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := copyTarget(src, dst, tc.path)
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Errorf("copyTarget() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestTarRootEntry(t *testing.T) {
	tests := []struct {
		name  string
		entry tarEntry
		ok    bool
	}{
		{name: "root directory", entry: tarEntry{name: "./", mode: 0o755, typeFlag: tar.TypeDir}, ok: true},
		{name: "file at the root itself", entry: tarEntry{name: ".", body: "x", mode: 0o644}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			writeTarGz(t, path, []tarEntry{tc.entry, {name: "./file", body: "x", mode: 0o644}})
			err := extractTarGz(path, filepath.Join(t.TempDir(), destName))
			if (err == nil) != tc.ok {
				t.Fatalf("extractTarGz() error = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestTarEntryContainment(t *testing.T) {
	const (
		body       = "x"
		parentEvil = "../evil"
	)
	tests := []struct {
		name  string
		entry tarEntry
		want  string // path below the parent of the destination; empty means refused
	}{
		{name: "normal file", entry: tarEntry{name: "plugin/run.sh"}, want: "dest/plugin/run.sh"},
		{name: "inner dot-dot that stays inside", entry: tarEntry{name: "a/../b"}, want: "dest/b"},
		{name: "absolute path lands below the root", entry: tarEntry{name: "/abs/file"}, want: "dest/abs/file"},
		{name: "absolute path with dot-dot", entry: tarEntry{name: "/../evil"}},
		{name: "parent file", entry: tarEntry{name: parentEvil}},
		{name: "nested escape", entry: tarEntry{name: "a/../../evil"}},
		{name: "sibling sharing the root's prefix", entry: tarEntry{name: "../dest-evil/file"}},
		{name: "parent directory", entry: tarEntry{name: parentEvil, typeFlag: tar.TypeDir}},
		{name: "symlink at the root itself", entry: tarEntry{name: ".", typeFlag: tar.TypeSymlink}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			tc.entry.mode = 0o755
			if tc.entry.typeFlag == 0 {
				tc.entry.body = body
			}
			writeTarGz(t, path, []tarEntry{tc.entry})
			parent := t.TempDir()
			err := extractTarGz(path, filepath.Join(parent, destName))
			if tc.want != "" {
				got, readErr := os.ReadFile(filepath.Join(parent, tc.want))
				if err != nil || readErr != nil || string(got) != body {
					t.Fatalf("extractTarGz() error = %v, file = %q, %v", err, got, readErr)
				}
				return
			}
			if err == nil {
				t.Fatal("extractTarGz() accepted an entry outside the root")
			}
			left, readErr := os.ReadDir(parent)
			if readErr != nil || len(left) != 0 {
				t.Errorf("refused entry left %v, %v", left, readErr)
			}
		})
	}
}

func TestTarEntryConflicts(t *testing.T) {
	const taken = "taken"
	file := tarEntry{name: taken, body: "x", mode: 0o644}
	tests := []struct {
		name    string
		entries []tarEntry
	}{
		{name: "parent is a file", entries: []tarEntry{file, {name: taken + "/child", mode: 0o644}}},
		{name: "file over a directory", entries: []tarEntry{{name: taken, mode: 0o755, typeFlag: tar.TypeDir}, file}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			writeTarGz(t, path, tc.entries)
			if err := extractTarGz(path, filepath.Join(t.TempDir(), destName)); err == nil {
				t.Fatal("extractTarGz() ignored the conflict")
			}
		})
	}
}
