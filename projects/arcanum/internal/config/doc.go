// Package config owns config.yaml and arc's directories: the types, defaults,
// loading, saving and paths.
// It must not act on the settings it holds; the packages that use them do.
// Entry points: Load, Reload, Save, ConfigDir.
package config
