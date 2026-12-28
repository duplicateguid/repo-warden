package plugintest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const manifestName = "rune.yaml"

var errMarshal = errors.New("cannot marshal")

type fakeManifest struct {
	Name string `yaml:"name"`
}

type failingManifest struct{}

func (failingManifest) MarshalYAML() (any, error) { return nil, errMarshal }

func TestWriteManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), manifestName)
	// An existing file with a narrower mode is overwritten and widened.
	if err := os.WriteFile(path, []byte("stale: true\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := WriteManifest(path, &fakeManifest{Name: "demo"}); err != nil {
		t.Fatalf("WriteManifest() error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "name: demo\n"; got != want {
		t.Errorf("content = %q, want %q", got, want)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != manifestFileMode {
		t.Errorf("mode = %o, want %o", got, manifestFileMode)
	}
}

func TestWriteManifestErrors(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		manifest any
		want     error
	}{
		{"marshal failure", manifestName, failingManifest{}, errMarshal},
		{"missing directory", filepath.Join("missing", manifestName), fakeManifest{}, fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.path)
			if err := WriteManifest(path, tt.manifest); !errors.Is(err, tt.want) {
				t.Errorf("WriteManifest() error = %v, want %v", err, tt.want)
			}
		})
	}
}
