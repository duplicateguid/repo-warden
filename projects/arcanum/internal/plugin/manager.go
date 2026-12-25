package plugin

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Manager provides thread-safe plugin management used by both CLI and API.
type Manager struct {
	pluginDir string
	plugins   map[string]*DiscoveredPlugin
	mu        sync.RWMutex
	opMu      sync.Mutex // serialises changes to the installed plugins
}

// NewManager creates a Manager for the given plugin directory.
func NewManager(pluginDir string) *Manager {
	m := &Manager{
		pluginDir: pluginDir,
		plugins:   make(map[string]*DiscoveredPlugin),
	}
	_ = m.Refresh()
	return m
}

// Refresh re-scans the plugin directory.
func (m *Manager) Refresh() error {
	plugins, err := Discover(m.pluginDir)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.plugins = make(map[string]*DiscoveredPlugin, len(plugins))
	for _, p := range plugins {
		m.plugins[p.Manifest.Name] = p
	}
	return nil
}

// List returns all discovered plugins sorted by name.
func (m *Manager) List() []*DiscoveredPlugin {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*DiscoveredPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		result = append(result, p)
	}
	slices.SortFunc(result, func(a, b *DiscoveredPlugin) int {
		return strings.Compare(a.Manifest.Name, b.Manifest.Name)
	})
	return result
}

// Get returns a specific plugin by name.
func (m *Manager) Get(name string) (*DiscoveredPlugin, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	p, ok := m.plugins[name]
	if !ok {
		return nil, fmt.Errorf("rune %q not found", name)
	}
	return p, nil
}

// PluginDir returns the path to the plugin directory.
func (m *Manager) PluginDir() string {
	return m.pluginDir
}

// Install installs a plugin and refreshes the list.
func (m *Manager) Install(source string, opts InstallOpts) (*PluginManifest, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	manifest, err := Install(source, m.pluginDir, opts)
	if err != nil {
		return nil, err
	}
	_ = m.Refresh()
	return manifest, nil
}

// Remove removes a plugin and refreshes the list.
func (m *Manager) Remove(name string) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if err := Remove(name, m.pluginDir); err != nil {
		return err
	}
	_ = m.Refresh()
	return nil
}

// SetEnabled toggles a plugin's enabled state and refreshes.
func (m *Manager) SetEnabled(name string, enabled bool) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if err := SetEnabled(m.pluginDir, name, enabled); err != nil {
		return err
	}
	_ = m.Refresh()
	return nil
}

// Update updates a plugin and refreshes the list.
func (m *Manager) Update(name string) (*UpdateResult, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	result, err := Update(name, m.pluginDir)
	if err != nil {
		return nil, err
	}
	_ = m.Refresh()
	return result, nil
}
