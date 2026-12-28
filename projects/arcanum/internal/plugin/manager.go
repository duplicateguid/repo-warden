package plugin

// Manager provides thread-safe plugin management used by both CLI and API.
type Manager struct {
	*kindManager[DiscoveredPlugin, PluginManifest]
}

// NewManager creates a Manager for the given plugin directory.
func NewManager(pluginDir string) *Manager {
	return &Manager{newKindManager(pluginDir, managerOps[DiscoveredPlugin, PluginManifest]{
		noun:       "rune",
		name:       func(p *DiscoveredPlugin) string { return p.Manifest.Name },
		discover:   Discover,
		install:    Install,
		setEnabled: SetEnabled,
		update:     Update,
	})}
}

// PluginDir returns the path to the plugin directory.
func (m *Manager) PluginDir() string {
	return m.dir
}
