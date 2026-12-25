package plugin

import "path/filepath"

// installedPlugin holds the manifest fields that installing and updating need,
// common to runes and aspects.
type installedPlugin struct {
	name    string
	version string
	enabled *bool
	source  *SourceInfo
	hooks   *Hooks
}

func (p *installedPlugin) isEnabled() bool {
	return p.enabled == nil || *p.enabled
}

func (p *installedPlugin) installHook() string {
	if p.hooks == nil {
		return ""
	}
	return p.hooks.Install
}

// updateHook is run after an update. The update replaces the directory, so a
// plugin with no update hook needs its install hook to rebuild it.
func (p *installedPlugin) updateHook() string {
	if p.hooks != nil && p.hooks.Update != "" {
		return p.hooks.Update
	}
	return p.installHook()
}

// pluginKind is what differs between installing a rune and an aspect.
type pluginKind struct {
	manifestFile string
	assetPrefix  string // of this kind's release asset names
	tagPrefix    string // of the release tags of one plugin of this kind
	load         func(dir string) (*installedPlugin, error)
	verify       func(dir string) // warns about problems with an installed plugin
}

var runeKind = pluginKind{
	manifestFile: ManifestFileName,
	assetPrefix:  "arc-rune-",
	tagPrefix:    "runes/",
	load:         loadRuneDir,
	verify:       verifyRune,
}

var aspectKind = pluginKind{
	manifestFile: AspectManifestFileName,
	assetPrefix:  "arc-aspect-",
	tagPrefix:    "aspects/",
	load:         loadAspectDir,
	verify:       verifyAspect,
}

func loadRuneDir(dir string) (*installedPlugin, error) {
	m, err := ParseManifest(filepath.Join(dir, ManifestFileName))
	if err != nil {
		return nil, err
	}
	return &installedPlugin{name: m.Name, version: m.Version, enabled: m.Enabled, source: m.Source, hooks: m.Hooks}, nil
}

func loadAspectDir(dir string) (*installedPlugin, error) {
	m, err := ParseAspectManifest(filepath.Join(dir, AspectManifestFileName))
	if err != nil {
		return nil, err
	}
	// The entrypoint may not exist yet: an install hook can build it.
	if err := checkExistingPathContained(dir, m.externalEntrypoint()); err != nil {
		return nil, err
	}
	return &installedPlugin{name: m.Name, version: m.Version, enabled: m.Enabled, source: m.Source, hooks: m.Hooks}, nil
}

func verifyRune(dir string) {
	m, err := ParseManifest(filepath.Join(dir, ManifestFileName))
	if err == nil {
		_, err = m.ResolveCommand(dir)
	}
	if err != nil {
		logWarnFn("plugin command not found after install", logKeyPlugin, filepath.Base(dir), "err", err)
	}
}

func verifyAspect(dir string) {
	if _, err := discoverAspect(dir); err != nil {
		logWarnFn("aspect cannot be loaded after install", logKeyPlugin, filepath.Base(dir), "err", err)
	}
}
