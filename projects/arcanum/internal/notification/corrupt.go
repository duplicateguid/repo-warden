package notification

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

const (
	corruptSuffix     = ".corrupt-"
	corruptTimeLayout = "20060102T150405Z"
)

// discardCorrupt moves a file that could not be parsed out of the way and starts
// the store empty. If the file cannot be moved, the store stays unloaded so that
// nothing writes over it.
func (s *Store) discardCorrupt(parseErr error) error {
	aside, err := moveAside(s.path, s.path+corruptSuffix+s.now().UTC().Format(corruptTimeLayout))
	if err != nil {
		return errors.Join(parseErr, fmt.Errorf("moving it aside: %w", err))
	}
	s.items = nil
	s.loaded = true
	s.logf("%v; moved it to %s and started an empty list", parseErr, aside)
	return nil
}

// moveAside renames path to base, or to base with a number added if that name is
// taken, and returns the name used. It never replaces an existing file.
func moveAside(path, base string) (string, error) {
	name, err := reserveName(base)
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
func reserveName(base string) (string, error) {
	name := base
	for i := 1; ; i++ {
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, storeFilePerm)
		if err == nil {
			return name, file.Close()
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}
