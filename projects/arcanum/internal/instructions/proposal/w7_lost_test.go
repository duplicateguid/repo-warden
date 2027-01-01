package proposal

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// full stores copies of the proposal, each with a new ID and a later time, until
// count are stored, and returns their IDs, the oldest first.
func (f *fixture) full(like Proposal, count int) []string {
	f.t.Helper()
	stored, damaged, err := f.store.all()
	f.must(err)
	var ids []string
	for i := range count - len(stored) - len(damaged) {
		p := like
		p.ID, p.CreatedAt = newID(), like.CreatedAt.Add(time.Duration(i+1)*time.Second)
		f.must(f.store.save(&p))
		ids = append(ids, p.ID)
	}
	return ids
}

// lost returns what a store that was just started says was lost.
func (f *fixture) lost() []LostUndo {
	f.t.Helper()
	lost, err := NewStoreWithDir(f.store.dir).UndoLost(f.env())
	f.must(err)
	if lost == nil {
		f.t.Error("the list is null")
	}
	return lost
}

func (f *fixture) isGone(id string) {
	f.t.Helper()
	_, err := f.store.Get(id)
	wantErr(f.t, err, ErrNotFound)
}

func (f *fixture) isKept(id string) {
	f.t.Helper()
	if _, err := f.store.Get(id); err != nil {
		f.t.Errorf("%s: %v", id, err)
	}
}

// applied is an applied proposal of the user's CLAUDE.md, with a copy.
func (f *fixture) applied() Proposal {
	f.t.Helper()
	f.write(".claude/CLAUDE.md", oldText)
	p := f.create("", f.change(".claude/CLAUDE.md", newText))
	f.apply(p.ID)
	p, err := f.store.Get(p.ID)
	f.must(err)
	return p
}

func TestW7_OpenOnesGoBeforeAnOlderAppliedOne(t *testing.T) {
	t.Skip("deferred: instructions-ux")
	f := newFixture(t)
	applied := f.applied()
	open := f.create("", creation(PlaceClaudeRule, "x"))
	others := f.full(open, MaxStored)

	f.create("", creation(PlaceClaudeRule, "x"))
	f.isKept(applied.ID)
	f.isGone(open.ID)
	f.isKept(others[0])
	if lost := f.lost(); len(lost) != 0 || len(f.copies()) != 1 {
		t.Errorf("lost = %+v, copies = %q", lost, f.copies())
	}
}

func TestW7_TheListSaysThatAnAppliedOneWent(t *testing.T) {
	f := newFixture(t)
	oldest := f.applied()
	like := oldest
	like.Changes = []Change{oldest.Changes[0]}
	like.Changes[0].Old = nil // a copy is its own proposal's
	others := f.full(like, MaxStored)

	f.create("", creation(PlaceClaudeRule, "x"))
	f.isGone(oldest.ID)
	f.isKept(others[0])
	lost := f.lost()
	want := SummaryFile{"~/.claude/CLAUDE.md", ActionChange}
	if len(lost) != 1 || lost[0].ID != oldest.ID || lost[0].DroppedAt.IsZero() ||
		len(lost[0].Files) != 1 || lost[0].Files[0] != want {
		t.Errorf("lost = %+v", lost)
	}
	if len(f.copies()) != 0 {
		t.Errorf("copies = %q", f.copies())
	}
}

// Each of these loses an undo, or the only copy of an old text, when it is the
// one to go.
func TestW7_WhatIsNotedAsLost(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(f *fixture) (id string, like Proposal)
		files int
	}{
		{"unfinished", func(f *fixture) (string, Proposal) {
			p := f.unfinished()
			p, err := f.store.Get(p.ID)
			f.must(err)
			like := p
			like.Changes = append([]Change(nil), p.Changes...)
			for i := range like.Changes {
				like.Changes[i].Old = nil
			}
			return p.ID, like
		}, 1},
		{"damaged with copies", func(f *fixture) (string, Proposal) {
			p := f.applied()
			path := filepath.Join(f.store.dir, p.ID+fileExt)
			f.must(os.WriteFile(path, []byte("{"), filePerm))
			at := p.CreatedAt.Add(-time.Hour)
			f.must(os.Chtimes(path, at, at))
			id := p.ID
			p.Changes[0].Old = nil
			return id, p
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			id, like := tt.setUp(f)
			f.full(like, MaxStored)
			f.create("", creation(PlaceClaudeRule, "x"))
			f.isGone(id)
			if lost := f.lost(); len(lost) != 1 || lost[0].ID != id || len(lost[0].Files) != tt.files {
				t.Errorf("lost = %+v", lost)
			}
		})
	}
}

// open goes before a damaged one that has copies.
func TestW7_ADamagedOneWithCopiesOutlastsOpenOnes(t *testing.T) {
	f := newFixture(t)
	damaged := f.applied()
	f.must(os.WriteFile(filepath.Join(f.store.dir, damaged.ID+fileExt), []byte("{"), filePerm))
	open := f.create("", creation(PlaceClaudeRule, "x"))
	f.full(open, MaxStored)
	f.create("", creation(PlaceClaudeRule, "x"))
	f.isGone(open.ID)
	if _, err := os.Lstat(filepath.Join(f.store.dir, damaged.ID+fileExt)); err != nil || len(f.lost()) != 0 {
		t.Errorf("the damaged one: %v, lost = %+v", err, f.lost())
	}
}

func TestW7_TheNoteOfWhatIsLost(t *testing.T) {
	f := newFixture(t)
	applied := f.applied()
	applied.Changes[0].Old = nil
	ids := f.full(applied, MaxStored)
	note := filepath.Join(f.store.dir, lostName)

	// What cannot be noted is not deleted.
	f.must(os.Mkdir(note, dirPerm))
	_, err := f.store.Create(draft("", creation(PlaceClaudeRule, "x")), f.env())
	if err == nil {
		t.Error("it was stored")
	}
	f.isKept(applied.ID)
	if lost, err := f.store.UndoLost(f.env()); err == nil || lost == nil || len(lost) != 0 {
		t.Errorf("lost = %+v, %v", lost, err)
	}

	// A damaged note is replaced.
	f.must(os.Remove(note))
	f.must(os.WriteFile(note, []byte("{"), filePerm))
	f.create("", creation(PlaceClaudeRule, "x"))
	if lost := f.lost(); len(lost) != 1 || lost[0].ID != applied.ID {
		t.Errorf("lost = %+v", lost)
	}

	// Only the last MaxLost are named, the last one first. The new ones are
	// stored as applied ones, so that only those make room.
	for i := range MaxLost + 1 {
		p := f.create("", creation(PlaceClaudeRule, "x"))
		p.Status = StatusApplied
		p.CreatedAt = applied.CreatedAt.Add(time.Duration(MaxStored+i) * time.Second)
		f.must(f.store.save(&p))
	}
	lost := f.lost()
	if len(lost) != MaxLost {
		t.Fatalf("%d entries", len(lost))
	}
	for i := range MaxLost - 1 {
		if lost[i].DroppedAt.Before(lost[i+1].DroppedAt) {
			t.Errorf("entry %d is older than the next", i)
		}
	}
	if lost[0].ID == ids[0] || lost[MaxLost-1].ID == applied.ID {
		t.Errorf("lost = %+v", lost)
	}
}
