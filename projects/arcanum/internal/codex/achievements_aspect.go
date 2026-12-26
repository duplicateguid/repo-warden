package codex

// achievementsAspectName is the aspect behind the Achievements destination.
const achievementsAspectName = "achievements"

// The aspect registers itself from its own file, so that adding an aspect does
// not rewrite the lists in core_aspects.go.
func init() {
	registerCoreAspect(achievementsAspectName)
}

// registerCoreAspect adds a bundled aspect that is essential and cannot be
// disabled.
func registerCoreAspect(name string) {
	bundledAspectNames = append(bundledAspectNames, name)
	coreAspectNames = append(coreAspectNames, name)
	lockedAspectNames = append(lockedAspectNames, name)
}
