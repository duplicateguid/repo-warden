package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"udit.ca/arcanum/internal/boundedexec"
)

// versionCacheEntry caches a resolved version keyed by the version.yaml mtime so
// repeated repo scans avoid re-reading the file or shelling out to golem.
type versionCacheEntry struct {
	mtime   time.Time
	version string
}

var (
	versionCacheMu sync.Mutex
	versionCache   = map[string]versionCacheEntry{}
)

// VersionResolverFunc resolves a repo version from its path. Overridable in tests.
var VersionResolverFunc = defaultResolveRepoVersion

// resolveRepoVersion returns the cached version for repoPath, recomputing it
// whenever version.yaml changes (or is absent from the cache).
func resolveRepoVersion(ctx context.Context, repoPath string) string {
	versionFile := filepath.Join(repoPath, versionFileName)
	var mtime time.Time
	if fi, err := os.Stat(versionFile); err == nil {
		mtime = fi.ModTime()
	}

	versionCacheMu.Lock()
	if entry, ok := versionCache[repoPath]; ok && entry.mtime.Equal(mtime) {
		versionCacheMu.Unlock()
		return entry.version
	}
	versionCacheMu.Unlock()

	version := VersionResolverFunc(ctx, repoPath)
	if ctx.Err() != nil {
		// The resolver may have been stopped, and "" would be cached for good.
		return version
	}

	versionCacheMu.Lock()
	versionCache[repoPath] = versionCacheEntry{mtime: mtime, version: version}
	versionCacheMu.Unlock()
	return version
}

// defaultResolveRepoVersion reads version.yaml (the fast path) and falls back to
// `gol repo-version` when a present version.yaml is unparseable. GetRepoInfo
// only resolves versions for repos with version.yaml, which detects Golem repos
// without shelling out for every scanned repo.
func defaultResolveRepoVersion(ctx context.Context, repoPath string) string {
	if v := versionFromFile(filepath.Join(repoPath, versionFileName)); v != "" {
		return v
	}
	return versionFromGolem(ctx, repoPath)
}

// versionFromFile parses a major/minor/patch version.yaml into "major.minor.patch".
func versionFromFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var v struct {
		Major *int `yaml:"major"`
		Minor *int `yaml:"minor"`
		Patch *int `yaml:"patch"`
	}
	if yaml.Unmarshal(data, &v) != nil {
		return ""
	}
	if v.Major == nil || v.Minor == nil || v.Patch == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", *v.Major, *v.Minor, *v.Patch)
}

// golemVersionTimeout is for a command that only reads the repository.
const golemVersionTimeout = 10 * time.Second

// versionFromGolem shells out to `gol repo-version` inside repoPath.
func versionFromGolem(ctx context.Context, repoPath string) string {
	ctx, cancel := context.WithTimeout(ctx, golemVersionTimeout)
	defer cancel()
	cmd := boundedexec.Command(ctx, "gol", "repo-version")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
