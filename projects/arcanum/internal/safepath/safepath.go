// Package safepath builds file paths from names that come from outside the
// program, such as a request parameter.
//
// Entry points: Join, for one name, and Within, for a path below a directory.
package safepath

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrInvalidName reports a name that is not a single local path element.
var ErrInvalidName = errors.New("invalid file name")

// ErrOutside reports a path that leads out of the directory it must stay in.
var ErrOutside = errors.New("path is outside the directory")

const (
	currentDir = "."
	parentDir  = ".."
	// separators lists both slash styles so a name is judged the same way on
	// every platform.
	separators = `/\`
)

// Join returns the path of the file prefix+name+suffix inside dir. It fails
// with ErrInvalidName unless name is one local path element: not empty, not
// ".", and free of separators and "..".
//
// prefix and suffix are trusted. They are separate arguments so that the check
// applies to name alone: once joined, "fix-" + ".." + ".json" looks harmless.
func Join(dir, prefix, name, suffix string) (string, error) {
	// Keep this check inline, on the same variable that is joined below:
	// CodeQL's go/path-injection query treats filepath.IsLocal as a sanitiser
	// for the uses of its argument that the check controls.
	if !filepath.IsLocal(name) {
		return "", invalidName(name)
	}
	if name == currentDir || strings.Contains(name, parentDir) || strings.ContainsAny(name, separators) {
		return "", invalidName(name)
	}
	return filepath.Join(dir, prefix+name+suffix), nil
}

func invalidName(name string) error {
	return fmt.Errorf("%w: %q", ErrInvalidName, name)
}

// Within returns the real path of path, which must exist and lie in root or be
// root itself. A relative path starts at root, and an empty one is root. It
// fails with ErrOutside when path, or a symbolic link on the way, leads out of
// root. The result has no symbolic links left, so what was checked is what the
// caller opens. root is trusted.
func Within(root, path string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel := relativeTo(path, root, realRoot)
	// Checked before the disk is read, so that the answer says nothing about
	// what exists elsewhere. Inline for CodeQL, as in Join.
	if !filepath.IsLocal(rel) {
		return "", outside(path)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(realRoot, rel))
	if err != nil {
		return "", err
	}
	inside, err := filepath.Rel(realRoot, resolved)
	if err != nil || !filepath.IsLocal(inside) {
		return "", outside(path)
	}
	return resolved, nil
}

// relativeTo is path as seen from the first of roots that holds it. A relative
// path is returned as it is, and so is an absolute one that no root holds.
func relativeTo(path string, roots ...string) string {
	if path == "" {
		return currentDir
	}
	if !filepath.IsAbs(path) {
		return path
	}
	for _, root := range roots {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}
	return path
}

func outside(path string) error {
	return fmt.Errorf("%w: %q", ErrOutside, path)
}
