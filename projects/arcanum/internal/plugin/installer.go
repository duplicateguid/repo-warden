package plugin

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"udit.ca/arcanum/internal/shellenv"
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

// UpdateResult describes the outcome of a plugin update.
type UpdateResult struct {
	Name       string
	OldVersion string
	NewVersion string
	UpToDate   bool
	Skipped    bool
	Error      error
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

// Install installs a rune from the source described by source and opts.
func Install(source, pluginDir string, opts InstallOpts) (*PluginManifest, error) {
	destDir, err := install(runeKind, source, pluginDir, opts)
	if err != nil {
		return nil, err
	}
	return ParseManifest(filepath.Join(destDir, ManifestFileName))
}

// InstallAspect installs an aspect from the source described by source and opts.
func InstallAspect(source, aspectDir string, opts InstallOpts) (*AspectManifest, error) {
	destDir, err := install(aspectKind, source, aspectDir, opts)
	if err != nil {
		return nil, err
	}
	return ParseAspectManifest(filepath.Join(destDir, AspectManifestFileName))
}

// install fetches a plugin and places it under pluginDir, returning the
// installed directory.
func install(kind pluginKind, source, pluginDir string, opts InstallOpts) (string, error) {
	if err := osMkdirAll(pluginDir, 0755); err != nil {
		return "", fmt.Errorf("creating plugin directory: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "arcanum-plugin-*")
	if err != nil {
		return "", fmt.Errorf(errFmtCreatingTempDir, err)
	}
	defer func() { _ = osRemoveAll(tmpDir) }()

	staged, err := stageInstall(kind, source, tmpDir, opts)
	if err != nil {
		return "", redact(err)
	}
	destDir, err := commitInstall(kind, staged, pluginDir, opts.Force)
	return destDir, redact(err)
}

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

func commitInstall(kind pluginKind, staged *stagedPlugin, pluginDir string, force bool) (string, error) {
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
	return destDir, swapIn(kind, destDir, staged, a)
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
func activate(kind pluginKind, destDir string, a activation) error {
	manifestPath := filepath.Join(destDir, kind.manifestFile)
	a.source.URL = recordableURL(a.source.URL)
	if err := writeInstallMetadata(manifestPath, a.source, a.enabled); err != nil {
		return fmt.Errorf("writing updated manifest: %w", err)
	}
	if a.hook != "" {
		if err := runHook(destDir, a.hook); err != nil {
			return fmt.Errorf("running %s hook: %w", a.hookName, err)
		}
	}
	kind.verify(destDir)
	return nil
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

// Update re-installs a rune from its recorded source.
func Update(name, pluginDir string) (*UpdateResult, error) {
	return update(runeKind, name, pluginDir)
}

// UpdateAspect re-installs an aspect from its recorded source.
func UpdateAspect(name, aspectDir string) (*UpdateResult, error) {
	return update(aspectKind, name, aspectDir)
}

// update fetches the plugin's recorded source into a temporary directory and
// replaces the installed copy with it. It never runs git inside the install
// directory, which would act on any enclosing repository.
func update(kind pluginKind, name, pluginDir string) (*UpdateResult, error) {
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

	staged, err := stageUpdate(kind, name, destDir, tmpDir, *current.source)
	if err != nil {
		return nil, redact(fmt.Errorf("fetching updates for %s: %w", name, err))
	}
	if staged == nil {
		result.Skipped = true
		return result, nil
	}

	result, err = applyUpdate(kind, destDir, staged, current, result)
	return result, redact(err)
}

// stageUpdate fetches the newest copy of an installed plugin. A nil plugin with
// a nil error means the recorded source cannot be updated from.
func stageUpdate(kind pluginKind, name, destDir, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	switch source.Type {
	case sourceTypeGit:
		return stageGitUpdate(name, destDir, tmpDir, source)
	case sourceTypeRelease:
		return stageReleaseUpdate(kind, name, tmpDir, source)
	case sourceTypeLocal:
		return stageLocalUpdate(name, source)
	default:
		return nil, nil
	}
}

func stageGitUpdate(name, destDir, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	if source.URL == "" {
		return nil, nil
	}
	return stageRepo(source.URL, source.Ref, gitSubdir(name, destDir, source), tmpDir)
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

func stageReleaseUpdate(kind pluginKind, name, tmpDir string, source SourceInfo) (*stagedPlugin, error) {
	org, repo, ok := githubRepo(source.URL)
	if !ok {
		return nil, nil
	}

	assetURL, assetName, err := fetchReleaseAsset(kind, org, repo, "", name)
	if errors.Is(err, errAmbiguousAsset) {
		return nil, err
	}
	if err != nil {
		logWarnFn("no release to update from", logKeyPlugin, name, "err", err)
		return nil, nil
	}

	return stageAsset(assetURL, assetName, SourceInfo{Type: sourceTypeRelease, URL: source.URL}, tmpDir)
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

func applyUpdate(kind pluginKind, destDir string, staged *stagedPlugin, current *installedPlugin, result *UpdateResult) (*UpdateResult, error) {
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
	if err := swapIn(kind, destDir, staged, a); err != nil {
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

func cloneRepo(url, ref, dest string) error {
	if err := validateCloneURL(url); err != nil {
		return err
	}
	if err := validateGitRef(ref); err != nil {
		return err
	}

	args := []string{"clone", "--depth", "1"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	// "--" terminates option parsing so a URL or dest can never be mistaken
	// for a git option (argument-injection hardening).
	args = append(args, "--", url, dest)

	if _, err := runGitFn(args...); err != nil {
		return fmt.Errorf("cloning %s: %w", url, err)
	}
	return forgetCredentials(url, dest)
}

// forgetCredentials keeps a URL's credentials out of the clone's configuration,
// which is installed along with a whole-repository plugin.
func forgetCredentials(url, dest string) error {
	clean := recordableURL(url)
	if clean == url {
		return nil
	}
	if _, err := runGitFn("-C", dest, "remote", "set-url", "origin", clean); err != nil {
		return fmt.Errorf("removing credentials from the clone: %w", err)
	}
	return nil
}

func runHook(pluginPath, hook string) error {
	return runShellFn(pluginPath, hook)
}

func runGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(string(out)), err)
	}
	return string(out), nil
}

func runShell(dir, command string) error {
	cmd := buildShellCmd(dir, command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// buildShellCmd constructs the command used to run plugin hooks. It uses the
// script-shell contract rather than the login-shell helpers so POSIX hosts keep
// the historical plain "sh -c" semantics.
func buildShellCmd(dir, command string) *exec.Cmd {
	cmd := exec.Command(shellenv.ScriptPath(), shellenv.ScriptArgs(command)...)
	cmd.Dir = dir
	return cmd
}

func runCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	return cmd.CombinedOutput()
}

func downloadFile(url, destPath string) error {
	// -f turns an HTTP error status into a failure instead of saving the error page.
	out, err := runCommandFn("curl", "-fsSL", "-o", destPath, url)
	if err != nil {
		return fmt.Errorf("downloading %s failed: %s: %w", url, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func extractTarGz(tarPath, destDir string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("creating gzip reader: %w", err)
	}
	defer gzr.Close()

	root := filepath.Clean(destDir)
	tr := tar.NewReader(gzr)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar entry: %w", err)
		}

		if err := extractTarEntry(root, header, tr); err != nil {
			return err
		}
	}
	return nil
}

// extractTarEntry writes one tar entry below root and refuses entries that
// resolve outside it. The root itself is allowed only as a directory, as in
// "tar -C dir .".
func extractTarEntry(root string, header *tar.Header, tr *tar.Reader) error {
	target := filepath.Join(root, header.Name)
	if target == root && header.Typeflag == tar.TypeDir {
		return os.MkdirAll(root, os.FileMode(header.Mode))
	}
	// Keep this check inline: CodeQL's go/zipslip query accepts it as a guard
	// only where it dominates every later use of target.
	if !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return fmt.Errorf("invalid tar entry path: %s", header.Name)
	}

	switch header.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, os.FileMode(header.Mode))
	case tar.TypeReg:
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(outFile, tr)
		closeErr := outFile.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	default:
		return nil
	}
}

func moveDir(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if cpErr := copyDir(src, dst); cpErr != nil {
		return cpErr
	}
	return osRemoveAll(src)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		targetPath, err := copyTarget(src, dst, path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return copyLink(path, targetPath)
		}
		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, targetPath, info.Mode())
	})
}

// copyTarget returns where path, found below src, belongs below dst. Only the
// part of path relative to src is used, and it must not lead out of dst.
func copyTarget(src, dst, path string) (string, error) {
	rel, err := filepath.Rel(src, path)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("path %q is outside the source directory %q", path, src)
	}
	return filepath.Join(dst, rel), nil
}

// copyLink recreates a symlink as written. checkTreeSymlinks decides afterwards
// whether it is acceptable.
func copyLink(src, dst string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	return os.Symlink(target, dst)
}

// checkTreeSymlinks fails if any symlink under root does not resolve to
// something inside root.
func checkTreeSymlinks(root string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(realRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&fs.ModeSymlink == 0 {
			return err
		}
		return checkLink(realRoot, path)
	})
}

func checkLink(root, link string) error {
	name, err := filepath.Rel(root, link)
	if err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(link)
	if err != nil {
		return fmt.Errorf("symlink %q cannot be resolved: %w", name, err)
	}
	inside, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(inside) {
		return fmt.Errorf("symlink %q resolves outside the plugin directory", name)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	return closeErr
}
