package config

import (
	"os"
	"path/filepath"
	"testing"
)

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
