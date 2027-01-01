package proposal

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// How long a proposal that waits is kept:
//
//   - A preview is a fix that Arcanum works out itself. It exists only while its
//     diff is open: at most one is kept, and no list has it.
//   - A draft is an agent's. At most one waits for a file or a finding.
//   - What can no longer be applied is deleted, not shown as ready.

// isPreview reports whether the proposal is a fix with no agent that waits.
func (p *Proposal) isPreview() bool {
	return p.Status == StatusOpen && (p.Pass == string(FixRemove) || p.Pass == string(FixMigrate))
}

// touches reports whether one of the proposal's files is one of the other's.
func (p *Proposal) touches(other *Proposal) bool {
	return slices.ContainsFunc(p.Changes, func(c Change) bool {
		return slices.ContainsFunc(other.Changes, func(o Change) bool { return o.Real == c.Real })
	})
}

// replaces reports whether the proposal p, which is new, takes the place of old.
func (p *Proposal) replaces(old *Proposal) bool {
	switch {
	case old.Status != StatusOpen || old.ID == p.ID:
		return false
	case p.isPreview() || old.isPreview():
		return p.isPreview() && old.isPreview()
	}
	return p.FindingID != "" && p.FindingID == old.FindingID || p.touches(old)
}

// deleteThose deletes the stored proposals that chosen picks, and returns them.
// The caller holds mu. One that cannot be read is never picked.
func (s *Store) deleteThose(chosen func(p *Proposal) bool) (deleted []Proposal, err error) {
	stored, _, err := s.all()
	if err != nil {
		return nil, err
	}
	for i := range stored {
		if !chosen(&stored[i]) {
			continue
		}
		if failed := s.delete(stored[i].ID); failed != nil {
			err = errors.Join(err, failed)
			continue
		}
		deleted = append(deleted, stored[i])
	}
	return deleted, err
}

// dropTouching deletes what waits for one of the files that p has just written.
// The caller holds mu.
func (s *Store) dropTouching(p *Proposal) error {
	_, err := s.deleteThose(func(other *Proposal) bool {
		return other.Status == StatusOpen && other.ID != p.ID && other.touches(p)
	})
	return err
}

// DropWaiting deletes every proposal that waits for the user and changes a file
// in the checkout of the repository with the ID, also one of the user's own files
// that is linked into it. It returns how many of them were an agent's drafts.
// Applied and unfinished ones stay, and nothing is noted for Dropped: the caller
// has told the user.
func (s *Store) DropWaiting(repoID string, env Env) (drafts int, err error) {
	a := env.area()
	s.mu.Lock()
	defer s.mu.Unlock()
	deleted, err := s.deleteThose(func(p *Proposal) bool {
		return p.Status == StatusOpen && (p.RepoID == repoID || slices.ContainsFunc(p.Changes, func(c Change) bool {
			in, ok := a.checkoutOf(c.Real)
			return ok && in.id == repoID
		}))
	})
	for i := range deleted {
		if !deleted[i].isPreview() {
			drafts++
		}
	}
	return drafts, err
}

// Tidy deletes what the list has no place for: the drafts and previews that can
// no longer be applied, any preview but the newest, and what was discarded before
// anything was written. The drafts among them are noted for Dropped. No copy of a
// text that was replaced goes.
func (s *Store) Tidy(env Env) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := env.area()
	previewSeen := false // the newest comes first
	deleted, err := s.deleteThose(func(p *Proposal) bool {
		if p.Status == StatusDiscarded {
			return !p.holdsCopies()
		}
		if p.Status != StatusOpen {
			return false
		}
		if p.isPreview() {
			if previewSeen {
				return true
			}
			previewSeen = true
		}
		return s.isSpent(a, p.ID)
	})
	return errors.Join(err, s.noteDropped(deleted))
}

// isSpent reports whether the open proposal can no longer be applied. One that only
// failed to be looked at, or whose files the report may lack because it was cut
// short, is not.
func (s *Store) isSpent(a *area, id string) bool {
	p, err := s.Get(id) // with its texts
	if err != nil {
		return false
	}
	err = s.next(a, &p)
	switch {
	case errors.Is(err, ErrStale):
		return true
	case errors.Is(err, ErrRefused):
		return !a.env.cutShort(p.RepoID) || slices.ContainsFunc(p.Changes, isGone)
	}
	return false
}

// isGone reports whether the file that the change is made to is not there any more.
func isGone(c Change) bool {
	_, err := os.Lstat(c.Path)
	return c.Place == "" && errors.Is(err, fs.ErrNotExist)
}

// cutShort reports whether the report was not looked through in full where the
// files of a proposal for the repository are, or for the user's own if it is empty.
func (e Env) cutShort(repoID string) bool {
	if repoID == "" {
		return e.Report.UserPartial
	}
	for _, repo := range e.Report.Repos {
		if repo.RepoID == repoID {
			return repo.Partial
		}
	}
	return false
}

// isListed reports whether the proposal is one for the user to see: one that waits
// and is no preview, one that was written, or one that was given up half-way.
func (p *Proposal) isListed() bool {
	switch p.Status {
	case StatusOpen:
		return !p.isPreview()
	case StatusApplied, StatusUnfinished:
		return true
	case StatusDiscarded:
		return p.holdsCopies()
	case StatusUndone:
		return false
	}
	return false
}

// laterApplied reports whether one of the files of the applied proposal was written
// again by a later one, which is then the one to undo.
func laterApplied(p *Proposal, stored []Proposal) bool {
	return slices.ContainsFunc(stored, func(other Proposal) bool {
		return other.Status == StatusApplied && other.ID != p.ID &&
			other.ChangedAt.After(p.ChangedAt) && other.touches(p)
	})
}

// undoable reports whether the applied proposal can be undone as the files are.
func (s *Store) undoable(a *area, p *Proposal, stored []Proposal) bool {
	if p.Status != StatusApplied || laterApplied(p, stored) {
		return false
	}
	whole, err := s.Get(p.ID) // with its texts
	return err == nil && s.next(a, &whole) == nil
}
