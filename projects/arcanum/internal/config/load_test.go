package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// LoadFrom tests
// ---------------------------------------------------------------------------

func TestLoadFrom_ValidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	yaml := `repos:
  - /home/user/repo1
  - /home/user/repo2
scan_roots:
  - /home/user/projects
pinned_repos:
  - /home/user/repo1
server_port: 9999
`
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}

	if !sliceEqual(cfg.RepoPaths(), []string{"/home/user/repo1", "/home/user/repo2"}) {
		t.Errorf("repos = %v", cfg.RepoPaths())
	}
	if !sliceEqual(cfg.ScanRoots, []string{"/home/user/projects"}) {
		t.Errorf("scan_roots = %v", cfg.ScanRoots)
	}
	if !sliceEqual(cfg.PinnedRepos, []string{"/home/user/repo1"}) {
		t.Errorf("pinned_repos = %v", cfg.PinnedRepos)
	}
	if cfg.ServerPort != 9999 {
		t.Errorf("server_port = %d, want 9999", cfg.ServerPort)
	}
}

func TestLoadFrom_MissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "does_not_exist.yaml")

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("expected no error for missing file, got: %v", err)
	}
	if cfg.ServerPort != 8420 {
		t.Errorf("server_port = %d, want default 8420", cfg.ServerPort)
	}
	if len(cfg.Repos) != 0 || len(cfg.ScanRoots) != 0 || len(cfg.PinnedRepos) != 0 {
		t.Errorf("expected empty slices, got repos=%v scan_roots=%v pinned=%v",
			cfg.Repos, cfg.ScanRoots, cfg.PinnedRepos)
	}
}

func TestLoadFrom_MalformedYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")

	if err := os.WriteFile(path, []byte("{{{{not yaml at all::::"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFrom(path)
	if err == nil {
		t.Fatal("expected error for malformed YAML, got nil")
	}
}

func TestLoadFrom_ZeroPort(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	yaml := "server_port: 0\nrepos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg.ServerPort != 8420 {
		t.Errorf("server_port = %d, want default 8420 when 0 is specified", cfg.ServerPort)
	}
}

// ---------------------------------------------------------------------------
// SaveTo tests
// ---------------------------------------------------------------------------

func TestSaveTo_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rt.yaml")

	original := &Config{
		Repos:       []RepoEntry{{Path: "/x/repo1"}, {Path: "/x/repo2"}},
		ScanRoots:   []string{"/x/projects"},
		PinnedRepos: []string{"/x/repo1"},
		ServerPort:  7777,
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if !sliceEqual(loaded.RepoPaths(), original.RepoPaths()) {
		t.Errorf("repos mismatch: got %v, want %v", loaded.RepoPaths(), original.RepoPaths())
	}
	if !sliceEqual(loaded.ScanRoots, original.ScanRoots) {
		t.Errorf("scan_roots mismatch: got %v, want %v", loaded.ScanRoots, original.ScanRoots)
	}
	if !sliceEqual(loaded.PinnedRepos, original.PinnedRepos) {
		t.Errorf("pinned_repos mismatch: got %v, want %v", loaded.PinnedRepos, original.PinnedRepos)
	}
	if loaded.ServerPort != original.ServerPort {
		t.Errorf("server_port = %d, want %d", loaded.ServerPort, original.ServerPort)
	}
}

func TestSaveTo_CreatesParentDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "c", "config.yaml")

	cfg := &Config{ServerPort: 8420}
	if err := SaveTo(cfg, path); err != nil {
		t.Fatalf("SaveTo should create parent dirs: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file should exist after SaveTo: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Unknown config key tests
// ---------------------------------------------------------------------------

// TestLoadFrom_IgnoresUnknownKeys verifies that a config holding a key this
// version does not know still loads, and that saving does not re-emit it.
func TestLoadFrom_IgnoresUnknownKeys(t *testing.T) {
	const knownKey = "pr_layout: b\n"
	tests := []struct {
		name, input, unknown string
	}{
		{"unknown section", "legacy_section:\n  poll_interval: 30\n", "legacy_section"},
		{"removed tls.auto_trust", "tls:\n  auto_trust: false\n", "auto_trust"},
		{"removed codex.auto_update", "codex:\n  source: example\n  auto_update: true\n", "auto_update"},
		{"removed pr_auto_open_on_click", "pr_auto_open_on_click: true\n", "pr_auto_open_on_click"},
		{"removed deploy_activity_style", "deploy_activity_style: dots\n", "deploy_activity_style"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte(knownKey+tc.input), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if cfg.PRLayout != "b" {
				t.Errorf("pr_layout = %q, want the known key beside the unknown one to load", cfg.PRLayout)
			}

			savePath := filepath.Join(dir, "config-saved.yaml")
			if err := SaveTo(cfg, savePath); err != nil {
				t.Fatalf("SaveTo: %v", err)
			}
			saved, err := os.ReadFile(savePath)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(saved), tc.unknown) {
				t.Errorf("SaveTo emitted the unknown key:\n%s", saved)
			}
		})
	}
}

func TestModTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := ModTime(); !got.IsZero() {
		t.Fatalf("ModTime() = %v for a missing file, want zero", got)
	}
	if err := Save(&Config{}); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	if ModTime().IsZero() {
		t.Error("ModTime() is zero after the config was saved")
	}
}

// The API's types have no null for these lists.
func TestLoadGivesEmptyLists(t *testing.T) {
	tests := []struct{ name, file string }{
		{name: "no file"},
		{name: "a file without the lists", file: "server_port: 9000\n"},
		{name: "explicit null", file: "repos: null\nscan_roots: ~\npinned_repos:\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if tt.file != "" {
				if err := os.WriteFile(path, []byte(tt.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`"repos":[]`, `"scan_roots":[]`, `"pinned_repos":[]`} {
				if !strings.Contains(string(data), want) {
					t.Errorf("config = %s, want %s", data, want)
				}
			}
		})
	}
}
