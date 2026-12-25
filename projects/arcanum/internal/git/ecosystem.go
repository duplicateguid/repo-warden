package git

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxWalkDepth = 3

// skipDirs contains directory names that should be skipped during recursive detection.
var skipDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	".terraform":   true,
	"__pycache__":  true,
	"dist":         true,
	"build":        true,
	".next":        true,
	"target":       true,
	".gradle":      true,
	".idea":        true,
	".vscode":      true,
}

// EcosystemResult holds the outcome of a deep ecosystem scan.
type EcosystemResult struct {
	// Tags is a flat, deduplicated, sorted list of detected ecosystem names.
	Tags []string
	// Paths maps each ecosystem name to the relative subpaths where it was found.
	Paths map[string][]string
}

// fileExists checks whether a file or directory exists at repoPath/name.
func fileExists(repoPath, name string) bool {
	_, err := os.Stat(filepath.Join(repoPath, name))
	return err == nil
}

// anyFileExists returns true if any of the given names exist in repoPath.
func anyFileExists(repoPath string, names ...string) bool {
	for _, n := range names {
		if fileExists(repoPath, n) {
			return true
		}
	}
	return false
}

// detectEcosystemsAt checks a single directory for ecosystem marker files
// and returns the ecosystem tags found there.
func detectEcosystemsAt(dir string) []string {
	// Preallocate for the number of ecosystem markers checked below.
	ecosystems := make([]string, 0, 11)

	if fileExists(dir, "go.mod") {
		ecosystems = append(ecosystems, "go")
	}
	if fileExists(dir, "package.json") {
		ecosystems = append(ecosystems, "node")
	}
	if fileExists(dir, "Cargo.toml") {
		ecosystems = append(ecosystems, "rust")
	}
	if anyFileExists(dir, "pyproject.toml", "requirements.txt", "setup.py") {
		ecosystems = append(ecosystems, "python")
	}
	if anyFileExists(dir, "Dockerfile", "docker-compose.yml", "compose.yaml") {
		ecosystems = append(ecosystems, "docker")
	}
	if fileExists(dir, "Chart.yaml") {
		ecosystems = append(ecosystems, "helm")
	}
	if fileExists(dir, "Makefile") {
		ecosystems = append(ecosystems, "make")
	}
	if anyFileExists(dir, taskfileNames...) {
		ecosystems = append(ecosystems, "task")
	}
	if fileExists(dir, "Gemfile") {
		ecosystems = append(ecosystems, "ruby")
	}
	if anyFileExists(dir, "main.tf", ".terraform") {
		ecosystems = append(ecosystems, "terraform")
	}
	if detectGolem(dir) {
		ecosystems = append(ecosystems, "golem")
	}

	return ecosystems
}

// DetectEcosystemsDeep walks subdirectories up to maxWalkDepth levels deep
// and returns an EcosystemResult with deduplicated tags and per-path mappings.
func DetectEcosystemsDeep(repoPath string) EcosystemResult {
	result := EcosystemResult{
		Paths: make(map[string][]string),
	}
	tagSet := make(map[string]bool)

	walkDir(repoPath, repoPath, 0, tagSet, result.Paths)

	result.Tags = make([]string, 0, len(tagSet))
	for tag := range tagSet {
		result.Tags = append(result.Tags, tag)
	}
	sort.Strings(result.Tags)

	for eco := range result.Paths {
		sort.Strings(result.Paths[eco])
	}

	if len(result.Tags) == 0 {
		result.Tags = nil
	}

	return result
}

// walkDir recursively scans directories up to maxWalkDepth, collecting ecosystem tags.
func walkDir(repoPath, dir string, depth int, tagSet map[string]bool, paths map[string][]string) {
	rel, err := filepath.Rel(repoPath, dir)
	if err != nil {
		return
	}

	for _, eco := range detectEcosystemsAt(dir) {
		tagSet[eco] = true
		paths[eco] = append(paths[eco], rel)
	}

	if depth >= maxWalkDepth {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if skipDirs[name] {
			continue
		}
		if strings.HasPrefix(name, ".") && name != "." {
			continue
		}
		walkDir(repoPath, filepath.Join(dir, name), depth+1, tagSet, paths)
	}
}

// DetectEcosystems scans the repo root and subdirectories for marker files and
// returns the ecosystem tags that apply (e.g., "go", "node", "docker").
func DetectEcosystems(repoPath string) []string {
	return DetectEcosystemsDeep(repoPath).Tags
}

// taskfileNames are the file names Task itself looks for, in its own order.
// The lowercase spellings matter: golem-generated repos use taskfile.yml.
var taskfileNames = []string{
	"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
	"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml",
}

// detectGolem checks whether a Taskfile contains the "Required by golem" marker.
func detectGolem(repoPath string) bool {
	for _, name := range taskfileNames {
		data, err := os.ReadFile(filepath.Join(repoPath, name))
		if err != nil {
			continue
		}
		if strings.Contains(string(data), "Required by golem") {
			return true
		}
	}
	return false
}
