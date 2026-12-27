package codex

import (
	"path/filepath"
	"testing"
)

func TestAchievementsAspectCanBeTurnedOff(t *testing.T) {
	checks := []struct {
		kind string
		is   func(string) bool
		want bool
	}{
		{"bundled", IsBundledAspect, true},
		{"core", IsCoreAspect, false},
		{"locked", IsLockedAspect, false},
	}
	for _, tt := range checks {
		t.Run(tt.kind, func(t *testing.T) {
			if got := tt.is(achievementsAspectName); got != tt.want {
				t.Errorf("%s %s = %v, want %v", achievementsAspectName, tt.kind, got, tt.want)
			}
		})
	}
}

// The aspect ships enabled, and the user turning it off survives a re-seed.
func TestAchievementsAspectEnabledState(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, achievementsAspectName, aspectManifestFileName)
	seed := func() {
		t.Helper()
		if err := EnsureCoreAspects(dir); err != nil {
			t.Fatalf("EnsureCoreAspects() error: %v", err)
		}
	}

	seed()
	if enabled := readExistingEnabled(manifest); enabled != nil && !*enabled {
		t.Fatal("the aspect must ship enabled")
	}

	if err := patchEnabledField(manifest, false); err != nil {
		t.Fatal(err)
	}
	seed()
	if enabled := readExistingEnabled(manifest); enabled == nil || *enabled {
		t.Errorf("enabled after re-seeding = %v, want an explicit false", enabled)
	}
}

func TestRegisterBundledAspect(t *testing.T) {
	const name = "test-aspect"
	bundled := bundledAspectNames
	t.Cleanup(func() { bundledAspectNames = bundled })

	registerBundledAspect(name)
	if !IsBundledAspect(name) || IsCoreAspect(name) || IsLockedAspect(name) {
		t.Errorf("%s is not just bundled", name)
	}
}
