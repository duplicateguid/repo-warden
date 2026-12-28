package config

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// RepoLabel is the short line shown under a repository's name on a Tarot card.
// Custom is typed by the user and wins; Suggested was written by the AI CLI.
type RepoLabel struct {
	Custom    string `yaml:"custom,omitempty" json:"custom"`
	Suggested string `yaml:"suggested,omitempty" json:"suggested"`
}

// IsEmpty reports whether the label carries neither a custom nor a suggested text.
func (l RepoLabel) IsEmpty() bool {
	return l.Custom == "" && l.Suggested == ""
}

// RepoLabel returns the stored label for a repo path, or the zero label.
func (c *Config) RepoLabel(repoPath string) RepoLabel {
	return c.RepoLabels[repoPath]
}

// SetRepoLabel stores a repo's label, dropping the entry when it is empty. The
// map is replaced, not mutated, so a copy of the Config taken earlier keeps its
// own labels.
func (c *Config) SetRepoLabel(repoPath string, label RepoLabel) {
	next := make(map[string]RepoLabel, len(c.RepoLabels)+1)
	for k, v := range c.RepoLabels {
		next[k] = v
	}
	if label.IsEmpty() {
		delete(next, repoPath)
	} else {
		next[repoPath] = label
	}
	if len(next) == 0 {
		next = nil
	}
	c.RepoLabels = next
}

// RepoEntry holds a tracked repository path and its detected metadata.
type RepoEntry struct {
	Path           string              `yaml:"path"                      json:"path"`
	Ecosystems     []string            `yaml:"ecosystems,omitempty"      json:"ecosystems,omitempty"`
	EcosystemPaths map[string][]string `yaml:"ecosystem_paths,omitempty" json:"ecosystemPaths,omitempty"`
}

// UnmarshalYAML allows a RepoEntry to be unmarshaled from either a plain
// string (legacy format) or a mapping (new format).
func (r *RepoEntry) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		r.Path = value.Value
		return nil
	}
	// Alias avoids infinite recursion.
	type plain RepoEntry
	return value.Decode((*plain)(r))
}

// UnmarshalJSON allows a RepoEntry to be unmarshaled from either a plain
// JSON string (legacy API format) or an object (new format).
func (r *RepoEntry) UnmarshalJSON(data []byte) error {
	// Try plain string first.
	var s string
	if json.Unmarshal(data, &s) == nil {
		r.Path = s
		return nil
	}
	// Fall back to object.
	type plain RepoEntry
	return json.Unmarshal(data, (*plain)(r))
}

// AutoSyncExcludedDetail is the sync-result detail reported for a repo that is
// skipped because it is excluded from auto-sync.
const AutoSyncExcludedDetail = "excluded from auto-sync"

// IsAutoSyncExcluded reports whether the repo with the given ID is excluded
// from the scheduled auto-sync and the manual "Sync all".
func (c *Config) IsAutoSyncExcluded(id string) bool {
	return slices.Contains(c.AutoSyncExcludedRepos, id)
}

// RepoPaths returns a string slice of all tracked repo paths.
// This is a convenience helper for call sites that only need paths.
func (c *Config) RepoPaths() []string {
	paths := make([]string, len(c.Repos))
	for i, r := range c.Repos {
		paths[i] = r.Path
	}
	return paths
}

// RepoEcosystemInfo bundles a repo's ecosystem tags and ecosystem-to-paths
// mapping so both can be retrieved from a single path-indexed lookup.
type RepoEcosystemInfo struct {
	Ecosystems []string
	Paths      map[string][]string
}

// RepoEcosystemIndex builds a path-indexed map of ecosystem metadata for every
// tracked repo in a single O(N) pass.
//
// Callers that need ecosystem data for many repos at once (e.g. the list-repos
// handler) should build this index once and look up each path in O(1), instead
// of calling RepoEcosystems / RepoEcosystemPaths per repo — each of which scans
// the whole Repos slice, giving O(N^2) overall.
func (c *Config) RepoEcosystemIndex() map[string]RepoEcosystemInfo {
	index := make(map[string]RepoEcosystemInfo, len(c.Repos))
	for _, r := range c.Repos {
		index[r.Path] = RepoEcosystemInfo{
			Ecosystems: r.Ecosystems,
			Paths:      r.EcosystemPaths,
		}
	}
	return index
}

// RepoEcosystems returns the ecosystem tags for a repo path, or nil.
func (c *Config) RepoEcosystems(repoPath string) []string {
	for _, r := range c.Repos {
		if r.Path == repoPath {
			return r.Ecosystems
		}
	}
	return nil
}

// RepoEcosystemPaths returns the ecosystem-to-paths mapping for a repo, or nil.
func (c *Config) RepoEcosystemPaths(repoPath string) map[string][]string {
	for _, r := range c.Repos {
		if r.Path == repoPath {
			return r.EcosystemPaths
		}
	}
	return nil
}

// SetRepoEcosystems updates the ecosystem tags and paths for a tracked repo.
// Returns true if the repo was found and updated.
func (c *Config) SetRepoEcosystems(repoPath string, ecosystems []string, paths map[string][]string) bool {
	for i, r := range c.Repos {
		if r.Path == repoPath {
			c.Repos[i].Ecosystems = ecosystems
			c.Repos[i].EcosystemPaths = paths
			return true
		}
	}
	return false
}

// AddRepo adds a repo path if not already tracked. Returns true if added.
func (c *Config) AddRepo(repoPath string) bool {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		abs = repoPath
	}

	for _, existing := range c.Repos {
		if existing.Path == abs {
			return false
		}
	}

	c.Repos = append(c.Repos, RepoEntry{Path: abs})
	return true
}

// AddScanRoot adds a scan root if not already present. Returns true if added.
func (c *Config) AddScanRoot(root string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}

	for _, existing := range c.ScanRoots {
		if existing == abs {
			return false
		}
	}

	c.ScanRoots = append(c.ScanRoots, abs)
	return true
}

// RemoveRepo removes a repo path from the tracked list. Returns true if removed.
func (c *Config) RemoveRepo(repoPath string) bool {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		abs = repoPath
	}

	for i, existing := range c.Repos {
		if existing.Path == abs {
			c.Repos = append(c.Repos[:i], c.Repos[i+1:]...)
			return true
		}
	}
	return false
}

// PruneReposUnder removes tracked repos that fall under scanRoot but were not
// found in foundRepos. Returns the list of removed paths.
func (c *Config) PruneReposUnder(scanRoot string, foundRepos []string) []string {
	absRoot, err := filepath.Abs(scanRoot)
	if err != nil {
		absRoot = scanRoot
	}
	// Ensure trailing separator for prefix matching.
	prefix := absRoot + string(filepath.Separator)

	found := make(map[string]bool, len(foundRepos))
	for _, r := range foundRepos {
		found[r] = true
	}

	var removed []string
	kept := c.Repos[:0:0]
	for _, entry := range c.Repos {
		underScanRoot := entry.Path == absRoot || strings.HasPrefix(entry.Path, prefix)
		if underScanRoot && !found[entry.Path] {
			removed = append(removed, entry.Path)
		} else {
			kept = append(kept, entry)
		}
	}
	c.Repos = kept
	return removed
}

// FindRepo looks up a repo by name (basename of path) or full path.
func (c *Config) FindRepo(nameOrPath string) string {
	for _, entry := range c.Repos {
		if entry.Path == nameOrPath {
			return entry.Path
		}
		if filepath.Base(entry.Path) == nameOrPath {
			return entry.Path
		}
		if strings.HasSuffix(entry.Path, "/"+nameOrPath) {
			return entry.Path
		}
	}
	return ""
}
