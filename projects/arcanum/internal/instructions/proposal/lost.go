package proposal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
)

const (
	// lostName is the file, beside the records, that notes what can no longer be
	// undone. Its name is that of no record.
	lostName = "undo-lost.json"
	// MaxLost is how many proposals that can no longer be undone are named.
	MaxLost = 20
	// maxNoteBytes is the largest note that is read: MaxLost entries of MaxChanges
	// paths, six bytes of JSON for one of a path.
	maxNoteBytes = 6*MaxLost*(MaxChanges+1)*maxPathBytes + 1<<20
)

// LostUndo is a proposal that was deleted to make room while its writes could be
// undone. It can no longer be undone, and the copies of the texts it replaced are
// gone with it.
type LostUndo struct {
	ID string `json:"id"`
	// CreatedAt is when it was made, and DroppedAt when it was deleted.
	CreatedAt time.Time `json:"createdAt"`
	DroppedAt time.Time `json:"droppedAt"`
	// Files are those of it, and are empty when its record was damaged.
	Files []SummaryFile `json:"files"`
}

// UndoLost returns the proposals whose undo was lost to make room, the last one
// first. Those are the applied and the unfinished ones, the ones discarded while
// unfinished, and damaged ones that had copies. An entry is kept until MaxLost
// newer ones have come, across restarts.
func (s *Store) UndoLost(env Env) ([]LostUndo, error) {
	lost, err := readNote[LostUndo](s, lostName)
	for i := range lost {
		env.displayAll(lost[i].Files)
	}
	return lost, err
}

// displayAll shortens the paths for the user.
func (e Env) displayAll(files []SummaryFile) {
	for i := range files {
		files[i].Path = e.Display(files[i].Path)
	}
}

// readNote returns the entries of a note beside the records, with the paths as
// they are, which is empty when there is none or it cannot be read.
func readNote[T any](s *Store, name string) ([]T, error) {
	entries := []T{}
	data, err := readBounded(filepath.Join(s.dir, name), maxNoteBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return entries, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &entries)
	}
	if err != nil {
		return []T{}, fmt.Errorf("%w: the note %s: %w", ErrDamaged, name, err)
	}
	if entries == nil {
		return []T{}, nil
	}
	return entries, nil
}

// writeNote stores the first MaxLost entries of a note, the last one to come first.
func writeNote[T any](s *Store, name string, entries []T) error {
	data, err := json.Marshal(entries[:min(len(entries), MaxLost)])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(s.dir, name), data, filePerm)
}

// noteLost adds to the note those of the proposals, which are about to be
// deleted, whose undo goes with them. A note that cannot be read is replaced,
// since keeping it would end the storing of proposals.
func (s *Store) noteLost(dropped []Proposal) error {
	var added []LostUndo
	for i := range dropped {
		p := &dropped[i]
		if s.keepRank(p) < rankApplied {
			continue
		}
		entry := LostUndo{ID: p.ID, CreatedAt: p.CreatedAt, DroppedAt: s.now(), Files: p.files()}
		added = append(added, entry)
	}
	if len(added) == 0 {
		return nil
	}
	lost, _ := readNote[LostUndo](s, lostName)
	// One that could not be deleted the last time is noted already.
	lost = slices.DeleteFunc(lost, func(old LostUndo) bool {
		return slices.ContainsFunc(added, func(e LostUndo) bool { return e.ID == old.ID })
	})
	slices.Reverse(added) // the last one to go comes first
	return writeNote(s, lostName, append(added, lost...))
}
