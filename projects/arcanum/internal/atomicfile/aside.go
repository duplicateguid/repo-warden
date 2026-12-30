package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

const (
	// CorruptSuffix comes between the name of a file that was moved aside and
	// the time it was moved.
	CorruptSuffix     = ".corrupt-"
	corruptTimeLayout = "20060102T150405Z"
)

// SetAside renames a file that could not be parsed to a name made from at, so
// that nothing writes over it, and returns that name. It never replaces an
// existing file: a number is added to a name that is taken. perm is that of the
// file that reserves the name, until the rename replaces it.
func SetAside(path string, at time.Time, perm os.FileMode) (string, error) {
	return moveAside(path, path+CorruptSuffix+at.UTC().Format(corruptTimeLayout), perm)
}

// moveAside renames path to base, or to base with a number added.
func moveAside(path, base string, perm os.FileMode) (string, error) {
	name, err := reserveName(base, perm)
	if err != nil {
		return "", err
	}
	if err := os.Rename(path, name); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// reserveName creates an empty file under the first unused name derived from
// base, so that the rename over it cannot destroy anybody else's file.
func reserveName(base string, perm os.FileMode) (string, error) {
	name := base
	for i := 1; ; i++ {
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			return name, file.Close()
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}
