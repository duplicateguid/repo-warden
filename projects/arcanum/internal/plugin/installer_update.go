package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// UpdateResult describes the outcome of a plugin update.
type UpdateResult struct {
	Name       string
	OldVersion string
	NewVersion string
	UpToDate   bool
	Skipped    bool
	Error      error
}

// Update re-installs a rune from its recorded source. If ctx ends first,
// whatever is running is stopped and the installed copy is kept.
func Update(ctx context.Context, name, pluginDir string) (*UpdateResult, error) {
	return update(ctx, runeKind, name, pluginDir)
}

// UpdateAspect re-installs an aspect from its recorded source. If ctx ends
// first, whatever is running is stopped and the installed copy is kept.
func UpdateAspect(ctx context.Context, name, aspectDir string) (*UpdateResult, error) {
	return update(ctx, aspectKind, name, aspectDir)
}

// update fetches the plugin's recorded source into a temporary directory and
// replaces the installed copy with it. It never runs git inside the install
// directory, which would act on any enclosing repository.
func update(ctx context.Context, kind pluginKind, name, pluginDir string) (*UpdateResult, error) {
	destDir, err := resolvePluginPath(pluginDir, name)
	if err != nil {
		return nil, err
	}
	if err := recoverPlugin(destDir); err != nil {
		return nil, err
	}
	current, err := kind.load(destDir)
	if err != nil {
		return nil, fmt.Errorf("reading manifest for %s: %w", name, err)
	}

	result := &UpdateResult{Name: name, OldVersion: current.version}
	if current.source == nil {
		result.Skipped = true
		return result, nil
	}

	tmpDir, err := os.MkdirTemp("", "arcanum-plugin-update-*")
	if err != nil {
		return nil, fmt.Errorf(errFmtCreatingTempDir, err)
	}
	defer func() { _ = osRemoveAll(tmpDir) }()

	staged, err := stageUpdate(ctx, kind, name, destDir, tmpDir, *current.source)
	if err != nil {
		return nil, redact(fmt.Errorf("fetching updates for %s: %w", name, err))
	}
	if staged == nil {
		result.Skipped = true
		return result, nil
	}

	result, err = applyUpdate(ctx, kind, destDir, staged, current, result)
	return result, redact(err)
}

// stageUpdate fetches the newest copy of an installed plugin. A nil plugin with
// a nil error means the recorded source cannot be updated from.
func stageUpdate(ctx context.Context, kind pluginKind, name, destDir, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	switch source.Type {
	case sourceTypeGit:
		return stageGitUpdate(ctx, name, destDir, tmpDir, source)
	case sourceTypeRelease:
		return stageReleaseUpdate(ctx, kind, name, tmpDir, source)
	case sourceTypeLocal:
		return stageLocalUpdate(name, source)
	default:
		return nil, nil
	}
}

func stageGitUpdate(ctx context.Context, name, destDir, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	if source.URL == "" {
		return nil, nil
	}
	return stageRepo(ctx, source.URL, source.Ref, gitSubdir(name, destDir, source), tmpDir)
}

// gitSubdir returns the repository subdirectory a git install came from.
// Installs made before it was recorded are told apart by their clone metadata:
// only a whole-repository install kept its .git directory.
func gitSubdir(name, destDir string, source SourceInfo) string {
	if source.Path != "" {
		return source.Path
	}
	if _, err := osStat(filepath.Join(destDir, ".git")); err == nil {
		return repoRootSubdir
	}
	return projectSubdir(name)
}

func stageReleaseUpdate(ctx context.Context, kind pluginKind, name, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	org, repo, ok := githubRepo(source.URL)
	if !ok {
		return nil, nil
	}

	assetURL, assetName, err := fetchReleaseAsset(ctx, kind, org, repo, "", name)
	if err != nil && !isNoRelease(err) {
		return nil, err
	}
	if err != nil {
		logWarnFn("no release to update from", logKeyPlugin, name, "err", err)
		return nil, nil
	}

	return stageAsset(ctx, assetURL, assetName, SourceInfo{Type: sourceTypeRelease, URL: source.URL}, tmpDir)
}

func stageLocalUpdate(name string, source SourceInfo) (*stagedPlugin, error) {
	if source.LocalPath == "" {
		return nil, nil
	}
	_, dir, err := resolveSourceDir(source.LocalPath)
	if err != nil {
		logWarnFn("local source path no longer exists", logKeyPlugin, name, "path", source.LocalPath)
		return nil, nil
	}
	return &stagedPlugin{dir: dir, source: source}, nil
}

func applyUpdate(ctx context.Context, kind pluginKind, destDir string, staged *stagedPlugin, current *installedPlugin, result *UpdateResult) (*UpdateResult, error) {
	next, err := kind.load(staged.dir)
	if err != nil {
		return nil, fmt.Errorf("reading updated manifest for %s: %w", result.Name, err)
	}
	if next.name != result.Name {
		return nil, fmt.Errorf("source of %s now provides a plugin named %q", result.Name, next.name)
	}

	result.NewVersion = next.version
	result.UpToDate = isUpToDate(staged.source.Type, current.version, next.version)
	// A git branch can change without a version bump, so it is always re-installed.
	if result.UpToDate && staged.source.Type != sourceTypeGit {
		return result, nil
	}

	a := activation{source: staged.source, hook: next.updateHook(), hookName: "update"}
	if next.isEnabled() != current.isEnabled() {
		a.enabled = current.enabled
		if a.enabled == nil {
			enabled := true
			a.enabled = &enabled
		}
	}
	if err := swapIn(ctx, kind, destDir, staged, a); err != nil {
		return nil, fmt.Errorf("installing update for %s: %w", result.Name, err)
	}
	return result, nil
}

func isUpToDate(sourceType, current, next string) bool {
	if sourceType == sourceTypeLocal {
		return compareSemver(next, current) <= 0
	}
	return current == next
}
