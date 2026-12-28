// Package plugintest holds fixtures for tests that need runes on disk.
//
// It must not import internal/plugin, whose in-package tests import it, and it
// must only be imported from tests.
package plugintest

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// manifestFileMode matches the mode internal/plugin gives rune.yaml files.
const manifestFileMode = 0644

// WriteManifest marshals the manifest m to YAML and writes it to path.
func WriteManifest(path string, m any) error {
	data, err := yaml.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshaling manifest: %w", err)
	}

	if err := os.WriteFile(path, data, manifestFileMode); err != nil {
		return fmt.Errorf("writing manifest %s: %w", path, err)
	}

	_ = os.Chmod(path, manifestFileMode)

	return nil
}
