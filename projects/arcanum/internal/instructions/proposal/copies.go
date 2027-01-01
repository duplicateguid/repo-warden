package proposal

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
)

const (
	dirPerm        = 0o700
	filePerm       = 0o600
	copyTimeLayout = "20060102T150405Z"
	copySuffix     = ".txt"
)

var copyPattern = regexp.MustCompile(`^\d{8}T\d{6}Z-([0-9a-f]{32})-\d\.txt$`)

// isCopyOf reports whether name is one that a copy made for the proposal has.
func isCopyOf(name, id string) bool {
	match := copyPattern.FindStringSubmatch(name)
	return match != nil && match[1] == id
}

// copies is the directory that holds the texts that were replaced (W-4). It is
// not beside the files: a copy there could be loaded as a rule, and would show in
// the status of a repository.
type copies struct{ dir string }

func (c copies) path(name string) string { return filepath.Join(c.dir, name) }

// save keeps what the step is about to replace, and notes it in its change.
func (c copies) save(s *step, id string, index int, now time.Time) error {
	if s.op.from.kind == kindAbsent {
		return nil
	}
	if err := os.MkdirAll(c.dir, dirPerm); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%s-%d%s", now.UTC().Format(copyTimeLayout), id, index, copySuffix)
	if err := atomicfile.Write(c.path(name), s.old.data, filePerm); err != nil {
		return err
	}
	s.change.Old = &Copy{Name: name, Mode: modeOf(s.old.mode)}
	return nil
}

// read returns the copy of the text that the change replaced, if it is still that
// text.
func (c copies) read(change *Change) ([]byte, error) {
	if change.Old == nil {
		return nil, fmt.Errorf("%w: it names no copy of the old text", ErrDamaged)
	}
	data, err := readBounded(c.path(change.Old.Name), MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: the copy of the old text: %w", ErrDamaged, err)
	}
	if HashOf(data) != change.OldHash {
		return nil, fmt.Errorf("%w: the copy of the old text was changed", ErrDamaged)
	}
	return data, nil
}

// has reports whether there is a copy made for the proposal, or may be one: the
// directory cannot be read.
func (c copies) has(id string) bool {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return ignoreMissing(err) != nil
	}
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return isCopyOf(e.Name(), id) })
}

// drop deletes the copies made for the proposal.
func (c copies) drop(id string) error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return ignoreMissing(err)
	}
	for _, entry := range entries {
		if !isCopyOf(entry.Name(), id) {
			continue
		}
		if err := ignoreMissing(os.Remove(c.path(entry.Name()))); err != nil {
			return err
		}
	}
	return nil
}

func modeOf(mode fs.FileMode) uint32 { return uint32(mode.Perm()) }
