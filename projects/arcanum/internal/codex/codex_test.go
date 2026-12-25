package codex

import (
	"testing"
	"time"
)

var testYAML = `
version: 1
updated: 2024-12-15T00:00:00Z
runes:
  - name: git-stats
    description: "Contribution statistics across repos"
    author: example-org
    source: example-org/arc-git-stats
    tags: [analytics, git, stats]
  - name: golem
    description: "Golem build system integration"
    author: example-org
    source: duplicateguid/golem
    tags: [build, deploy, ci]
aspects:
  - name: commit-heatmap
    description: "GitHub-style contribution heatmap"
    author: example-org
    source: example-org/arc-commit-heatmap
    type: dashboard-widget
    tags: [analytics, visualization]
`

func TestParseIndex(t *testing.T) {
	idx, err := ParseIndex([]byte(testYAML))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if idx.Version != 1 {
		t.Errorf("version = %d, want 1", idx.Version)
	}
	if len(idx.Runes) != 2 {
		t.Errorf("runes = %d, want 2", len(idx.Runes))
	}
	if len(idx.Aspects) != 1 {
		t.Errorf("aspects = %d, want 1", len(idx.Aspects))
	}
	if idx.Updated.Year() != 2024 {
		t.Errorf("updated year = %d", idx.Updated.Year())
	}
}

func TestSearch(t *testing.T) {
	idx, _ := ParseIndex([]byte(testYAML))

	tests := []struct {
		query string
		want  int
	}{
		{"git", 2},         // git-stats (name), commit-heatmap doesn't match
		{"analytics", 2},   // git-stats (tag), commit-heatmap (tag)
		{"golem", 1},       // golem (name)
		{"build", 1},       // golem (tag)
		{"heatmap", 1},     // commit-heatmap (name)
		{"nonexistent", 0}, // no match
		{"", 3},            // all entries
	}

	for _, tt := range tests {
		results := Search(idx, tt.query)
		if len(results) != tt.want {
			t.Errorf("Search(%q) = %d results, want %d", tt.query, len(results), tt.want)
		}
	}
}

func TestResolve(t *testing.T) {
	idx, _ := ParseIndex([]byte(testYAML))

	entry, err := Resolve(idx, "git-stats")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.Source != "example-org/arc-git-stats" {
		t.Errorf("source = %q", entry.Source)
	}

	entry, err = Resolve(idx, "commit-heatmap")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.Type != "dashboard-widget" {
		t.Errorf("type = %q", entry.Type)
	}

	_, err = Resolve(idx, "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent entry")
	}
}

func TestFetchIndex(t *testing.T) {
	orig := httpGetFn
	httpGetFn = func(_ string) ([]byte, error) {
		return []byte(testYAML), nil
	}
	defer func() { httpGetFn = orig }()

	idx, err := FetchIndex("test/repo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(idx.Runes) != 2 {
		t.Errorf("runes = %d, want 2", len(idx.Runes))
	}
}

func TestAllEntries(t *testing.T) {
	idx := &CodexIndex{
		Runes:    []CodexEntry{{Name: "a"}, {Name: "b"}},
		Aspects:  []CodexEntry{{Name: "c"}},
		Cantrips: []CodexEntry{{Name: "d"}},
	}
	all := AllEntries(idx)
	if len(all) != 4 {
		t.Errorf("all entries = %d, want 4", len(all))
	}
}

func TestLoadIndex(t *testing.T) {
	idx, err := LoadIndex()
	if err != nil {
		t.Fatalf("LoadIndex() error: %v", err)
	}
	if len(idx.Cantrips) == 0 {
		t.Error("expected cantrips in embedded index")
	}
	if len(idx.Runes) == 0 {
		t.Error("expected runes in embedded index")
	}
}

func TestLoadCantripFiles(t *testing.T) {
	defs, err := LoadCantripFiles()
	if err != nil {
		t.Fatalf("LoadCantripFiles() error: %v", err)
	}
	if len(defs) == 0 {
		t.Fatal("expected cantrip definitions from embedded YAML files")
	}

	// Every definition should have at least run and description
	for name, def := range defs {
		if def.Run == "" {
			t.Errorf("cantrip %q has empty run", name)
		}
		if def.Description == "" {
			t.Errorf("cantrip %q has empty description", name)
		}
	}
}

func TestSearchIncludesCantrips(t *testing.T) {
	idx := &CodexIndex{
		Runes:    []CodexEntry{{Name: "my-rune", Description: "a rune", Tags: []string{"build"}}},
		Cantrips: []CodexEntry{{Name: "go-cantrips", Description: "Go tools", Tags: []string{"go", "build"}}},
	}
	results := Search(idx, "build")
	if len(results) != 2 {
		t.Errorf("Search(build) = %d results, want 2", len(results))
	}
}

func TestResolveCantrip(t *testing.T) {
	idx := &CodexIndex{
		Cantrips: []CodexEntry{{Name: "quick-actions", Source: "embedded"}},
	}
	entry, err := Resolve(idx, "quick-actions")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry.Source != "embedded" {
		t.Errorf("source = %q, want embedded", entry.Source)
	}
}

var _ = time.Now // ensure time is used
