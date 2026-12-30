// Package atomicfile replaces files so that a failure never leaves one half
// written: the data goes to a temporary file beside the target, which is renamed
// over it once it is on disk.
//
// Entry points: Write, Update and SetAside.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
)

// writes numbers the temporary files, so that two writers of one path in this
// process never share one.
var writes atomic.Uint64

// Write replaces path with a file holding data. The file gets perm less the
// umask, whatever permissions the old one had, and a symlink at path is replaced
// rather than followed.
func Write(path string, data []byte, perm os.FileMode) error {
	return replace(path, data, perm, nil)
}

// Update replaces the contents of a file the user may have set up themselves. An
// existing file keeps its permissions, a new one gets perm less the umask, and a
// symlink stays a symlink to the file that is rewritten.
func Update(path string, data []byte, perm os.FileMode) error {
	target := resolveLink(path)
	existing, err := os.Stat(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return replace(target, data, perm, existing)
}

// replace renames a new file holding data over target. The new file takes the
// permissions of existing, or perm less the umask when existing is nil.
func replace(target string, data []byte, perm os.FileMode, existing fs.FileInfo) (err error) {
	tmp := fmt.Sprintf("%s.%d.%d.tmp", target, os.Getpid(), writes.Add(1))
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

// fill writes data to file, copies the permissions of existing if there is one,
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
