// Package atomicfile replaces files so that a failure never leaves one half written.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Update replaces the contents of path so that a failure at any point
// leaves the previous file whole: the data goes to a temporary file beside it,
// which is renamed over it once it is on disk. An existing file keeps its
// permissions, a new one gets perm less the umask, and a symlink stays a
// symlink to the file that is rewritten.
func Update(path string, data []byte, perm os.FileMode) (err error) {
	target := resolveLink(path)
	existing, statErr := os.Stat(target)
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}

	tmp := fmt.Sprintf("%s.%d.tmp", target, os.Getpid())
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()

	if err = fill(file, data, existing); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// fill writes data to file, copies the permissions of the file it will replace,
// flushes it to disk and closes it.
func fill(file *os.File, data []byte, existing fs.FileInfo) error {
	_, err := file.Write(data)
	if err == nil && existing != nil {
		err = file.Chmod(existing.Mode().Perm())
	}
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// resolveLink returns the file a symlink at path leads to, or path itself. A
// link whose target does not exist yet is followed one step.
func resolveLink(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	link, err := os.Readlink(path)
	if err != nil {
		return path
	}
	if filepath.IsAbs(link) {
		return link
	}
	return filepath.Join(filepath.Dir(path), link)
}
