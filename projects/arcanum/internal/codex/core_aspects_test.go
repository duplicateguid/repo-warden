package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsCoreAspect(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"clusters", false},
		{"pull-requests", true},
		{"familiars", true},
		{"unknown", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsCoreAspect(tt.name); got != tt.want {
				t.Errorf("IsCoreAspect(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestIsLockedAspect(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"clusters", false},
		{"pull-requests", true},
		{"familiars", false},
		{"unknown", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsLockedAspect(tt.name); got != tt.want {
				t.Errorf("IsLockedAspect(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestIsBundledAspect(t *testing.T) {
	for name, want := range map[string]bool{"clusters": true, "pull-requests": true, "familiars": true, "unknown": false, "": false} {
		if got := IsBundledAspect(name); got != want {
			t.Errorf("IsBundledAspect(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestEnsureCoreAspects_OptionalAspectsShipDisabled pins the default for
// optional bundled aspects: seeded, but off until the user enables them — and
// an install that never recorded a choice (clusters used to be locked on, so
// its manifest had no enabled key) picks up the new default on upgrade.
func TestEnsureCoreAspects_OptionalAspectsShipDisabled(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "clusters")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "aspect.yaml"), []byte("name: clusters\ntype: dashboard-widget\nentrypoint: inline\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatalf("EnsureCoreAspects() error: %v", err)
	}

	if enabled := readExistingEnabled(filepath.Join(legacy, "aspect.yaml")); enabled == nil || *enabled {
		t.Errorf("clusters enabled = %v, want an explicit false", enabled)
	}
	if enabled := readExistingEnabled(filepath.Join(dir, "pull-requests", "aspect.yaml")); enabled != nil && !*enabled {
		t.Error("pull-requests must not ship disabled")
	}
}

func TestCoreAspectNames(t *testing.T) {
	names := CoreAspectNames()
	if len(names) == 0 {
		t.Fatal("expected at least one core aspect")
	}

	found := false
	for _, n := range names {
		if n == "pull-requests" {
			found = true
		}
	}
	if !found {
		t.Error("expected pull-requests in core aspect names")
	}

	// Verify returned slice is a copy (mutation-safe).
	names[0] = "mutated"
	if CoreAspectNames()[0] == "mutated" {
		t.Error("CoreAspectNames should return a copy")
	}
}

func TestEnsureCoreAspects_CreatesOnDisk(t *testing.T) {
	dir := t.TempDir()

	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatalf("EnsureCoreAspects() error: %v", err)
	}

	// Verify clusters aspect was written.
	clustersPath := filepath.Join(dir, "clusters", "aspect.yaml")
	if _, err := os.Stat(clustersPath); err != nil {
		t.Errorf("expected manifest at %s: %v", clustersPath, err)
	}

	// Verify pull-requests aspect was written.
	prPath := filepath.Join(dir, "pull-requests", "aspect.yaml")
	if _, err := os.Stat(prPath); err != nil {
		t.Errorf("expected manifest at %s: %v", prPath, err)
	}
}

func TestEnsureCoreAspects_OverwritesExisting(t *testing.T) {
	dir := t.TempDir()

	// Pre-create the aspect directory with stale content.
	aspectDir := filepath.Join(dir, "clusters")
	if err := os.MkdirAll(aspectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	staleContent := []byte("stale-placeholder")
	if err := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), staleContent, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatalf("EnsureCoreAspects() error: %v", err)
	}

	// Core aspects should be overwritten with the embedded version.
	data, err := os.ReadFile(filepath.Join(aspectDir, "aspect.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "stale-placeholder" {
		t.Error("EnsureCoreAspects should overwrite stale core aspect files")
	}
}

func TestEnsureCoreAspects_PreservesEnabledState(t *testing.T) {
	dir := t.TempDir()

	// First run: creates clusters (enabled state from embedded).
	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatalf("EnsureCoreAspects() first run error: %v", err)
	}

	clustersPath := filepath.Join(dir, "clusters", "aspect.yaml")
	data, err := os.ReadFile(clustersPath)
	if err != nil {
		t.Fatalf("reading clusters manifest: %v", err)
	}

	// Simulate user explicitly enabling the aspect.
	var updated string
	if strings.Contains(string(data), "enabled:") {
		// Replace existing enabled line.
		updated = strings.ReplaceAll(string(data), "enabled: false", "enabled: true")
	} else {
		// Append enabled: true at the end.
		updated = string(data) + "enabled: true\n"
	}
	if err := os.WriteFile(clustersPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	// Second run: should preserve user's enabled: true.
	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatalf("EnsureCoreAspects() second run error: %v", err)
	}

	data, err = os.ReadFile(clustersPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "enabled: true") {
		t.Errorf("expected enabled: true to be preserved, got:\n%s", string(data))
	}
}

// writeAspect creates an aspect directory with the given manifest body.
func writeAspect(t *testing.T, root, name, manifest string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "aspect.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Familiars is a core aspect that ships enabled, and a user's choice to disable
// it survives the next seeding.
func TestEnsureCoreAspects_FamiliarsCanStayDisabled(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, FamiliarsAspectName, aspectManifestFileName)
	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatal(err)
	}
	if enabled := readExistingEnabled(manifest); enabled != nil && !*enabled {
		t.Fatal("familiars must ship enabled")
	}
	if err := patchEnabledField(manifest, false); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCoreAspects(dir); err != nil {
		t.Fatal(err)
	}
	if enabled := readExistingEnabled(manifest); enabled == nil || *enabled {
		t.Errorf("familiars enabled = %v, want an explicit false", enabled)
	}
}
