package plugin

import (
	"path/filepath"

	"udit.ca/arcanum/internal/codex"
)

// AspectManager provides thread-safe aspect plugin management.
type AspectManager struct {
	*kindManager[DiscoveredAspect, AspectManifest]
}

// NewAspectManager creates a Manager for the given aspect directory.
func NewAspectManager(aspectDir string) *AspectManager {
	return &AspectManager{newKindManager(aspectDir, managerOps[DiscoveredAspect, AspectManifest]{
		noun:       "aspect",
		name:       func(a *DiscoveredAspect) string { return a.Manifest.Name },
		discover:   discoverMarkingCore,
		install:    InstallAspect,
		setEnabled: SetAspectEnabled,
		update:     UpdateAspect,
	})}
}

// discoverMarkingCore is DiscoverAspects, marking the aspects that ship with
// Arcanum.
func discoverMarkingCore(aspectDir string) ([]*DiscoveredAspect, error) {
	aspects, err := DiscoverAspects(aspectDir)
	for _, a := range aspects {
		a.Core = codex.IsCoreAspect(a.Manifest.Name)
	}
	return aspects, err
}

// Reload re-scans the aspect directory once no change is in progress, so that a
// change made by another process is seen.
func (m *AspectManager) Reload() error {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	return m.Refresh()
}

// EnabledOnDisk reports whether the named aspect's manifest says it is enabled,
// reading it now rather than from the last scan. ok is false when the manifest
// cannot be read.
func (m *AspectManager) EnabledOnDisk(name string) (enabled, ok bool) {
	if m.dir == "" {
		return false, false
	}
	manifest, err := ParseAspectManifest(filepath.Join(m.dir, name, AspectManifestFileName))
	if err != nil {
		return false, false
	}
	return manifest.IsEnabled(), true
}

// AspectDir returns the path to the aspect directory.
func (m *AspectManager) AspectDir() string {
	return m.dir
}
