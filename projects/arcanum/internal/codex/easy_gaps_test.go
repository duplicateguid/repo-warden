package codex

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseIndexInvalidYAML(t *testing.T) {
	if _, err := ParseIndex([]byte("version: [")); err == nil {
		t.Fatalf("ParseIndex() error = nil")
	}
}

func TestFetchIndexErrorsAndDefaultSource(t *testing.T) {
	orig := httpGetFn
	defer func() { httpGetFn = orig }()

	var gotURL string
	httpGetFn = func(url string) ([]byte, error) {
		gotURL = url
		return nil, errors.New("offline")
	}
	if _, err := FetchIndex(""); err == nil {
		t.Fatalf("FetchIndex() error = nil")
	}
	if !strings.Contains(gotURL, defaultCodexSource) {
		t.Fatalf("FetchIndex() URL = %q, want default source", gotURL)
	}

	httpGetFn = func(string) ([]byte, error) {
		return []byte("version: ["), nil
	}
	if _, err := FetchIndex("owner/repo"); err == nil {
		t.Fatalf("FetchIndex() parse error = nil")
	}
}

func TestCoreAspectHelpersErrorPaths(t *testing.T) {
	if ensureCoreAspect(t.TempDir(), "missing-aspect") == nil {
		t.Fatalf("ensureCoreAspect() error = nil")
	}

	manifest := filepath.Join(t.TempDir(), "aspect.yaml")
	if err := os.WriteFile(manifest, []byte("name: custom\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := patchEnabledField(manifest, false); err != nil {
		t.Fatalf("patchEnabledField() error = %v", err)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(data), "enabled: false") {
		t.Fatalf("manifest after patch = %q", string(data))
	}

	invalid := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(invalid, []byte("enabled: ["), 0o644); err != nil {
		t.Fatalf("WriteFile() invalid error = %v", err)
	}
	if got := readExistingEnabled(invalid); got != nil {
		t.Fatalf("readExistingEnabled() = %v, want nil", *got)
	}
}

func TestEnsureCoreRuneMissingNameErrors(t *testing.T) {
	if ensureCoreRune(t.TempDir(), "missing-rune") == nil {
		t.Fatalf("ensureCoreRune() error = nil")
	}
}
