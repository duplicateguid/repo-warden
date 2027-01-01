package proposal

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

// makeRoom deletes proposals until one more can be stored (W-7), in the order of
// keepRank and then the oldest first. One whose file cannot be read is kept,
// since it may be the only record of an old text. What can no longer be undone
// is noted, for UndoLost, before it is deleted.
func (s *Store) makeRoom() error {
	stored, damaged, err := s.all()
	if err != nil {
		return err
	}
	unreadable := 0
	for id, damage := range damaged {
		if errors.Is(damage, errUnreadable) {
			unreadable++
			continue
		}
		stored = append(stored, Proposal{ID: id, Status: statusUnknown, CreatedAt: s.modTime(id)})
	}
	slices.SortStableFunc(stored, func(a, b Proposal) int {
		return cmp.Or(s.keepRank(&a)-s.keepRank(&b), a.CreatedAt.Compare(b.CreatedAt))
	})
	excess := max(0, len(stored)+unreadable-MaxStored+1)
	if excess > len(stored) {
		return fmt.Errorf("no room for another proposal: %d stored ones cannot be read", unreadable)
	}
	if err := s.noteLost(stored[:excess]); err != nil {
		return fmt.Errorf("no room for another proposal: %w", err)
	}
	for _, p := range stored[:excess] {
		if err := s.delete(p.ID); err != nil {
			return err
		}
	}
	return nil
}

// modTime is when the proposal's file was written, or the zero time.
func (s *Store) modTime(id string) time.Time {
	path, err := s.path(id)
	if err != nil {
		return time.Time{}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// The ranks of keepRank, from the first to make room to the last.
const (
	rankDiscarded = iota
	rankUndone
	rankOpen
	rankApplied
	rankUnfinished
)

// keepRank orders proposals by how long they are kept: those that are not
// applied go first. One that was discarded while unfinished is kept as long as an
// unfinished one: its copies can be the only ones of the old texts. A damaged one
// that has copies may have been applied, and is kept as long as one that was.
func (s *Store) keepRank(p *Proposal) int {
	switch p.Status {
	case StatusDiscarded:
		if p.holdsCopies() {
			return rankUnfinished
		}
		return rankDiscarded
	case StatusUndone:
		return rankUndone
	case StatusOpen:
		return rankOpen
	case StatusApplied:
		return rankApplied
	case StatusUnfinished:
		return rankUnfinished
	case statusUnknown:
		if s.copies.has(p.ID) {
			return rankApplied
		}
		return rankOpen
	}
	return rankUnfinished
}

func (s *Store) delete(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	if err := ignoreMissing(os.Remove(path)); err != nil {
		return err
	}
	return s.copies.drop(id)
}
