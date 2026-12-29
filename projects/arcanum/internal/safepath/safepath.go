// Package safepath builds file paths from names that come from outside the
// program, such as a request parameter.
//
// Entry point: Join.
package safepath

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrInvalidName reports a name that is not a single local path element.
var ErrInvalidName = errors.New("invalid file name")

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
