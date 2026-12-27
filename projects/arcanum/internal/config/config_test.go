package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func boolPtr(b bool) *bool { return &b }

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

func TestLoadFrom_ZellijReapDefaultsAndDisable(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name         string
		yaml         string
		wantInterval int
		wantMinAge   int
	}{
		{
			name:         "missing keys default on",
			yaml:         "repos:\n  - /a\n",
			wantInterval: DefaultZellijReapIntervalMinutes,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "explicit overrides honored",
			yaml:         "zellij_reap_interval_minutes: 10\nzellij_reap_min_age_minutes: 1\n",
			wantInterval: 10,
			wantMinAge:   1,
		},
		{
			name:         "zero interval disables",
			yaml:         "zellij_reap_interval_minutes: 0\n",
			wantInterval: 0,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "empty interval keeps the default",
			yaml:         "zellij_reap_interval_minutes:\n",
			wantInterval: DefaultZellijReapIntervalMinutes,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
		{
			name:         "negative interval disables",
			yaml:         "zellij_reap_interval_minutes: -1\n",
			wantInterval: -1,
			wantMinAge:   DefaultZellijReapMinAgeMinutes,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".yaml")
			if err := os.WriteFile(path, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom returned error: %v", err)
			}
			if cfg.ZellijReapIntervalMinutes != tc.wantInterval {
				t.Errorf("interval = %d, want %d", cfg.ZellijReapIntervalMinutes, tc.wantInterval)
			}
			if cfg.ZellijReapMinAgeMinutes != tc.wantMinAge {
				t.Errorf("min age = %d, want %d", cfg.ZellijReapMinAgeMinutes, tc.wantMinAge)
			}
		})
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
// AddRepo tests
// ---------------------------------------------------------------------------

func TestAddRepo(t *testing.T) {
	cfg := &Config{}

	// Adding a new absolute repo returns true.
	if !cfg.AddRepo("/abs/repo1") {
		t.Fatal("expected AddRepo to return true for new repo")
	}
	if len(cfg.Repos) != 1 || cfg.Repos[0].Path != "/abs/repo1" {
		t.Fatalf("unexpected repos: %v", cfg.Repos)
	}

	// Adding a duplicate returns false.
	if cfg.AddRepo("/abs/repo1") {
		t.Fatal("expected AddRepo to return false for duplicate")
	}
	if len(cfg.Repos) != 1 {
		t.Fatalf("duplicate should not append: %v", cfg.Repos)
	}

	// Relative path is resolved to absolute.
	if !cfg.AddRepo("relative/repo") {
		t.Fatal("expected AddRepo to return true for relative path")
	}
	last := cfg.Repos[len(cfg.Repos)-1].Path
	if !filepath.IsAbs(last) {
		t.Errorf("expected absolute path, got %q", last)
	}
}

// ---------------------------------------------------------------------------
// AddScanRoot tests
// ---------------------------------------------------------------------------

func TestAddScanRoot(t *testing.T) {
	cfg := &Config{}

	// Adding a new root returns true.
	if !cfg.AddScanRoot("/scan/root1") {
		t.Fatal("expected AddScanRoot to return true for new root")
	}
	if len(cfg.ScanRoots) != 1 || cfg.ScanRoots[0] != "/scan/root1" {
		t.Fatalf("unexpected scan_roots: %v", cfg.ScanRoots)
	}

	// Duplicate returns false.
	if cfg.AddScanRoot("/scan/root1") {
		t.Fatal("expected AddScanRoot to return false for duplicate")
	}

	// Relative path is resolved.
	if !cfg.AddScanRoot("relative/root") {
		t.Fatal("expected true for relative root")
	}
	last := cfg.ScanRoots[len(cfg.ScanRoots)-1]
	if !filepath.IsAbs(last) {
		t.Errorf("expected absolute path, got %q", last)
	}
}

// ---------------------------------------------------------------------------
// FindRepo tests
// ---------------------------------------------------------------------------

func TestFindRepo(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{{Path: "/home/user/projects/alpha"}, {Path: "/opt/repos/beta"}},
	}

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"full path", "/home/user/projects/alpha", "/home/user/projects/alpha"},
		{"basename", "beta", "/opt/repos/beta"},
		{"suffix match", "projects/alpha", "/home/user/projects/alpha"},
		{"not found", "gamma", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cfg.FindRepo(tt.query)
			if got != tt.want {
				t.Errorf("FindRepo(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// defaultConfigPath tests
// ---------------------------------------------------------------------------

func TestDefaultConfigPath(t *testing.T) {
	// With XDG_CONFIG_HOME set.
	t.Run("with XDG_CONFIG_HOME", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", dir)
		got := defaultConfigPath()
		want := filepath.Join(dir, "arcanum", "config.yaml")
		if got != want {
			t.Errorf("defaultConfigPath() = %q, want %q", got, want)
		}
	})

	// Without XDG_CONFIG_HOME — falls back to ~/.config.
	t.Run("without XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		got := defaultConfigPath()
		if !strings.HasSuffix(got, filepath.Join(".config", "arcanum", "config.yaml")) {
			t.Errorf("defaultConfigPath() = %q, expected suffix .config/arcanum/config.yaml", got)
		}
	})
}

// ---------------------------------------------------------------------------
// Existing tests (kept as-is)
// ---------------------------------------------------------------------------

func TestRemoveRepo(t *testing.T) {
	cfg := &Config{Repos: []RepoEntry{{Path: "/a/repo1"}, {Path: "/a/repo2"}, {Path: "/b/repo3"}}}

	if !cfg.RemoveRepo("/a/repo1") {
		t.Fatal("expected RemoveRepo to return true for existing repo")
	}
	if len(cfg.Repos) != 2 || cfg.Repos[0].Path != "/a/repo2" {
		t.Fatalf("unexpected repos after remove: %v", cfg.Repos)
	}

	if cfg.RemoveRepo("/nonexistent") {
		t.Fatal("expected RemoveRepo to return false for nonexistent repo")
	}
}

func TestPruneReposUnder(t *testing.T) {
	tests := []struct {
		name       string
		repos      []string
		scanRoot   string
		foundRepos []string
		wantKept   []string
		wantRemove []string
	}{
		{
			name:       "removes deleted repo under scan root",
			repos:      []string{"/home/git/repo1", "/home/git/repo2", "/home/git/repo3"},
			scanRoot:   "/home/git",
			foundRepos: []string{"/home/git/repo1", "/home/git/repo3"},
			wantKept:   []string{"/home/git/repo1", "/home/git/repo3"},
			wantRemove: []string{"/home/git/repo2"},
		},
		{
			name:       "does not remove repos outside scan root",
			repos:      []string{"/home/git/repo1", "/other/repo2"},
			scanRoot:   "/home/git",
			foundRepos: []string{"/home/git/repo1"},
			wantKept:   []string{"/home/git/repo1", "/other/repo2"},
			wantRemove: nil,
		},
		{
			name:       "no removals when all found",
			repos:      []string{"/home/git/repo1", "/home/git/repo2"},
			scanRoot:   "/home/git",
			foundRepos: []string{"/home/git/repo1", "/home/git/repo2"},
			wantKept:   []string{"/home/git/repo1", "/home/git/repo2"},
			wantRemove: nil,
		},
		{
			name:       "removes all repos under scan root when none found",
			repos:      []string{"/home/git/repo1", "/home/git/repo2"},
			scanRoot:   "/home/git",
			foundRepos: []string{},
			wantKept:   []string{},
			wantRemove: []string{"/home/git/repo1", "/home/git/repo2"},
		},
		{
			name:       "handles nested scan root",
			repos:      []string{"/home/git/a/repo1", "/home/git/b/repo2", "/home/git/repo3"},
			scanRoot:   "/home/git/a",
			foundRepos: []string{},
			wantKept:   []string{"/home/git/b/repo2", "/home/git/repo3"},
			wantRemove: []string{"/home/git/a/repo1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Repos: make([]RepoEntry, len(tt.repos))}
			for i, p := range tt.repos {
				cfg.Repos[i] = RepoEntry{Path: p}
			}

			removed := cfg.PruneReposUnder(tt.scanRoot, tt.foundRepos)

			if !sliceEqual(cfg.RepoPaths(), tt.wantKept) {
				t.Errorf("kept repos = %v, want %v", cfg.RepoPaths(), tt.wantKept)
			}
			if !sliceEqual(removed, tt.wantRemove) {
				t.Errorf("removed = %v, want %v", removed, tt.wantRemove)
			}
		})
	}
}

func TestPruneReposUnder_UsesAbsolutePath(t *testing.T) {
	abs, _ := filepath.Abs("relative")
	cfg := &Config{Repos: []RepoEntry{{Path: filepath.Join(abs, "repo1")}}}

	removed := cfg.PruneReposUnder("relative", []string{})
	if len(removed) != 1 {
		t.Fatalf("expected 1 removed, got %d: %v", len(removed), removed)
	}
}

// ---------------------------------------------------------------------------
// RepoPaths / RepoEcosystems / SetRepoEcosystems tests
// ---------------------------------------------------------------------------

func TestRepoPaths(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1"},
			{Path: "/b/repo2", Ecosystems: []string{"go"}},
		},
	}
	got := cfg.RepoPaths()
	want := []string{"/a/repo1", "/b/repo2"}
	if !sliceEqual(got, want) {
		t.Errorf("RepoPaths() = %v, want %v", got, want)
	}
}

func TestRepoPaths_Empty(t *testing.T) {
	cfg := &Config{}
	got := cfg.RepoPaths()
	if len(got) != 0 {
		t.Errorf("RepoPaths() = %v, want empty", got)
	}
}

func TestRepoEcosystems(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1", Ecosystems: []string{"go", "docker"}},
			{Path: "/b/repo2", Ecosystems: []string{"python"}},
			{Path: "/c/repo3"},
		},
	}

	tests := []struct {
		name string
		path string
		want []string
	}{
		{"found with ecosystems", "/a/repo1", []string{"go", "docker"}},
		{"found single ecosystem", "/b/repo2", []string{"python"}},
		{"found no ecosystems", "/c/repo3", nil},
		{"not found", "/d/repo4", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cfg.RepoEcosystems(tt.path)
			if !sliceEqual(got, tt.want) {
				t.Errorf("RepoEcosystems(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestSetRepoEcosystems(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1"},
			{Path: "/b/repo2", Ecosystems: []string{"go"}},
		},
	}

	// Set ecosystems on a repo that has none.
	if !cfg.SetRepoEcosystems("/a/repo1", []string{"python", "docker"}, nil) {
		t.Fatal("expected true for existing repo")
	}
	if !sliceEqual(cfg.RepoEcosystems("/a/repo1"), []string{"python", "docker"}) {
		t.Errorf("ecosystems = %v", cfg.RepoEcosystems("/a/repo1"))
	}

	// Overwrite existing ecosystems.
	if !cfg.SetRepoEcosystems("/b/repo2", []string{"rust"}, nil) {
		t.Fatal("expected true for existing repo")
	}
	if !sliceEqual(cfg.RepoEcosystems("/b/repo2"), []string{"rust"}) {
		t.Errorf("ecosystems = %v", cfg.RepoEcosystems("/b/repo2"))
	}

	// Non-existent repo returns false.
	if cfg.SetRepoEcosystems("/z/nope", []string{"go"}, nil) {
		t.Fatal("expected false for non-existent repo")
	}
}

func TestRepoEcosystemPaths(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1", EcosystemPaths: map[string][]string{"go": {"go.mod"}}},
			{Path: "/b/repo2"},
		},
	}

	tests := []struct {
		name string
		path string
		want map[string][]string
	}{
		{"found with paths", "/a/repo1", map[string][]string{"go": {"go.mod"}}},
		{"found without paths", "/b/repo2", nil},
		{"not found", "/z/nope", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cfg.RepoEcosystemPaths(tt.path)
			if len(got) != len(tt.want) {
				t.Errorf("RepoEcosystemPaths(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestRepoEcosystemIndex(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1", Ecosystems: []string{"go", "docker"}, EcosystemPaths: map[string][]string{"go": {"go.mod"}}},
			{Path: "/b/repo2", Ecosystems: []string{"python"}},
			{Path: "/c/repo3"},
		},
	}

	index := cfg.RepoEcosystemIndex()
	if len(index) != 3 {
		t.Fatalf("RepoEcosystemIndex() len = %d, want 3", len(index))
	}

	tests := []struct {
		name      string
		path      string
		wantEco   []string
		wantPaths map[string][]string
	}{
		{"tags and paths", "/a/repo1", []string{"go", "docker"}, map[string][]string{"go": {"go.mod"}}},
		{"tags only", "/b/repo2", []string{"python"}, nil},
		{"neither", "/c/repo3", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := index[tt.path]
			if !sliceEqual(got.Ecosystems, tt.wantEco) {
				t.Errorf("Ecosystems = %v, want %v", got.Ecosystems, tt.wantEco)
			}
			if len(got.Paths) != len(tt.wantPaths) {
				t.Errorf("Paths = %v, want %v", got.Paths, tt.wantPaths)
			}
		})
	}

	// Indexed lookups must match the per-path scan helpers.
	for _, r := range cfg.Repos {
		entry := index[r.Path]
		if !sliceEqual(entry.Ecosystems, cfg.RepoEcosystems(r.Path)) {
			t.Errorf("index ecosystems for %q diverge from RepoEcosystems", r.Path)
		}
	}

	// Absent paths yield a zero-value entry, not a panic.
	if missing := index["/z/nope"]; missing.Ecosystems != nil || missing.Paths != nil {
		t.Errorf("missing path returned %+v, want zero value", missing)
	}
}

func TestRepoEcosystemIndex_Empty(t *testing.T) {
	cfg := &Config{}
	if index := cfg.RepoEcosystemIndex(); len(index) != 0 {
		t.Errorf("RepoEcosystemIndex() on empty config = %v, want empty", index)
	}
}

func TestSetRepoEcosystems_WithPaths(t *testing.T) {
	cfg := &Config{
		Repos: []RepoEntry{
			{Path: "/a/repo1"},
		},
	}

	paths := map[string][]string{"go": {"go.mod", "go.sum"}}
	if !cfg.SetRepoEcosystems("/a/repo1", []string{"go"}, paths) {
		t.Fatal("expected true for existing repo")
	}
	got := cfg.RepoEcosystemPaths("/a/repo1")
	if len(got) != 1 || len(got["go"]) != 2 {
		t.Errorf("EcosystemPaths = %v, want %v", got, paths)
	}
}

// ---------------------------------------------------------------------------
// LoadFrom / SaveTo tests for new RepoEntry format
// ---------------------------------------------------------------------------

func TestLoadFrom_NewFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `repos:
  - path: /home/user/repo1
    ecosystems:
      - go
      - docker
  - path: /home/user/repo2
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if !sliceEqual(cfg.RepoPaths(), []string{"/home/user/repo1", "/home/user/repo2"}) {
		t.Errorf("paths = %v", cfg.RepoPaths())
	}
	if !sliceEqual(cfg.RepoEcosystems("/home/user/repo1"), []string{"go", "docker"}) {
		t.Errorf("repo1 ecosystems = %v", cfg.RepoEcosystems("/home/user/repo1"))
	}
	if eco := cfg.RepoEcosystems("/home/user/repo2"); len(eco) != 0 {
		t.Errorf("repo2 ecosystems = %v, want empty", eco)
	}
}

func TestLoadFrom_MixedFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `repos:
  - /home/user/legacy
  - path: /home/user/newstyle
    ecosystems:
      - python
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if !sliceEqual(cfg.RepoPaths(), []string{"/home/user/legacy", "/home/user/newstyle"}) {
		t.Errorf("paths = %v", cfg.RepoPaths())
	}
	if eco := cfg.RepoEcosystems("/home/user/legacy"); len(eco) != 0 {
		t.Errorf("legacy ecosystems = %v, want empty", eco)
	}
	if !sliceEqual(cfg.RepoEcosystems("/home/user/newstyle"), []string{"python"}) {
		t.Errorf("newstyle ecosystems = %v", cfg.RepoEcosystems("/home/user/newstyle"))
	}
}

func TestSaveTo_NewFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eco.yaml")

	original := &Config{
		Repos: []RepoEntry{
			{Path: "/x/repo1", Ecosystems: []string{"go", "docker"}},
			{Path: "/x/repo2"},
		},
		ServerPort: 8420,
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if !sliceEqual(loaded.RepoPaths(), original.RepoPaths()) {
		t.Errorf("paths mismatch: got %v, want %v", loaded.RepoPaths(), original.RepoPaths())
	}
	if !sliceEqual(loaded.RepoEcosystems("/x/repo1"), []string{"go", "docker"}) {
		t.Errorf("repo1 ecosystems = %v", loaded.RepoEcosystems("/x/repo1"))
	}
	if eco := loaded.RepoEcosystems("/x/repo2"); len(eco) != 0 {
		t.Errorf("repo2 ecosystems = %v, want empty", eco)
	}
}

func sliceEqual(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// ClusterPollInterval tests
// ---------------------------------------------------------------------------

func TestLoadFrom_ClusterConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ClusterPollInterval != DefaultClusterPollInterval {
		t.Errorf("ClusterPollInterval = %d, want %d", cfg.ClusterPollInterval, DefaultClusterPollInterval)
	}
}

func TestLoadFrom_ClusterConfigCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "cluster_poll_interval: 60\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ClusterPollInterval != 60 {
		t.Errorf("ClusterPollInterval = %d, want 60", cfg.ClusterPollInterval)
	}
}

func TestLoadFrom_ClusterPollDisabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "cluster_poll_interval: 0\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	// 0 means disabled — should remain 0 (not replaced with default)
	if cfg.ClusterPollInterval != 0 {
		t.Errorf("ClusterPollInterval = %d, want 0 (disabled)", cfg.ClusterPollInterval)
	}
}

func TestSaveTo_ClusterConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cluster.yaml")

	original := &Config{
		ServerPort:          8420,
		ClusterPollInterval: 45,
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.ClusterPollInterval != 45 {
		t.Errorf("ClusterPollInterval = %d, want 45", loaded.ClusterPollInterval)
	}
}

// ---------------------------------------------------------------------------
// Theme config tests
// ---------------------------------------------------------------------------

func TestLoadFrom_ThemeDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Theme != DefaultTheme {
		t.Errorf("Theme = %q, want %q", cfg.Theme, DefaultTheme)
	}
}

func TestLoadFrom_ThemeCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "theme: synthwave\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Theme != "synthwave" {
		t.Errorf("Theme = %q, want synthwave", cfg.Theme)
	}
}

func TestSaveTo_ThemeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.yaml")

	original := &Config{
		ServerPort: 8420,
		Theme:      "neon-arcana",
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.Theme != "neon-arcana" {
		t.Errorf("Theme = %q, want neon-arcana", loaded.Theme)
	}
}

func TestValidThemes(t *testing.T) {
	expected := []string{"tokyo-night", "neon-arcana", "ember-obsidian", "synthwave", "rose-pine", "arcanum", "obligatory-light"}
	if !sliceEqual(ValidThemes, expected) {
		t.Errorf("ValidThemes = %v, want %v", ValidThemes, expected)
	}
}

// ---------------------------------------------------------------------------
// Appearance config tests
// ---------------------------------------------------------------------------

func TestLoadFrom_AppearanceDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("server_port: 8420\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	want := DefaultAppearance()
	if !reflect.DeepEqual(cfg.Appearance, want) {
		t.Errorf("Appearance = %+v, want %+v", cfg.Appearance, want)
	}
}

func TestLoadFrom_AppearanceCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "appearance:\n" +
		"  ui_font: inter\n" +
		"  ui_font_size: 18\n" +
		"  code_font: fira-code\n" +
		"  code_font_size: 14\n" +
		"  terminal_font: cascadia-code\n" +
		"  terminal_font_size: 15\n" +
		"  card_font: interface\n" +
		"  card_font_size: 20\n" +
		"  sidebar_icon_size: large\n" +
		"  workspace_width: extra-wide\n" +
		"  density: compact\n" +
		"  card_style: tarot\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	want := AppearanceConfig{
		UIFont:           "inter",
		UIFontSize:       18,
		CodeFont:         "fira-code",
		CodeFontSize:     14,
		TerminalFont:     "cascadia-code",
		TerminalFontSize: 15,
		CardFont:         "interface",
		CardFontSize:     20,
		SidebarIconSize:  "large",
		WorkspaceWidth:   "extra-wide",
		Density:          "compact",
		Skin:             SkinTarot,
		CardStyle:        "tarot",
		// Not present in the yaml, so the loaded default (true) is retained.
		ShowVersion: boolPtr(true),
	}
	if !reflect.DeepEqual(cfg.Appearance, want) {
		t.Errorf("Appearance = %+v, want %+v", cfg.Appearance, want)
	}
}

func TestSaveTo_AppearanceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "appearance.yaml")

	original := &Config{
		ServerPort: 8420,
		Appearance: AppearanceConfig{
			UIFont:           "system-mono",
			UIFontSize:       20,
			CodeFont:         "hack",
			CodeFontSize:     12,
			TerminalFont:     "fira-code",
			TerminalFontSize: 11,
			CardFont:         "palatino",
			CardFontSize:     16,
			SidebarIconSize:  "medium",
			WorkspaceWidth:   "wide",
			Density:          "compact",
			Skin:             SkinLedger,
			ShowVersion:      boolPtr(false),
		},
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !reflect.DeepEqual(loaded.Appearance, original.Appearance) {
		t.Errorf("Appearance = %+v, want %+v", loaded.Appearance, original.Appearance)
	}
}

func TestAppearanceConfig_Getters(t *testing.T) {
	tests := []struct {
		name             string
		cfg              AppearanceConfig
		wantUIFont       string
		wantUIFontSize   int
		wantCodeFont     string
		wantCodeFontSize int
		wantTermFont     string
		wantTermFontSize int
		wantSidebarIcon  string
		wantWorkspace    string
		wantDensity      string
	}{
		{
			name:             "empty falls back to defaults",
			cfg:              AppearanceConfig{},
			wantUIFont:       DefaultUIFont,
			wantUIFontSize:   DefaultUIFontSize,
			wantCodeFont:     DefaultCodeFont,
			wantCodeFontSize: DefaultCodeFontSize,
			wantTermFont:     DefaultTerminalFont,
			wantTermFontSize: DefaultTerminalFontSize,
			wantSidebarIcon:  DefaultSidebarIconSize,
			wantWorkspace:    DefaultWorkspaceWidth,
			wantDensity:      DefaultDensity,
		},
		{
			name: "explicit values are preserved",
			cfg: AppearanceConfig{
				UIFont:           "inter",
				UIFontSize:       18,
				CodeFont:         "fira-code",
				CodeFontSize:     14,
				TerminalFont:     "cascadia-code",
				TerminalFontSize: 15,
				SidebarIconSize:  "large",
				WorkspaceWidth:   "extra-wide",
				Density:          "compact",
				CardStyle:        "tarot",
			},
			wantUIFont:       "inter",
			wantUIFontSize:   18,
			wantCodeFont:     "fira-code",
			wantCodeFontSize: 14,
			wantTermFont:     "cascadia-code",
			wantTermFontSize: 15,
			wantSidebarIcon:  "large",
			wantWorkspace:    "extra-wide",
			wantDensity:      "compact",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.GetUIFont(); got != tt.wantUIFont {
				t.Errorf("GetUIFont() = %q, want %q", got, tt.wantUIFont)
			}
			if got := tt.cfg.GetUIFontSize(); got != tt.wantUIFontSize {
				t.Errorf("GetUIFontSize() = %d, want %d", got, tt.wantUIFontSize)
			}
			if got := tt.cfg.GetCodeFont(); got != tt.wantCodeFont {
				t.Errorf("GetCodeFont() = %q, want %q", got, tt.wantCodeFont)
			}
			if got := tt.cfg.GetCodeFontSize(); got != tt.wantCodeFontSize {
				t.Errorf("GetCodeFontSize() = %d, want %d", got, tt.wantCodeFontSize)
			}
			if got := tt.cfg.GetTerminalFont(); got != tt.wantTermFont {
				t.Errorf("GetTerminalFont() = %q, want %q", got, tt.wantTermFont)
			}
			if got := tt.cfg.GetTerminalFontSize(); got != tt.wantTermFontSize {
				t.Errorf("GetTerminalFontSize() = %d, want %d", got, tt.wantTermFontSize)
			}
			if got := tt.cfg.GetSidebarIconSize(); got != tt.wantSidebarIcon {
				t.Errorf("GetSidebarIconSize() = %q, want %q", got, tt.wantSidebarIcon)
			}
			if got := tt.cfg.GetWorkspaceWidth(); got != tt.wantWorkspace {
				t.Errorf("GetWorkspaceWidth() = %q, want %q", got, tt.wantWorkspace)
			}
			if got := tt.cfg.GetDensity(); got != tt.wantDensity {
				t.Errorf("GetDensity() = %q, want %q", got, tt.wantDensity)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Security config tests (Tier 3)
// ---------------------------------------------------------------------------

func TestAppearanceConfig_GetShowVersion(t *testing.T) {
	enabled := true
	disabled := false
	tests := []struct {
		name string
		cfg  AppearanceConfig
		want bool
	}{
		{"unset defaults to true", AppearanceConfig{}, true},
		{"explicit true", AppearanceConfig{ShowVersion: &enabled}, true},
		{"explicit false", AppearanceConfig{ShowVersion: &disabled}, false},
		{"default appearance", DefaultAppearance(), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.GetShowVersion(); got != tt.want {
				t.Errorf("GetShowVersion() = %v, want %v", got, tt.want)
			}
		})
	}
}

const (
	// unlistedSkin is well formed but not a skin the server has heard of.
	unlistedSkin = "star-chart-2"
	// malformedSkin is not shaped like a skin id.
	malformedSkin = "Not A Skin"
)

func TestNormalizeSkin(t *testing.T) {
	longestSkin := "a" + strings.Repeat("b", 31)

	tests := []struct {
		name      string
		skin      string
		cardStyle string
		want      string
	}{
		{"neither set", "", "", DefaultSkin},
		{"ledger skin", SkinLedger, "", SkinLedger},
		{"tarot skin", SkinTarot, "", SkinTarot},
		{"skin outranks tarot card style", SkinLedger, SkinTarot, SkinLedger},
		{"skin outranks ledger card style", SkinTarot, SkinLedger, SkinTarot},
		{"tarot card style", "", SkinTarot, SkinTarot},
		{"ledger card style", "", SkinLedger, SkinLedger},
		{"unknown card style was drawn as ledger", "", "bogus", SkinLedger},
		{"unlisted skin is kept", unlistedSkin, "", unlistedSkin},
		{"unlisted skin outranks card style", unlistedSkin, SkinLedger, unlistedSkin},
		{"single letter", "a", "", "a"},
		{"longest id", longestSkin, "", longestSkin},
		{"too long", longestSkin + "c", "", DefaultSkin},
		{"leading digit", "2tarot", "", DefaultSkin},
		{"leading hyphen", "-tarot", "", DefaultSkin},
		{"underscore", "star_chart", "", DefaultSkin},
		{"trailing newline", SkinLedger + "\n", "", DefaultSkin},
		{"upper case", "Ledger", "", DefaultSkin},
		{"malformed skin falls back to default", malformedSkin, "", DefaultSkin},
		{"malformed skin follows card style", malformedSkin, SkinLedger, SkinLedger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeSkin(tt.skin, tt.cardStyle); got != tt.want {
				t.Errorf("NormalizeSkin(%q, %q) = %q, want %q", tt.skin, tt.cardStyle, got, tt.want)
			}
		})
	}
}

func TestAppearanceConfig_ReplacedBy(t *testing.T) {
	stored := AppearanceConfig{Skin: SkinLedger, UIFont: "inter"}
	tests := []struct {
		name string
		next AppearanceConfig
		want AppearanceConfig
	}{
		{
			name: "new skin wins",
			next: AppearanceConfig{Skin: SkinTarot},
			want: AppearanceConfig{Skin: SkinTarot},
		},
		{
			name: "skin outranks a card style sent with it",
			next: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinLedger},
			want: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinLedger},
		},
		{
			name: "card style alone sets the skin",
			next: AppearanceConfig{CardStyle: SkinTarot},
			want: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinTarot},
		},
		{
			name: "neither keeps the stored skin and replaces the rest",
			next: AppearanceConfig{Density: "compact"},
			want: AppearanceConfig{Skin: SkinLedger, Density: "compact"},
		},
		{
			name: "unlisted skin is kept",
			next: AppearanceConfig{Skin: unlistedSkin},
			want: AppearanceConfig{Skin: unlistedSkin},
		},
		{
			name: "malformed skin falls back to default",
			next: AppearanceConfig{Skin: malformedSkin},
			want: AppearanceConfig{Skin: DefaultSkin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stored.ReplacedBy(tt.next); got != tt.want {
				t.Errorf("ReplacedBy(%+v) = %+v, want %+v", tt.next, got, tt.want)
			}
		})
	}
}

func TestLoadFrom_SkinMigration(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantSkin  string
		wantStyle string
	}{
		{"no appearance", "server_port: 8420\n", SkinTarot, ""},
		{"empty appearance", "appearance:\n", SkinTarot, ""},
		{"neither key", "appearance:\n  density: compact\n", SkinTarot, ""},
		{"tarot card style", "appearance:\n  card_style: tarot\n", SkinTarot, SkinTarot},
		{"ledger card style", "appearance:\n  card_style: ledger\n", SkinLedger, SkinLedger},
		{"skin only", "appearance:\n  skin: ledger\n", SkinLedger, ""},
		{"skin outranks card style", "appearance:\n  skin: ledger\n  card_style: tarot\n", SkinLedger, SkinTarot},
		{"unlisted skin", "appearance:\n  skin: " + unlistedSkin + "\n", unlistedSkin, ""},
		{"malformed skin", "appearance:\n  skin: " + malformedSkin + "\n", SkinTarot, ""},
		{"empty skin with tarot card style", "appearance:\n  skin: \"\"\n  card_style: tarot\n", SkinTarot, SkinTarot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if cfg.Appearance.Skin != tt.wantSkin {
				t.Errorf("skin = %q, want %q", cfg.Appearance.Skin, tt.wantSkin)
			}
			if cfg.Appearance.CardStyle != tt.wantStyle {
				t.Errorf("card_style = %q, want %q", cfg.Appearance.CardStyle, tt.wantStyle)
			}

			// The settled skin survives a save and a second load.
			if err := SaveTo(cfg, path); err != nil {
				t.Fatalf("SaveTo: %v", err)
			}
			reloaded, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom after save: %v", err)
			}
			if reloaded.Appearance.Skin != tt.wantSkin {
				t.Errorf("reloaded skin = %q, want %q", reloaded.Appearance.Skin, tt.wantSkin)
			}
		})
	}
}

func TestLoadFrom_MissingFileDefaultsToTarot(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Theme != "arcanum" {
		t.Errorf("Theme = %q, want arcanum", cfg.Theme)
	}
	if cfg.Appearance.Skin != SkinTarot {
		t.Errorf("skin = %q, want %q", cfg.Appearance.Skin, SkinTarot)
	}
	if cfg.Appearance.CardStyle != "" {
		t.Errorf("card_style = %q, want it unset", cfg.Appearance.CardStyle)
	}
}

func TestLoadFrom_ListenAddressDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddress != "127.0.0.1" {
		t.Errorf("ListenAddress = %q, want 127.0.0.1", cfg.ListenAddress)
	}
}

func TestLoadFrom_ListenAddressCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "listen_address: 0.0.0.0\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.ListenAddress != "0.0.0.0" {
		t.Errorf("ListenAddress = %q, want 0.0.0.0", cfg.ListenAddress)
	}
}

func TestLoadFrom_TLSDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "repos:\n  - /a\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should default to true")
	}
	if cfg.TLS.Enabled != nil {
		t.Error("TLS.Enabled should be nil when not set in config")
	}
}

func TestTLSConfig_ResolveEnabled(t *testing.T) {
	enabled := true
	disabled := false

	tests := []struct {
		name    string
		enabled *bool
		isWSL   bool
		want    bool
	}{
		{name: "unset non-WSL defaults to HTTPS", enabled: nil, isWSL: false, want: true},
		{name: "unset on WSL defaults to HTTP", enabled: nil, isWSL: true, want: false},
		{name: "explicit true on WSL stays HTTPS", enabled: &enabled, isWSL: true, want: true},
		{name: "explicit false non-WSL stays HTTP", enabled: &disabled, isWSL: false, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := TLSConfig{Enabled: tc.enabled}
			if got := cfg.ResolveEnabled(tc.isWSL); got != tc.want {
				t.Errorf("ResolveEnabled(%v) = %v, want %v", tc.isWSL, got, tc.want)
			}
		})
	}
}

func TestLoadFrom_TLSCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `tls:
  enabled: true
  cert_file: /path/to/cert.pem
  key_file: /path/to/key.pem
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !cfg.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should be true")
	}
	if cfg.TLS.CertFile != "/path/to/cert.pem" {
		t.Errorf("TLS.CertFile = %q", cfg.TLS.CertFile)
	}
	if cfg.TLS.KeyFile != "/path/to/key.pem" {
		t.Errorf("TLS.KeyFile = %q", cfg.TLS.KeyFile)
	}
}

func TestLoadFrom_AllowedOrigins(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := `allowed_origins:
  - https://example.com
  - https://dev.example.com
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	want := []string{"https://example.com", "https://dev.example.com"}
	if !sliceEqual(cfg.AllowedOrigins, want) {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, want)
	}
}

func TestSaveTo_SecurityConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "security.yaml")

	original := &Config{
		ServerPort:    8420,
		ListenAddress: "0.0.0.0",
		TLS: TLSConfig{
			Enabled:  boolPtr(true),
			CertFile: "/cert.pem",
			KeyFile:  "/key.pem",
		},
		AllowedOrigins: []string{"https://example.com"},
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if loaded.ListenAddress != "0.0.0.0" {
		t.Errorf("ListenAddress = %q, want 0.0.0.0", loaded.ListenAddress)
	}
	if !loaded.TLS.IsEnabled() {
		t.Error("TLS.IsEnabled() should be true")
	}
	if loaded.TLS.CertFile != "/cert.pem" {
		t.Errorf("TLS.CertFile = %q", loaded.TLS.CertFile)
	}
	if !sliceEqual(loaded.AllowedOrigins, []string{"https://example.com"}) {
		t.Errorf("AllowedOrigins = %v", loaded.AllowedOrigins)
	}
}

func TestTLSDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got := TLSDir()
	want := filepath.Join(dir, "arcanum", "tls")
	if got != want {
		t.Errorf("TLSDir() = %q, want %q", got, want)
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

// ---------------------------------------------------------------------------
// PRLayout tests
// ---------------------------------------------------------------------------

func TestLoadFrom_PRLayoutDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("repos:\n  - /a\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom returned error: %v", err)
	}
	if cfg.PRLayout != DefaultPRLayout {
		t.Errorf("pr_layout = %q, want default %q", cfg.PRLayout, DefaultPRLayout)
	}
}

func TestLoadFrom_PRLayoutNormalization(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"valid current", "pr_layout: current\n", "current"},
		{"valid a", "pr_layout: a\n", "a"},
		{"valid b", "pr_layout: b\n", "b"},
		{"valid c", "pr_layout: c\n", "c"},
		{"unknown falls back", "pr_layout: bogus\n", DefaultPRLayout},
		{"empty falls back", "pr_layout: \"\"\n", DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom returned error: %v", err)
			}
			if cfg.PRLayout != tt.want {
				t.Errorf("pr_layout = %q, want %q", cfg.PRLayout, tt.want)
			}
		})
	}
}

func TestNormalizePRLayout(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"current", "current", "current"},
		{"a", "a", "a"},
		{"b", "b", "b"},
		{"c", "c", "c"},
		{"unknown", "xyz", DefaultPRLayout},
		{"empty", "", DefaultPRLayout},
		{"case sensitive", "C", DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizePRLayout(tt.input); got != tt.want {
				t.Errorf("NormalizePRLayout(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestCopilotModel(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want string
	}{
		{name: "unset falls back to the default", cfg: &Config{}, want: DefaultCopilotModel},
		{name: "configured value wins", cfg: &Config{Copilot: CopilotConfig{Model: "claude-opus-5"}}, want: "claude-opus-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.CopilotModel(); got != tt.want {
				t.Errorf("CopilotModel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSaveTo_CopilotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copilot.yaml")
	original := &Config{Copilot: CopilotConfig{Model: "gpt-5.6-sol"}}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	if loaded.Copilot.Model != "gpt-5.6-sol" {
		t.Errorf("copilot.model = %q, want gpt-5.6-sol", loaded.Copilot.Model)
	}
}

func TestLoadFrom_CopilotDefaults(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{name: "missing section falls back to the default model", yaml: "server_port: 9000\n", want: DefaultCopilotModel},
		{name: "empty model falls back to the default model", yaml: "copilot:\n  model: \"\"\n", want: DefaultCopilotModel},
		{name: "explicit model is preserved", yaml: "copilot:\n  model: claude-opus-5\n", want: "claude-opus-5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cfg.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if cfg.Copilot.Model != tt.want {
				t.Errorf("copilot.model = %q, want %q", cfg.Copilot.Model, tt.want)
			}
		})
	}
}

func TestAgentCLIAndClaudeModelGetters(t *testing.T) {
	tests := []struct {
		name      string
		cfg       *Config
		wantCLI   string
		wantModel string
	}{
		{name: "unset falls back to the defaults", cfg: &Config{}, wantCLI: DefaultAgentCLI, wantModel: DefaultClaudeModel},
		{name: "configured values win", cfg: &Config{AgentCLI: "copilot", Claude: ClaudeConfig{Model: "opus"}}, wantCLI: "copilot", wantModel: "opus"},
		{name: "unsupported CLI falls back to the default", cfg: &Config{AgentCLI: "cursor"}, wantCLI: DefaultAgentCLI, wantModel: DefaultClaudeModel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.cfg.GetAgentCLI()); got != tt.wantCLI {
				t.Errorf("GetAgentCLI() = %q, want %q", got, tt.wantCLI)
			}
			if got := tt.cfg.ClaudeModel(); got != tt.wantModel {
				t.Errorf("ClaudeModel() = %q, want %q", got, tt.wantModel)
			}
		})
	}
}

func TestLoadFrom_AgentCLIDefaultsAndRoundTrip(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantCLI   string
		wantModel string
	}{
		{name: "missing keys default to claude", yaml: "server_port: 9000\n", wantCLI: "claude", wantModel: DefaultClaudeModel},
		{name: "copilot is honoured", yaml: "agent_cli: copilot\n", wantCLI: "copilot", wantModel: DefaultClaudeModel},
		{name: "unsupported CLI is normalised", yaml: "agent_cli: cursor\nclaude:\n  model: sonnet\n", wantCLI: "claude", wantModel: "sonnet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom() error: %v", err)
			}
			if cfg.AgentCLI != tt.wantCLI || cfg.Claude.Model != tt.wantModel {
				t.Errorf("agent_cli=%q claude.model=%q, want %q / %q", cfg.AgentCLI, cfg.Claude.Model, tt.wantCLI, tt.wantModel)
			}
			if err := SaveTo(cfg, path); err != nil {
				t.Fatalf("SaveTo() error: %v", err)
			}
			reloaded, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("reload error: %v", err)
			}
			if reloaded.AgentCLI != tt.wantCLI || reloaded.Claude.Model != tt.wantModel {
				t.Errorf("round trip lost agent settings: %q / %q", reloaded.AgentCLI, reloaded.Claude.Model)
			}
		})
	}
}

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"~", home},
		{"~/Git", filepath.Join(home, "Git")},
		{"  /abs/path/ ", "/abs/path"},
		{"/abs/~/kept", "/abs/~/kept"},
	}
	for _, tt := range tests {
		if got := ExpandPath(tt.in); got != tt.want {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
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

func TestAppearanceConfig_LabelSources(t *testing.T) {
	off := false
	unset := AppearanceConfig{}
	if !unset.GetLabelCustom() || !unset.GetLabelAI() || !unset.GetLabelState() {
		t.Error("label sources should default to on when unset")
	}
	set := AppearanceConfig{LabelCustom: &off, LabelAI: &off, LabelState: &off}
	if set.GetLabelCustom() || set.GetLabelAI() || set.GetLabelState() {
		t.Error("label sources switched off should report off")
	}
}

func TestConfig_SetRepoLabel(t *testing.T) {
	const repo = "/repos/arcanum"
	cfg := &Config{}
	if !cfg.RepoLabel(repo).IsEmpty() {
		t.Fatal("an unknown repo should have an empty label")
	}

	cfg.SetRepoLabel(repo, RepoLabel{Custom: "the watcher"})
	before := cfg.RepoLabels
	cfg.SetRepoLabel(repo, RepoLabel{Custom: "the watcher", Suggested: "the builder"})
	if got := cfg.RepoLabel(repo); got.Custom != "the watcher" || got.Suggested != "the builder" {
		t.Errorf("RepoLabel() = %+v", got)
	}
	if before[repo].Suggested != "" {
		t.Error("SetRepoLabel mutated the map an earlier copy still holds")
	}

	cfg.SetRepoLabel(repo, RepoLabel{})
	if cfg.RepoLabels != nil {
		t.Errorf("clearing the last label should drop the map, got %v", cfg.RepoLabels)
	}
}

func TestSaveTo_RepoLabelsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := &Config{}
	cfg.SetRepoLabel("/repos/arcanum", RepoLabel{Custom: "the watcher", Suggested: "the builder"})
	if err := SaveTo(cfg, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.RepoLabel("/repos/arcanum"); got.Custom != "the watcher" || got.Suggested != "the builder" {
		t.Errorf("round-tripped label = %+v", got)
	}
}

func TestAppearanceConfig_CardFont(t *testing.T) {
	unset := AppearanceConfig{}
	if unset.GetCardFont() != DefaultCardFont || unset.GetCardFontSize() != DefaultCardFontSize {
		t.Errorf("unset card font = %q %d", unset.GetCardFont(), unset.GetCardFontSize())
	}
	set := AppearanceConfig{CardFont: "interface", CardFontSize: 22}
	if set.GetCardFont() != "interface" || set.GetCardFontSize() != 22 {
		t.Errorf("set card font = %q %d", set.GetCardFont(), set.GetCardFontSize())
	}
}

func TestAppearanceConfig_GetBackgroundGlyphs(t *testing.T) {
	if got := (AppearanceConfig{}).GetBackgroundGlyphs(); got != DefaultBackgroundGlyphs {
		t.Errorf("unset = %q, want %q", got, DefaultBackgroundGlyphs)
	}
	if got := (AppearanceConfig{BackgroundGlyphs: "arcane"}).GetBackgroundGlyphs(); got != "arcane" {
		t.Errorf("set = %q, want arcane", got)
	}
}
