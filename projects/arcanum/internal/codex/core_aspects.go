package codex

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"
)

// Names of the core aspects.
const (
	pullRequestsAspectName = "pull-requests"
	// FamiliarsAspectName is the aspect behind the Familiars destination. It
	// ships enabled and can be disabled.
	FamiliarsAspectName = "familiars"
)

// bundledAspectNames lists every aspect embedded in the binary and seeded to
// the aspects directory on startup. Bundled aspects cannot be removed (they
// would simply be re-seeded), but the ones that are not locked can be disabled.
var bundledAspectNames = []string{"clusters", pullRequestsAspectName, FamiliarsAspectName}

// coreAspectNames lists the bundled aspects that provide essential
// functionality and ship enabled. A core aspect can be disabled unless it is
// also locked. The rest of the bundled aspects are optional: the user can turn
// them on and off in the Codex. Each ships enabled unless its embedded manifest
// sets enabled: false.
var coreAspectNames = []string{pullRequestsAspectName, FamiliarsAspectName}

// aspectManifestFileName is the manifest file name for an aspect on disk.
const aspectManifestFileName = "aspect.yaml"

// lockedAspectNames lists core aspects that cannot be disabled.
// These provide essential functionality and are always enabled.
var lockedAspectNames = []string{pullRequestsAspectName}

// CoreAspectNames returns the names of all core aspects that ship with Arcanum.
func CoreAspectNames() []string {
	out := make([]string, len(coreAspectNames))
	copy(out, coreAspectNames)
	return out
}

// IsCoreAspect returns true if the named aspect is a built-in core aspect.
func IsCoreAspect(name string) bool {
	for _, n := range coreAspectNames {
		if n == name {
			return true
		}
	}
	return false
}

// IsBundledAspect returns true if the named aspect ships embedded in the
// binary, whether core or optional.
func IsBundledAspect(name string) bool {
	return slices.Contains(bundledAspectNames, name)
}

// IsLockedAspect returns true if the named aspect is locked (cannot be disabled).
func IsLockedAspect(name string) bool {
	for _, n := range lockedAspectNames {
		if n == name {
			return true
		}
	}
	return false
}

// EnsureCoreAspects copies the embedded files of every bundled aspect (core and
// optional) to the aspects directory. This ensures bundled aspects are always
// discoverable by the AspectManager without requiring manual installation, while
// an enabled state the user chose explicitly is preserved.
func EnsureCoreAspects(aspectsDir string) error {
	for _, name := range bundledAspectNames {
		if err := ensureCoreAspect(aspectsDir, name); err != nil {
			return fmt.Errorf("ensuring bundled aspect %q: %w", name, err)
		}
	}
	return nil
}

func ensureCoreAspect(aspectsDir, name string) error {
	targetDir := filepath.Join(aspectsDir, name)
	embeddedRoot := "registry/aspects/" + name

	// Read the user's existing enabled state before overwriting.
	existingEnabled := readExistingEnabled(filepath.Join(targetDir, aspectManifestFileName))

	err := fs.WalkDir(EmbeddedRegistry, embeddedRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		// Compute the relative path within the aspect and the target on disk.
		rel, relErr := filepath.Rel(embeddedRoot, path)
		if relErr != nil {
			return relErr
		}
		target := filepath.Join(targetDir, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}

		data, readErr := EmbeddedRegistry.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("reading embedded %s: %w", path, readErr)
		}

		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return err
	}

	// Restore the user's enabled state if it was explicitly set.
	if existingEnabled != nil {
		manifestPath := filepath.Join(targetDir, aspectManifestFileName)
		return patchEnabledField(manifestPath, *existingEnabled)
	}
	return nil
}

// readExistingEnabled reads the enabled field from an existing aspect manifest.
// Returns nil if the file doesn't exist or the field is not set.
func readExistingEnabled(path string) *bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m struct {
		Enabled *bool `yaml:"enabled"`
	}
	if yaml.Unmarshal(data, &m) != nil {
		return nil
	}
	return m.Enabled
}

// patchEnabledField updates the enabled field in a manifest file without
// disturbing other content.
func patchEnabledField(path string, enabled bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	enabledLine := []byte("enabled: true")
	if !enabled {
		enabledLine = []byte("enabled: false")
	}

	// Replace existing enabled line if present.
	lines := bytes.Split(data, []byte("\n"))
	found := false
	for i, line := range lines {
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("enabled:")) {
			lines[i] = enabledLine
			found = true
			break
		}
	}
	if !found {
		// Insert after the last top-level field before tabs/hooks.
		lines = append(lines, enabledLine)
	}

	return os.WriteFile(path, bytes.Join(lines, []byte("\n")), 0o644)
}
