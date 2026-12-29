package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Package-level function variables for testability.
var (
	runGitFn     = runGit
	runShellFn   = runShell
	runCommandFn = runCommand
	osMkdirAll   = os.MkdirAll
	osRemoveAll  = os.RemoveAll
	osRename     = os.Rename
	osStat       = os.Stat
)

const (
	errFmtCreatingTempDir = "creating temp dir: %w"
	errFmtInvalidSubdir   = "invalid repository subdirectory %q: %w"
)

// InstallOpts controls plugin installation behavior.
type InstallOpts struct {
	Force      bool
	FromSource string // repo (org/repo or URL) to clone and find plugin in projects/ subdir
	Branch     string // git branch/tag for --from-source (default: "main")
	Name       string // plugin name hint for discovering plugin-specific releases
}

// stagedPlugin is a plugin fetched from its source and not yet installed.
type stagedPlugin struct {
	dir    string
	source SourceInfo
	move   bool // dir is a temporary copy that can be moved into place
}

func (s *stagedPlugin) place(destDir string) error {
	if s.move {
		return moveDir(s.dir, destDir)
	}
	return copyDir(s.dir, destDir)
}

// Install installs a rune from the source described by source and opts. If ctx
// ends first, whatever is running is stopped and nothing is installed.
func Install(ctx context.Context, source, pluginDir string, opts InstallOpts) (*PluginManifest, error) {
	destDir, err := install(ctx, runeKind, source, pluginDir, opts)
	if err != nil {
		return nil, err
	}
	return ParseManifest(filepath.Join(destDir, ManifestFileName))
}

// InstallAspect installs an aspect from the source described by source and opts.
// If ctx ends first, whatever is running is stopped and nothing is installed.
func InstallAspect(ctx context.Context, source, aspectDir string, opts InstallOpts) (*AspectManifest, error) {
	destDir, err := install(ctx, aspectKind, source, aspectDir, opts)
	if err != nil {
		return nil, err
	}
	return ParseAspectManifest(filepath.Join(destDir, AspectManifestFileName))
}

// install fetches a plugin and places it under pluginDir, returning the
// installed directory.
func install(ctx context.Context, kind pluginKind, source, pluginDir string, opts InstallOpts) (string, error) {
	if err := osMkdirAll(pluginDir, 0755); err != nil {
		return "", fmt.Errorf("creating plugin directory: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "arcanum-plugin-*")
	if err != nil {
		return "", fmt.Errorf(errFmtCreatingTempDir, err)
	}
	defer func() { _ = osRemoveAll(tmpDir) }()

	staged, err := stageInstall(ctx, kind, source, tmpDir, opts)
	if err != nil {
		return "", redact(err)
	}
	destDir, err := commitInstall(ctx, kind, staged, pluginDir, opts.Force)
	return destDir, redact(err)
}

func commitInstall(ctx context.Context, kind pluginKind, staged *stagedPlugin, pluginDir string, force bool) (string, error) {
	next, err := kind.load(staged.dir)
	if err != nil {
		return "", fmt.Errorf("invalid plugin source: %w", err)
	}

	destDir, err := resolvePluginPath(pluginDir, next.name)
	if err != nil {
		return "", err
	}
	if err := recoverPlugin(destDir); err != nil {
		return "", err
	}
	if err := checkDestination(destDir, force); err != nil {
		return "", err
	}

	a := activation{source: staged.source, hook: next.installHook(), hookName: "install"}
	return destDir, swapIn(ctx, kind, destDir, staged, a)
}

func checkDestination(destDir string, force bool) error {
	if _, err := osStat(destDir); err == nil && !force {
		return fmt.Errorf("plugin already installed at %s (use --force to overwrite)", destDir)
	}
	return nil
}

// activation describes what to apply to a freshly placed plugin directory.
type activation struct {
	source   SourceInfo
	enabled  *bool // nil leaves the manifest's own value
	hook     string
	hookName string
}

// activate records the install metadata and runs the lifecycle hook.
func activate(ctx context.Context, kind pluginKind, destDir string, a activation) error {
	manifestPath := filepath.Join(destDir, kind.manifestFile)
	a.source.URL = recordableURL(a.source.URL)
	if err := writeInstallMetadata(manifestPath, a.source, a.enabled); err != nil {
		return fmt.Errorf("writing updated manifest: %w", err)
	}
	if a.hook != "" {
		if err := runHook(ctx, destDir, a.hook); err != nil {
			return fmt.Errorf("running %s hook: %w", a.hookName, err)
		}
	}
	kind.verify(destDir)
	return nil
}

// Remove deletes a plugin directory. Names that could resolve outside pluginDir
// are rejected before anything is deleted.
func Remove(name, pluginDir string) error {
	path, err := resolvePluginPath(pluginDir, name)
	if err != nil {
		return err
	}
	if err := recoverPlugin(path); err != nil {
		return err
	}
	if _, err := osStat(path); err != nil {
		return fmt.Errorf("plugin %q not found: %w", name, err)
	}
	if err := osRemoveAll(path); err != nil {
		return fmt.Errorf("removing plugin %q: %w", name, err)
	}
	return nil
}
