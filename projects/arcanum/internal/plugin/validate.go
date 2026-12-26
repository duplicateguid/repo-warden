package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const errFmtHiddenPath = "path %q is hidden"

// pluginNameRe restricts plugin names to a conservative allow-list: an
// alphanumeric first character followed by letters, digits, '.', '_' or '-'.
// It deliberately excludes path separators and traversal sequences so a name
// can be safely joined into a filesystem path.
var pluginNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// gitRefRe restricts git refs (branches/tags) to a safe subset that cannot be
// mistaken for a git option. The empty ref matches: it selects the default branch.
var gitRefRe = regexp.MustCompile(`^(?:[A-Za-z0-9][A-Za-z0-9._/-]*)?$`)

// cloneSourceRe lists what `git clone` may be given: an https or ssh URL, an
// scp-like remote such as git@github.com:org/repo.git, or an absolute path. No
// alternative admits a leading '-' or a "helper::address" remote.
var cloneSourceRe = regexp.MustCompile(
	`^(?:(?:https|ssh)://[^\s-]\S*|[A-Za-z0-9._][A-Za-z0-9._-]*@[A-Za-z0-9._-]+:[^\s:]\S*|/.*)$`)

// validatePluginName rejects plugin names that could escape the intended
// directory via path separators or ".." traversal before the name is used to
// build a filesystem path. It returns nil for safe names.
func validatePluginName(name string) error {
	if name == "" {
		return fmt.Errorf("plugin name is empty")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid plugin name %q: must not contain path separators or %q", name, "..")
	}
	if !pluginNameRe.MatchString(name) {
		return fmt.Errorf("invalid plugin name %q: allowed characters are letters, digits, '.', '_' and '-'", name)
	}
	return nil
}

// resolvePluginPath validates name and joins it onto root. Every path built from
// a caller- or manifest-supplied plugin name must come from here, so that no
// read, write or delete can reach outside the plugin root.
func resolvePluginPath(root, name string) (string, error) {
	if err := validatePluginName(name); err != nil {
		return "", err
	}
	path := filepath.Join(root, name)
	if err := ensureDirectChild(root, path); err != nil {
		return "", err
	}
	return path, nil
}

// ensureDirectChild verifies that path is an immediate child of root. It backs
// up validatePluginName, so a gap in the name rule cannot expose root itself or
// anything outside it. The check is lexical: a symlinked plugin directory is
// allowed, because os.RemoveAll unlinks it without following it.
func ensureDirectChild(root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return fmt.Errorf("resolving plugin path %q: %w", path, err)
	}
	if rel == "." || rel == ".." || strings.ContainsRune(rel, filepath.Separator) {
		return fmt.Errorf("plugin path %q is not directly inside %q", path, root)
	}
	return nil
}

// checkLocalPath rejects a manifest-relative path that is absolute or climbs out
// of the plugin directory.
func checkLocalPath(rel string) error {
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("path %q must be relative and stay inside the plugin directory", rel)
	}
	return nil
}

// resolveContainedPath resolves the manifest-relative path rel inside dir,
// following symlinks, and fails unless the result is still inside dir.
func resolveContainedPath(dir, rel string) (string, error) {
	if err := checkLocalPath(rel); err != nil {
		return "", err
	}
	root, err := filepath.Abs(dir)
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return "", fmt.Errorf("resolving plugin directory %q: %w", dir, err)
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return "", fmt.Errorf("resolving %q: %w", rel, err)
	}
	inside, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(inside) || inside == "." {
		return "", fmt.Errorf("path %q resolves outside the plugin directory", rel)
	}
	return target, nil
}

// checkExistingPathContained is resolveContainedPath for a file that need not
// exist yet. An empty rel is accepted.
func checkExistingPathContained(dir, rel string) error {
	if rel == "" {
		return nil
	}
	target, err := resolveContainedPath(dir, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return requireRegularFile(target, rel)
}

// requireRegularFile fails unless path, named rel in errors, is a regular file.
func requireRegularFile(path, rel string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("path %q is not a regular file", rel)
	}
	return nil
}

// ResolveAssetPath resolves the file rel inside the plugin directory dir, for
// serving it. Hidden files and directories, such as .git, are refused.
func ResolveAssetPath(dir, rel string) (string, error) {
	if hasHiddenSegment(rel) {
		return "", fmt.Errorf(errFmtHiddenPath, rel)
	}
	target, err := resolveContainedPath(dir, rel)
	if err != nil {
		return "", err
	}
	// A symlink can lead from a visible name to a hidden file.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if root, err = filepath.Abs(root); err != nil {
		return "", err
	}
	inside, err := filepath.Rel(root, target)
	if err != nil || hasHiddenSegment(inside) {
		return "", fmt.Errorf(errFmtHiddenPath, rel)
	}
	return target, requireRegularFile(target, rel)
}

func hasHiddenSegment(path string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

// validateGitRef rejects refs that could be interpreted as a git option
// (leading '-'), traverse, or contain unexpected characters. An empty ref is
// allowed because callers substitute a default branch.
//
// Like validateCloneURL, it returns nil only after a single regexp match on its
// argument. CodeQL's go/command-injection query recognizes that shape as a
// sanitizer; an early `return nil` or an `a || b` match would hide it.
func validateGitRef(ref string) error {
	if strings.Contains(ref, "..") || !gitRefRe.MatchString(ref) {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	return nil
}

// validateCloneURL ensures a clone source uses an expected transport and cannot
// be mistaken for a git option, mitigating argument injection into `git clone`.
func validateCloneURL(url string) error {
	if !cloneSourceRe.MatchString(url) {
		return fmt.Errorf("unsupported clone source %q: use an https:// or ssh:// URL, user@host:path or an absolute path", url)
	}
	return nil
}
