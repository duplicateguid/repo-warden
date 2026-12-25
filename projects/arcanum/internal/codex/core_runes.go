package codex

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// coreRuneNames lists the built-in runes embedded in the binary.
var coreRuneNames = []string{"golem"}

// lockedRuneNames lists core runes that cannot be disabled.
// These provide essential functionality and are always enabled.
var lockedRuneNames = []string{"golem"}

const (
	// embeddedRunesDir is where the bundled runes live in EmbeddedRegistry.
	embeddedRunesDir = "registry/runes"
	// runeManifestFileName is the manifest file name for a rune on disk.
	runeManifestFileName = "rune.yaml"
	// runeBinDir holds a bundled rune's executables. Embedded files carry no
	// mode, so everything directly under it is made executable when seeded.
	runeBinDir = "bin"

	errFmtReadingEmbedded = "reading embedded %s: %w"
)

// preservedRuneKeys are the manifest fields that record user state, so a
// refresh keeps the installed values over the bundled ones.
var preservedRuneKeys = []string{"enabled", "source"}

// CoreRuneNames returns the names of all core runes that ship with Arcanum.
func CoreRuneNames() []string {
	out := make([]string, len(coreRuneNames))
	copy(out, coreRuneNames)
	return out
}

// IsCoreRune returns true if the named rune is a built-in core rune.
func IsCoreRune(name string) bool {
	for _, n := range coreRuneNames {
		if n == name {
			return true
		}
	}
	return false
}

// IsLockedRune returns true if the named rune is locked (cannot be disabled).
func IsLockedRune(name string) bool {
	for _, n := range lockedRuneNames {
		if n == name {
			return true
		}
	}
	return false
}

// EnsureCoreRunes seeds the embedded core runes into the runes directory so the
// RuneManager can discover them without a manual install. Missing files are
// written; existing ones are replaced only when the bundled manifest has a newer
// version, and even then the installed enabled state and source are kept. No
// install hook is run.
func EnsureCoreRunes(runesDir string) error {
	for _, name := range coreRuneNames {
		if err := ensureCoreRune(runesDir, name); err != nil {
			return fmt.Errorf("ensuring core rune %q: %w", name, err)
		}
	}
	return nil
}

func ensureCoreRune(runesDir, name string) error {
	targetDir := filepath.Join(runesDir, name)
	embeddedRoot := path.Join(embeddedRunesDir, name)

	outdated, err := isRuneOutdated(
		filepath.Join(targetDir, runeManifestFileName),
		path.Join(embeddedRoot, runeManifestFileName),
	)
	if err != nil {
		return err
	}

	return fs.WalkDir(EmbeddedRegistry, embeddedRoot, func(source string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		rel, relErr := filepath.Rel(embeddedRoot, source)
		if relErr != nil {
			return relErr
		}
		target := filepath.Join(targetDir, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return seedRuneFile(source, target, outdated)
	})
}

// isRuneOutdated reports whether the installed manifest is older than the
// bundled one. A rune that is not installed yet is not outdated: its files are
// seeded because they are missing. A manifest with no readable version counts as
// older than any bundled version.
func isRuneOutdated(installedPath, embeddedPath string) (bool, error) {
	installed, err := os.ReadFile(installedPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading installed manifest: %w", err)
	}

	bundled, err := EmbeddedRegistry.ReadFile(embeddedPath)
	if err != nil {
		return false, fmt.Errorf(errFmtReadingEmbedded, embeddedPath, err)
	}

	return slices.Compare(manifestVersion(bundled), manifestVersion(installed)) > 0, nil
}

// manifestVersion returns the major, minor and patch numbers of a manifest's
// version field, using zero for any part that is absent or not a number.
func manifestVersion(manifest []byte) []int {
	var m struct {
		Version string `yaml:"version"`
	}
	parts := make([]int, 3)
	if yaml.Unmarshal(manifest, &m) != nil {
		return parts
	}
	core, _, _ := strings.Cut(strings.TrimPrefix(m.Version, "v"), "-")
	for i, part := range strings.SplitN(core, ".", len(parts)) {
		parts[i], _ = strconv.Atoi(part)
	}
	return parts
}

// seedRuneFile writes one embedded rune file to target when it is missing, or
// when the installed rune is outdated.
func seedRuneFile(source, target string, outdated bool) error {
	installed, err := os.ReadFile(target)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return fmt.Errorf("reading %s: %w", target, err)
	}
	if !missing && !outdated {
		return nil
	}

	data, err := EmbeddedRegistry.ReadFile(source)
	if err != nil {
		return fmt.Errorf(errFmtReadingEmbedded, source, err)
	}
	if !missing && path.Base(source) == runeManifestFileName {
		if data, err = keepRuneState(data, installed); err != nil {
			return fmt.Errorf("keeping user state of %s: %w", target, err)
		}
	}

	mode := os.FileMode(0o644)
	if path.Base(path.Dir(source)) == runeBinDir {
		mode = 0o755
	}
	if err := os.WriteFile(target, data, mode); err != nil {
		return err
	}
	// WriteFile leaves the mode of an existing file alone.
	return os.Chmod(target, mode)
}

// keepRuneState returns the bundled manifest with the preservedRuneKeys of the
// installed one copied over it. An installed manifest that is not a YAML mapping
// holds no state worth keeping.
func keepRuneState(bundled, installed []byte) ([]byte, error) {
	var state map[string]yaml.Node
	if yaml.Unmarshal(installed, &state) != nil {
		return bundled, nil
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(bundled, &doc); err != nil {
		return nil, err
	}
	for _, key := range preservedRuneKeys {
		if value, ok := state[key]; ok {
			setMappingValue(doc.Content[0], key, &value)
		}
	}
	return yaml.Marshal(&doc)
}

// setMappingValue replaces the value of key in a YAML mapping node, appending
// the pair when the key is absent.
func setMappingValue(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value
			return
		}
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, value)
}
