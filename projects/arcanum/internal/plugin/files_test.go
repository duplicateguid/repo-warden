package plugin

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"syscall"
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

func TestExtractTarGz(t *testing.T) {
	tests := []struct {
		name    string
		entries []tarEntry
		wantErr bool
		want    string
	}{
		{name: "extracts regular file", entries: []tarEntry{{name: "plugin/run.sh", body: "echo ok", mode: 0o755}}, want: "plugin/run.sh"},
		{name: "rejects traversal", entries: []tarEntry{{name: "../evil", body: "no", mode: 0o600}}, wantErr: true},
		{name: "ignores unsupported type", entries: []tarEntry{{name: "link", mode: 0o600, typeFlag: tar.TypeSymlink}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tarPath := filepath.Join(dir, "plugin.tgz")
			writeTarGz(t, tarPath, tc.entries)
			dest := filepath.Join(dir, "dest")
			if err := os.MkdirAll(dest, 0o755); err != nil {
				t.Fatal(err)
			}
			err := extractTarGz(tarPath, dest)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want != "" {
				if _, err := os.Stat(filepath.Join(dest, tc.want)); err != nil {
					t.Fatalf("expected extracted file: %v", err)
				}
			}

		})
	}
}

type tarEntry struct {
	name     string
	body     string
	mode     int64
	typeFlag byte
}

func writeTarGz(t *testing.T, path string, entries []tarEntry) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		typeFlag := entry.typeFlag
		if typeFlag == 0 {
			typeFlag = tar.TypeReg
		}
		header := &tar.Header{
			Name:     entry.name,
			Mode:     entry.mode,
			Size:     int64(len(entry.body)),
			Typeflag: typeFlag,
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if entry.body != "" {
			if _, err := io.WriteString(tw, entry.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCopyDir(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "nested.txt"), []byte("world"), 0644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyDir(src, dst); err != nil {
		t.Fatalf("copyDir error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dst, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Errorf("file.txt = %q, want %q", string(data), "hello")
	}

	data, err = os.ReadFile(filepath.Join(dst, "sub", "nested.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "world" {
		t.Errorf("sub/nested.txt = %q, want %q", string(data), "world")
	}
}

func TestInstallerFileHelperEdges(t *testing.T) {
	t.Run("move dir rename error", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, "existing"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if moveDir(src, dst) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("copy file source missing", func(t *testing.T) {
		dir := t.TempDir()
		err := copyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "out"), 0o600)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("copy file destination is directory", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if copyFile(src, dir, 0o600) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("extract tar creates directory", func(t *testing.T) {
		dir := t.TempDir()
		tarPath := filepath.Join(dir, "plugin.tgz")
		writeTarGz(t, tarPath, []tarEntry{{name: "plugin-dir", mode: 0o755, typeFlag: tar.TypeDir}})
		dest := filepath.Join(dir, "dest")
		if err := extractTarGz(tarPath, dest); err != nil {
			t.Fatalf("extractTarGz() error: %v", err)
		}
		if info, err := os.Stat(filepath.Join(dest, "plugin-dir")); err != nil || !info.IsDir() {
			t.Fatalf("expected extracted directory, info=%v err=%v", info, err)
		}
	})
}

func TestCopyDirSkipsSpecialEntries(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, src string)
	}{
		{
			name: "symlink",
			setup: func(t *testing.T, src string) {
				t.Helper()
				target := filepath.Join(src, "target")
				err := os.WriteFile(target, []byte("x"), 0o600)
				if err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(target, filepath.Join(src, "link"))
				if err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "fifo",
			setup: func(t *testing.T, src string) {
				t.Helper()
				err := syscall.Mkfifo(filepath.Join(src, "pipe"), 0o600)
				if err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			dst := filepath.Join(dir, "dst")
			err := os.MkdirAll(src, 0o755)
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(t, src)

			err = copyDir(src, dst)
			if err != nil {
				t.Fatalf("copyDir() error: %v", err)
			}
		})
	}
}
