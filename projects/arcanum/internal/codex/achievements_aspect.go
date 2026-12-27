package codex

// achievementsAspectName is the aspect behind the Achievements surfaces of the
// dashboard.
const achievementsAspectName = "achievements"

// The aspect registers itself from its own file, so that adding an aspect does
// not rewrite the lists in core_aspects.go.
func init() {
	registerBundledAspect(achievementsAspectName)
}

// registerBundledAspect adds a bundled aspect that is neither core nor locked,
// so it can be turned off. Its manifest decides whether it starts enabled.
func registerBundledAspect(name string) {
	bundledAspectNames = append(bundledAspectNames, name)
}
