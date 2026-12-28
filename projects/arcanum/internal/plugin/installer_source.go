package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// stageInstall routes to the fetch strategy selected by opts and source.
func stageInstall(kind pluginKind, source, tmpDir string, opts InstallOpts) (*stagedPlugin, error) {
	if opts.FromSource != "" {
		return stageFromSource(source, tmpDir, opts)
	}
	if isLocalPath(source) {
		return stageLocal(source)
	}
	return stageRelease(kind, source, tmpDir, opts)
}

func expandTilde(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[1:])
	}
	return path
}

func isLocalPath(source string) bool {
	if strings.HasPrefix(source, ".") || strings.HasPrefix(source, "/") || strings.HasPrefix(source, "~") {
		return true
	}
	info, err := osStat(source)
	return err == nil && info.IsDir()
}

// resolveSourceDir returns path made absolute and the real directory it leads to
// once symlinks are followed. Plugin files are only ever read through the latter.
func resolveSourceDir(path string) (abs, dir string, err error) {
	abs, err = filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	dir, err = filepath.EvalSymlinks(abs)
	return abs, dir, err
}

// stageLocal stages a local directory. Symlinks leading to it are resolved for
// the copy, while the path as given is recorded so that updates follow them.
func stageLocal(source string) (*stagedPlugin, error) {
	absSource, dir, err := resolveSourceDir(expandTilde(source))
	if err != nil {
		return nil, fmt.Errorf("resolving source path: %w", err)
	}
	return &stagedPlugin{dir: dir, source: SourceInfo{Type: sourceTypeLocal, LocalPath: absSource}}, nil
}

func stageFromSource(pluginName, tmpDir string, opts InstallOpts) (*stagedPlugin, error) {
	if err := validatePluginName(pluginName); err != nil {
		return nil, err
	}

	url, _, err := parseSource(opts.FromSource)
	if err != nil {
		return nil, fmt.Errorf("parsing source repo: %w", err)
	}

	branch := opts.Branch
	if branch == "" {
		branch = "main"
	}

	return stageRepo(url, branch, projectSubdir(pluginName), tmpDir)
}

// projectSubdir is where a monorepo keeps the named plugin.
func projectSubdir(name string) string {
	return "projects/" + name
}

// stageRepo clones url at ref into tmpDir and stages subdir of the clone.
func stageRepo(url, ref, subdir, tmpDir string) (*stagedPlugin, error) {
	if subdir != repoRootSubdir {
		if err := checkLocalPath(subdir); err != nil {
			return nil, fmt.Errorf(errFmtInvalidSubdir, subdir, err)
		}
	}
	cloneDir := filepath.Join(tmpDir, "repo")
	if err := cloneRepo(url, ref, cloneDir); err != nil {
		return nil, err
	}

	dir, err := repoSubdir(cloneDir, subdir)
	if err != nil {
		return nil, err
	}

	return &stagedPlugin{
		dir:    dir,
		source: SourceInfo{Type: sourceTypeGit, URL: url, Ref: ref, Path: subdir},
		move:   subdir == repoRootSubdir,
	}, nil
}

// repoSubdir resolves subdir of a clone, refusing one that a symlink in the
// repository leads out of the clone.
func repoSubdir(cloneDir, subdir string) (string, error) {
	if subdir == repoRootSubdir {
		return cloneDir, nil
	}
	dir, err := resolveContainedPath(cloneDir, subdir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("plugin not found in repository: expected %s/ directory: %w", subdir, err)
	}
	if err != nil {
		return "", fmt.Errorf(errFmtInvalidSubdir, subdir, err)
	}
	return dir, nil
}

func stageRelease(kind pluginKind, source, tmpDir string, opts InstallOpts) (*stagedPlugin, error) {
	url, ref, err := parseSource(source)
	if err != nil {
		return nil, fmt.Errorf("parsing source: %w", err)
	}
	if err := validateGitRef(ref); err != nil {
		return nil, err
	}

	if org, repo, ok := githubRepo(url); ok {
		assetURL, assetName, err := fetchReleaseAsset(kind, org, repo, ref, opts.Name)
		if err == nil {
			return stageAsset(assetURL, assetName, SourceInfo{Type: sourceTypeRelease, URL: url, Ref: ref}, tmpDir)
		}
		if errors.Is(err, errAmbiguousAsset) {
			return nil, err
		}
	}

	// No GitHub release asset for this platform: install from the repository itself.
	return stageRepo(url, ref, repoRootSubdir, tmpDir)
}

// stageAsset downloads a release tarball into tmpDir and extracts it.
func stageAsset(assetURL, assetName string, source SourceInfo, tmpDir string) (*stagedPlugin, error) {
	tarPath := filepath.Join(tmpDir, filepath.Base(assetName))
	if err := downloadFile(assetURL, tarPath); err != nil {
		return nil, fmt.Errorf("downloading release asset: %w", err)
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := extractTarGz(tarPath, extractDir); err != nil {
		return nil, fmt.Errorf("extracting release: %w", err)
	}

	source.AssetName = assetName
	return &stagedPlugin{dir: extractDir, source: source, move: true}, nil
}
