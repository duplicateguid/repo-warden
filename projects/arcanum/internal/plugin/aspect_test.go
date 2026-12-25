package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseAspectManifest_Valid(t *testing.T) {
	dir := t.TempDir()
	content := `apiVersion: arcanum.dev/v1
name: commit-heatmap
version: 1.0.0
shortDescription: "GitHub-style contribution heatmap"
author: example-org
type: dashboard-widget
entrypoint: ./dist/widget.js
`
	path := filepath.Join(dir, "aspect.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := ParseAspectManifest(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Name != "commit-heatmap" {
		t.Errorf("name = %q, want %q", m.Name, "commit-heatmap")
	}
	if m.Type != "dashboard-widget" {
		t.Errorf("type = %q, want %q", m.Type, "dashboard-widget")
	}
	if m.Entrypoint != "./dist/widget.js" {
		t.Errorf("entrypoint = %q, want %q", m.Entrypoint, "./dist/widget.js")
	}
}

func TestParseAspectManifest_MissingType(t *testing.T) {
	dir := t.TempDir()
	content := `apiVersion: arcanum.dev/v1
name: test
version: 1.0.0
shortDescription: "test"
entrypoint: ./dist/index.js
`
	path := filepath.Join(dir, "aspect.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := ParseAspectManifest(path)
	if err == nil {
		t.Fatal("expected error for missing type")
	}
}

func TestParseAspectManifest_InvalidType(t *testing.T) {
	dir := t.TempDir()
	content := `apiVersion: arcanum.dev/v1
name: test
version: 1.0.0
shortDescription: "test"
type: invalid-type
entrypoint: ./dist/index.js
`
	path := filepath.Join(dir, "aspect.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := ParseAspectManifest(path)
	if err == nil {
		t.Fatal("expected error for invalid type")
	}
}

func TestParseAspectManifest_FullPageType(t *testing.T) {
	dir := t.TempDir()
	content := `apiVersion: arcanum.dev/v1
name: full-page-aspect
version: 1.0.0
shortDescription: "Full page aspect"
type: full-page
entrypoint: ./dist/index.js
`
	path := filepath.Join(dir, "aspect.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := ParseAspectManifest(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Type != "full-page" {
		t.Errorf("type = %q, want %q", m.Type, "full-page")
	}
}

func TestAspectManifest_IsEnabled(t *testing.T) {
	m := &AspectManifest{}
	if !m.IsEnabled() {
		t.Error("nil enabled should return true")
	}

	f := false
	m.Enabled = &f
	if m.IsEnabled() {
		t.Error("false enabled should return false")
	}

	tr := true
	m.Enabled = &tr
	if !m.IsEnabled() {
		t.Error("true enabled should return true")
	}
}

func TestParseAspectManifest_WithTabs(t *testing.T) {
	dir := t.TempDir()
	content := `apiVersion: arcanum.dev/v1
name: golem-detail
version: 1.0.0
shortDescription: "Golem repo detail pane"
type: detail-pane
entrypoint: ./dist/pane.js
tabs:
  - id: overview
    label: Overview
    icon: info
  - id: terminal
    label: Terminal
    icon: terminal
`
	path := filepath.Join(dir, "aspect.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := ParseAspectManifest(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.Tabs) != 2 {
		t.Fatalf("expected 2 tabs, got %d", len(m.Tabs))
	}
	if m.Tabs[0].ID != "overview" || m.Tabs[0].Label != "Overview" {
		t.Errorf("tab[0] = %+v", m.Tabs[0])
	}
	if m.Tabs[1].Icon != "terminal" {
		t.Errorf("tab[1].icon = %q, want %q", m.Tabs[1].Icon, "terminal")
	}
}

func TestDiscoverAspects_Empty(t *testing.T) {
	dir := t.TempDir()
	aspects, err := DiscoverAspects(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aspects) != 0 {
		t.Errorf("expected 0 aspects, got %d", len(aspects))
	}
}

func TestDiscoverAspects_NonexistentDir(t *testing.T) {
	aspects, err := DiscoverAspects("/nonexistent/dir")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if aspects != nil {
		t.Errorf("expected nil, got %v", aspects)
	}
}

func TestDiscoverAspects_ValidAspect(t *testing.T) {
	dir := t.TempDir()

	// Create a valid aspect
	aspectDir := filepath.Join(dir, "commit-heatmap")
	if err := os.MkdirAll(filepath.Join(aspectDir, "dist"), 0755); err != nil {
		t.Fatal(err)
	}

	manifest := `apiVersion: arcanum.dev/v1
name: commit-heatmap
version: 1.0.0
shortDescription: "Contribution heatmap"
type: dashboard-widget
entrypoint: ./dist/widget.js
`
	if err := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	// Create the entrypoint file
	if err := os.WriteFile(filepath.Join(aspectDir, "dist", "widget.js"), []byte("export default {}"), 0644); err != nil {
		t.Fatal(err)
	}

	aspects, err := DiscoverAspects(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aspects) != 1 {
		t.Fatalf("expected 1 aspect, got %d", len(aspects))
	}
	if aspects[0].Manifest.Name != "commit-heatmap" {
		t.Errorf("name = %q, want %q", aspects[0].Manifest.Name, "commit-heatmap")
	}
}

func TestDiscoverAspects_SkipsInvalid(t *testing.T) {
	dir := t.TempDir()

	// Valid aspect
	validDir := filepath.Join(dir, "valid-aspect")
	os.MkdirAll(filepath.Join(validDir, "dist"), 0755)
	os.WriteFile(filepath.Join(validDir, "aspect.yaml"), []byte(`apiVersion: arcanum.dev/v1
name: valid-aspect
version: 1.0.0
shortDescription: "Valid"
type: dashboard-widget
entrypoint: ./dist/widget.js
`), 0644)
	os.WriteFile(filepath.Join(validDir, "dist", "widget.js"), []byte("//"), 0644)

	// Invalid aspect (no manifest)
	os.MkdirAll(filepath.Join(dir, "bad-aspect"), 0755)

	aspects, err := DiscoverAspects(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aspects) != 1 {
		t.Fatalf("expected 1 aspect (invalid skipped), got %d", len(aspects))
	}
}

func TestDiscoverAspects_NoEntrypoint(t *testing.T) {
	dir := t.TempDir()

	// Create an aspect with no entrypoint.
	aspectDir := filepath.Join(dir, "meta-only")
	if err := os.MkdirAll(aspectDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := `apiVersion: arcanum.dev/v1
name: meta-only
version: 1.0.0
shortDescription: "Metadata only aspect"
type: detail-pane
`
	if err := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	aspects, err := DiscoverAspects(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aspects) != 1 {
		t.Fatalf("expected 1 aspect, got %d", len(aspects))
	}
	if aspects[0].Manifest.Name != "meta-only" {
		t.Errorf("name = %q, want %q", aspects[0].Manifest.Name, "meta-only")
	}
	if aspects[0].EntryFile != "" {
		t.Errorf("EntryFile = %q, want empty", aspects[0].EntryFile)
	}
}

func TestDiscoverAspects_InlineEntrypoint(t *testing.T) {
	dir := t.TempDir()

	// Create an aspect with entrypoint: inline (UI bundled into main app)
	aspectDir := filepath.Join(dir, "clusters")
	if err := os.MkdirAll(aspectDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := `apiVersion: arcanum.dev/v1
name: clusters
version: 0.1.0
shortDescription: "Kubernetes cluster health"
type: dashboard-widget
entrypoint: inline
enabled: false
`
	if err := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	aspects, err := DiscoverAspects(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aspects) != 1 {
		t.Fatalf("expected 1 aspect, got %d", len(aspects))
	}
	if aspects[0].Manifest.Name != "clusters" {
		t.Errorf("name = %q, want %q", aspects[0].Manifest.Name, "clusters")
	}
	if aspects[0].EntryFile != "" {
		t.Errorf("EntryFile = %q, want empty for inline entrypoint", aspects[0].EntryFile)
	}
	if aspects[0].Manifest.IsEnabled() {
		t.Error("expected aspect to be disabled")
	}
}

func TestSetAspectEnabled(t *testing.T) {
	dir := t.TempDir()
	aspectDir := filepath.Join(dir, "test-aspect")
	os.MkdirAll(aspectDir, 0755)

	manifest := `apiVersion: arcanum.dev/v1
name: test-aspect
version: 1.0.0
shortDescription: "Test"
type: dashboard-widget
entrypoint: ./dist/widget.js
`
	os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0644)

	// Disable
	if err := SetAspectEnabled(dir, "test-aspect", false); err != nil {
		t.Fatalf("disable: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(aspectDir, "aspect.yaml"))
	if !contains(string(data), "enabled: false") {
		t.Errorf("expected 'enabled: false' in manifest, got:\n%s", data)
	}

	// Enable
	if err := SetAspectEnabled(dir, "test-aspect", true); err != nil {
		t.Fatalf("enable: %v", err)
	}

	data, _ = os.ReadFile(filepath.Join(aspectDir, "aspect.yaml"))
	if !contains(string(data), "enabled: true") {
		t.Errorf("expected 'enabled: true' in manifest, got:\n%s", data)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && containsImpl(s, substr)
}

func containsImpl(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
