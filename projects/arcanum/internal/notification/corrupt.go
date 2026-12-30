package notification

import (
	"errors"
	"fmt"

	"udit.ca/arcanum/internal/atomicfile"
)

// discardCorrupt moves a file that could not be parsed out of the way and starts
// the store empty. If the file cannot be moved, the store stays unloaded so that
// nothing writes over it.
func (s *Store) discardCorrupt(parseErr error) error {
	aside, err := atomicfile.SetAside(s.path, s.now(), storeFilePerm)
	if err != nil {
		return errors.Join(parseErr, fmt.Errorf("moving it aside: %w", err))
	}
	s.items = nil
	s.loaded = true
	s.logf("%v; moved it to %s and started an empty list", parseErr, aside)
	return nil
}
