package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// DiscoveredAspect represents a validated aspect plugin.
type DiscoveredAspect struct {
	Manifest  *AspectManifest
	Dir       string // absolute path to aspect directory
	EntryFile string // resolved absolute path to entrypoint
	Core      bool   // true for built-in aspects that ship with Arcanum
}

// DiscoverAspects scans aspectDir for valid aspect subdirectories and returns them sorted by name.
func DiscoverAspects(aspectDir string) ([]*DiscoveredAspect, error) {
	if aspectDir == "" {
		return nil, nil
	}

	entries, err := os.ReadDir(aspectDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading aspect directory: %w", err)
	}

	var aspects []*DiscoveredAspect
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		subdir := filepath.Join(aspectDir, entry.Name())
		a, discErr := discoverAspect(subdir)
		if discErr != nil {
			warnSkippedDir(subdir, AspectManifestFileName, discErr)
			continue
		}

		aspects = append(aspects, a)
	}

	sort.Slice(aspects, func(i, j int) bool {
		return aspects[i].Manifest.Name < aspects[j].Manifest.Name
	})

	return aspects, nil
}

func discoverAspect(dir string) (*DiscoveredAspect, error) {
	manifestPath := filepath.Join(dir, AspectManifestFileName)
	if _, err := os.Stat(manifestPath); err != nil {
		return nil, fmt.Errorf("manifest not found: %w", err)
	}

	manifest, err := ParseAspectManifest(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}

	dirName := filepath.Base(dir)
	if manifest.Name != dirName {
		return nil, fmt.Errorf("manifest name %q does not match directory name %q", manifest.Name, dirName)
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving absolute path: %w", err)
	}

	aspect := &DiscoveredAspect{
		Manifest: manifest,
		Dir:      absDir,
	}

	if entry := manifest.externalEntrypoint(); entry != "" {
		entryFile, err := resolveContainedPath(absDir, entry)
		if err == nil {
			err = requireRegularFile(entryFile, entry)
		}
		if err != nil {
			return nil, fmt.Errorf("entrypoint %q: %w", entry, err)
		}
		aspect.EntryFile = entryFile
	}

	return aspect, nil
}
