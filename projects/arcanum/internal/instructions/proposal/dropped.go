package proposal

import (
	"slices"
	"time"
)

// droppedName is the file, beside the records, that notes the drafts that were
// deleted because their files changed. Its name is that of no record.
const droppedName = "dropped.json"

// Dropped is an agent's draft that was deleted, since its files changed or went
// and it could not be applied any more.
type Dropped struct {
	ID string `json:"id"`
	// RepoID is the repository of its files, and empty for the user's own.
	RepoID    string        `json:"repoId"`
	DroppedAt time.Time     `json:"droppedAt"`
	Files     []SummaryFile `json:"files"`
}

// Dropped returns the notices of deleted drafts, the last one first. Each is kept
// until DismissDropped, or until MaxLost newer ones have come.
func (s *Store) Dropped(env Env) ([]Dropped, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dropped, err := readNote[Dropped](s, droppedName)
	for i := range dropped {
		env.displayAll(dropped[i].Files)
	}
	return dropped, err
}

// DismissDropped forgets the notice of the draft with the ID, if there is one.
func (s *Store) DismissDropped(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dropped, err := readNote[Dropped](s, droppedName)
	if err != nil {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(dropped), func(d Dropped) bool { return d.ID == id })
	if len(left) == len(dropped) {
		return nil
	}
	return writeNote(s, droppedName, left)
}

// noteDropped adds the drafts among the deleted proposals to the notices. Notices
// that cannot be read are replaced. The caller holds mu.
func (s *Store) noteDropped(deleted []Proposal) error {
	var added []Dropped
	for i := range deleted {
		p := &deleted[i]
		if p.Status != StatusOpen || p.isPreview() {
			continue
		}
		added = append(added, Dropped{ID: p.ID, RepoID: p.RepoID, DroppedAt: s.now(), Files: p.files()})
	}
	if len(added) == 0 {
		return nil
	}
	before, _ := readNote[Dropped](s, droppedName)
	return writeNote(s, droppedName, append(added, before...))
}
