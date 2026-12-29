package tsgen

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const regenerate = "run `task generate-types`"

var moduleRoot = filepath.Join("..", "..")

// TestGeneratedFilesAreCurrent fails when a Go type, constant or comment that the
// dashboard's types come from has changed since they were generated, and when a
// generated file was edited by hand.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	if _, err := os.Stat(filepath.Join(moduleRoot, "src")); os.IsNotExist(err) {
		t.Skip("the frontend source is not available in this build environment")
	}
	want, err := Generate(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	got := readFiles(t, filepath.Join(moduleRoot, OutputDir))
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if line, same := firstDifference(got[name], want[name]); !same {
			t.Errorf("%s is out of date from line %d: %s", name, line, regenerate)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is not a generated file: %s", name, regenerate)
		}
	}
}

func readFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("%v: %s", err, regenerate)
	}
	files := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(data)
	}
	return files
}

// firstDifference is the first line at which two texts differ.
func firstDifference(a, b string) (int, bool) {
	linesA, linesB := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range max(len(linesA), len(linesB)) {
		if i >= len(linesA) || i >= len(linesB) || linesA[i] != linesB[i] {
			return i + 1, false
		}
	}
	return 0, true
}

func TestFirstDifference(t *testing.T) {
	tests := []struct {
		name, a, b string
		line       int
		same       bool
	}{
		{"equal", "a\nb", "a\nb", 0, true},
		{"changed", "a\nb", "a\nc", 2, false},
		{"shorter", "a", "a\nb", 2, false},
		{"longer", "a\nb", "a", 2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if line, same := firstDifference(tt.a, tt.b); line != tt.line || same != tt.same {
				t.Errorf("got %d, %v; want %d, %v", line, same, tt.line, tt.same)
			}
		})
	}
}

func TestEveryFileStartsWithTheMarker(t *testing.T) {
	files, err := Generate(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		first, _, _ := strings.Cut(content, "\n")
		if !strings.HasPrefix(first, "// Code generated ") || !strings.HasSuffix(first, " DO NOT EDIT.") {
			t.Errorf("%s starts with %q", name, first)
		}
	}
}

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "generated")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "renamed.ts")
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(moduleRoot, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a file that is no longer generated was left behind (%v)", err)
	}
	want, err := Generate(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFiles(t, dir); !maps.Equal(got, want) {
		t.Error("the files written are not the ones generated")
	}
}

func TestWriteFailures(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(t.TempDir(), t.TempDir()); err == nil {
		t.Error("want an error for a directory without the module")
	}
	if err := Write(moduleRoot, filepath.Join(file, "generated")); err == nil {
		t.Error("want an error for a directory that cannot be made")
	}
}

func TestTargetsOfRefusesATypeListedTwice(t *testing.T) {
	twice := []outputFile{
		{name: "a", types: []entry{{"p.T", "T"}}},
		{name: "b", types: []entry{{"p.T", "U"}}},
	}
	if _, err := generate(newSource(t.TempDir()), twice, nil); err == nil {
		t.Error("want an error")
	}
}
