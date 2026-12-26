package codex

import (
	"slices"
	"testing"
)

func TestAchievementsAspectIsCore(t *testing.T) {
	checks := map[string]func(string) bool{
		"bundled": IsBundledAspect,
		"core":    IsCoreAspect,
		"locked":  IsLockedAspect,
	}
	for kind, is := range checks {
		t.Run(kind, func(t *testing.T) {
			if !is(achievementsAspectName) {
				t.Errorf("%s is not %s", achievementsAspectName, kind)
			}
		})
	}
	if !slices.Contains(CoreAspectNames(), achievementsAspectName) {
		t.Errorf("CoreAspectNames() = %v, want %s in it", CoreAspectNames(), achievementsAspectName)
	}
}

func TestRegisterCoreAspect(t *testing.T) {
	const name = "test-aspect"
	bundled, core, locked := bundledAspectNames, coreAspectNames, lockedAspectNames
	t.Cleanup(func() { bundledAspectNames, coreAspectNames, lockedAspectNames = bundled, core, locked })

	registerCoreAspect(name)
	if !IsBundledAspect(name) || !IsCoreAspect(name) || !IsLockedAspect(name) {
		t.Errorf("%s is not bundled, core and locked", name)
	}
}
