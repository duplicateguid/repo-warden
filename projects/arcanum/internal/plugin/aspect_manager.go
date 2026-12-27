package plugin

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"udit.ca/arcanum/internal/codex"
)

// AspectManager provides thread-safe aspect plugin management.
type AspectManager struct {
	aspectDir string
	aspects   map[string]*DiscoveredAspect
	mu        sync.RWMutex
	opMu      sync.Mutex // serialises changes to the installed plugins
}

// NewAspectManager creates a Manager for the given aspect directory.
func NewAspectManager(aspectDir string) *AspectManager {
	m := &AspectManager{
		aspectDir: aspectDir,
		aspects:   make(map[string]*DiscoveredAspect),
	}
	_ = m.Refresh()
	return m
}

// Refresh re-scans the aspect directory.
func (m *AspectManager) Refresh() error {
	aspects, err := DiscoverAspects(m.aspectDir)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.aspects = make(map[string]*DiscoveredAspect, len(aspects))
	for _, a := range aspects {
		a.Core = codex.IsCoreAspect(a.Manifest.Name)
		m.aspects[a.Manifest.Name] = a
	}
	return nil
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
	if m.aspectDir == "" {
		return false, false
	}
	manifest, err := ParseAspectManifest(filepath.Join(m.aspectDir, name, AspectManifestFileName))
	if err != nil {
		return false, false
	}
	return manifest.IsEnabled(), true
}

// List returns all discovered aspects sorted by name.
func (m *AspectManager) List() []*DiscoveredAspect {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*DiscoveredAspect, 0, len(m.aspects))
	for _, a := range m.aspects {
		result = append(result, a)
	}
	slices.SortFunc(result, func(a, b *DiscoveredAspect) int {
		return strings.Compare(a.Manifest.Name, b.Manifest.Name)
	})
	return result
}

// Get returns a specific aspect by name.
func (m *AspectManager) Get(name string) (*DiscoveredAspect, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	a, ok := m.aspects[name]
	if !ok {
		return nil, fmt.Errorf("aspect %q not found", name)
	}
	return a, nil
}

// AspectDir returns the path to the aspect directory.
func (m *AspectManager) AspectDir() string {
	return m.aspectDir
}

// Install installs an aspect and refreshes the list.
func (m *AspectManager) Install(source string, opts InstallOpts) (*AspectManifest, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	manifest, err := InstallAspect(source, m.aspectDir, opts)
	if err != nil {
		return nil, err
	}
	_ = m.Refresh()
	return manifest, nil
}

// Remove removes an aspect and refreshes the list.
func (m *AspectManager) Remove(name string) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if err := Remove(name, m.aspectDir); err != nil {
		return err
	}
	_ = m.Refresh()
	return nil
}

// SetEnabled toggles an aspect's enabled state and refreshes.
func (m *AspectManager) SetEnabled(name string, enabled bool) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if err := SetAspectEnabled(m.aspectDir, name, enabled); err != nil {
		return err
	}
	_ = m.Refresh()
	return nil
}

// Update updates an aspect and refreshes the list.
func (m *AspectManager) Update(name string) (*UpdateResult, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	result, err := UpdateAspect(name, m.aspectDir)
	if err != nil {
		return nil, err
	}
	_ = m.Refresh()
	return result, nil
}
