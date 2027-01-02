package proposal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

func TestNewStoreIsUnderTheConfigDir(t *testing.T) {
	if got := NewStore().dir; got != filepath.Join(config.ConfigDir(), dirName) {
		t.Errorf("dir = %s", got)
	}
}

func TestGetOfABadID(t *testing.T) {
	f := newFixture(t)
	f.write("outside/x.json", "{}")
	for _, id := range []string{"", "x", "../outside/x", strings.Repeat("a", 32), strings.Repeat("A", 32)} {
		_, err := f.store.Get(id)
		wantErr(t, err, ErrNotFound)
		_, err = f.store.Discard(id)
		wantErr(t, err, ErrNotFound)
		_, err = f.store.Apply(id, f.env())
		wantErr(t, err, ErrNotFound)
		_, err = f.store.Detail(id, f.env())
		wantErr(t, err, ErrNotFound)
	}
}

func TestDiscard(t *testing.T) {
	f := newFixture(t)
	p := f.create("", creation(PlaceClaudeMemory, ""))
	d, err := f.store.Discard(p.ID)
	if err != nil || d.Status != StatusDiscarded {
		t.Fatalf("discard: %+v, %v", d, err)
	}
	for _, step := range []func() error{
		func() error { _, err := f.store.Get(p.ID); return err },
		func() error { _, err := f.store.Discard(p.ID); return err },
		func() error { _, err := f.store.Apply(p.ID, f.env()); return err },
		func() error { _, err := f.store.Undo(p.ID, f.env()); return err },
	} {
		wantErr(t, step(), ErrNotFound)
	}
	f.holds(".claude/CLAUDE.md", "")
}

// tamper rewrites the stored proposal behind the store's back.
func (f *fixture) tamper(id string, change func(p *Proposal)) {
	f.t.Helper()
	path := filepath.Join(f.store.dir, id+fileExt)
	data, err := os.ReadFile(path)
	f.must(err)
	var p Proposal
	f.must(json.Unmarshal(data, &p))
	change(&p)
	data, err = json.Marshal(p)
	f.must(err)
	f.must(os.WriteFile(path, data, 0o600))
}

func TestTamperedProposals(t *testing.T) {
	tests := []struct {
		name string
		// applied says whether the proposal is applied first.
		applied bool
		change  func(f *fixture, p *Proposal)
		want    error
	}{
		{"another id", false, func(_ *fixture, p *Proposal) { p.ID = strings.Repeat("0", 32) }, ErrDamaged},
		{"an unknown status", false, func(_ *fixture, p *Proposal) { p.Status = "approved" }, ErrDamaged},
		{"a path that is not the file's", false, func(f *fixture, p *Proposal) {
			p.Changes[0].Path = f.path("outside/x.md")
		}, ErrDamaged},
		{"a relative path", false, func(_ *fixture, p *Proposal) { p.Changes[0].Path = "AGENTS.md" }, ErrDamaged},
		{"a path and its id elsewhere", false, func(f *fixture, p *Proposal) {
			p.Changes[0].Path, p.Changes[0].FileID = f.path("outside/x.md"), f.id("outside/x.md")
		}, ErrRefused},
		{"too many files", false, func(_ *fixture, p *Proposal) {
			for range MaxChanges {
				p.Changes = append(p.Changes, p.Changes[0])
			}
		}, ErrDamaged},
		{"no real file", false, func(_ *fixture, p *Proposal) { p.Changes[0].Real = "" }, ErrDamaged},
		{"another root", false, func(f *fixture, p *Proposal) { p.Changes[0].Root = f.path("code") }, ErrStale},
		{"another root for an undo", true, func(f *fixture, p *Proposal) { p.Changes[0].Root = f.path("code") }, ErrStale},
		{"a place elsewhere", false, func(f *fixture, p *Proposal) {
			was := p.Changes[0]
			p.Changes = []Change{creation(PlaceRepoAgents, "")}
			p.Changes[0].Real, p.Changes[0].Root = was.Real, was.Root
			p.Changes[0].Path = f.path("code/app/docs/AGENTS.md")
		}, ErrRefused},
		{"a copy elsewhere", true, func(_ *fixture, p *Proposal) {
			p.Changes[0].Old.Name = "../../outside/x.md"
		}, ErrDamaged},
		{"no copy", true, func(_ *fixture, p *Proposal) { p.Changes[0].Old = nil }, ErrDamaged},
		{"an undo elsewhere", true, func(f *fixture, p *Proposal) {
			p.Changes[0].Path, p.Changes[0].FileID = f.path("outside/x.md"), f.id("outside/x.md")
			p.Changes[0].Real = p.Changes[0].Path
		}, ErrRefused},
		{"an undo of a place elsewhere", true, func(f *fixture, p *Proposal) {
			was := p.Changes[0]
			p.Changes = []Change{creation(PlaceRepoAgents, "")}
			p.Changes[0].Real, p.Changes[0].Root = was.Real, was.Root
			p.Changes[0].Path = f.path("code/app/docs/AGENTS.md")
		}, ErrRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.write("outside/x.md", oldText)
			p := f.create(appID, f.change(agentsPath, newText))
			step := f.store.Apply
			if tt.applied {
				f.apply(p.ID)
				step = f.store.Undo
			}
			f.tamper(p.ID, func(p *Proposal) { tt.change(f, p) })
			_, err := step(p.ID, f.env())
			wantErr(t, err, tt.want)
			f.holds("outside/x.md", oldText)
			f.holds("code/app/docs/AGENTS.md", "")
		})
	}
}

func TestUnreadableRecords(t *testing.T) {
	f := newFixture(t)
	good := f.create("", creation(PlaceClaudeMemory, ""))
	id := strings.Repeat("0", 32)
	path := filepath.Join(f.store.dir, id+fileExt)
	for name, write := range map[string]func() error{
		"not JSON":    func() error { return os.WriteFile(path, []byte("{"), 0o600) },
		"too large":   func() error { f.must(os.WriteFile(path, nil, 0o600)); return os.Truncate(path, maxRecordBytes+1) },
		"a directory": func() error { return os.Mkdir(path, 0o700) },
		"a link":      func() error { return os.Symlink(good.ID+fileExt, path) },
	} {
		f.must(write())
		_, err := f.store.Get(id)
		wantErr(t, err, ErrDamaged)
		list, err := f.store.List(f.env())
		if len(list) != 1 || list[0].ID != good.ID || err == nil {
			t.Errorf("%s: list = %+v, %v", name, list, err)
		}
		f.must(os.Remove(path))
	}
}

// Two requests to apply one proposal: one of them does.
func TestConcurrentApplies(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", oldText)
	p := f.create("", f.change(".claude/CLAUDE.md", newText))
	env := f.env()
	env.Rebuild = nil
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { _, errs[i] = f.store.Apply(p.ID, env) })
	}
	wg.Wait()
	applied := 0
	for _, err := range errs {
		if err == nil {
			applied++
		}
	}
	if applied != 1 {
		t.Errorf("%d applied: %v", applied, errs)
	}
	f.holds(".claude/CLAUDE.md", newText)
	f.undo(p.ID)
}

// unfinished applies a proposal for the user's CLAUDE.md, and leaves its record as
// an interrupted write would.
func (f *fixture) unfinished() Proposal {
	f.t.Helper()
	f.write(".claude/CLAUDE.md", oldText)
	p := f.create("", f.change(".claude/CLAUDE.md", newText))
	f.apply(p.ID)
	f.tamper(p.ID, func(p *Proposal) { p.Status = StatusUnfinished })
	p, err := f.store.Get(p.ID)
	f.must(err)
	return p
}

// An unfinished proposal whose files have all been edited since can be neither
// applied nor undone. It can be given up, which keeps the old texts.
func TestDiscardOfAnUnfinishedProposal(t *testing.T) {
	f := newFixture(t)
	p := f.unfinished()
	f.write(".claude/CLAUDE.md", "Edited since.\n")
	temp := ".claude/" + tempName(p.ID, 0)
	f.write(temp, newText)
	for _, step := range []func(string, Env) (Proposal, error){f.store.Apply, f.store.Undo} {
		if _, err := step(p.ID, f.env()); err == nil {
			t.Error("it was written")
		}
	}
	f.write(temp, newText)

	got, err := f.store.Discard(p.ID)
	if err != nil || got.Status != StatusDiscarded {
		t.Fatalf("discard: %s, %v", got.Status, err)
	}
	f.holds(".claude/CLAUDE.md", "Edited since.\n")
	f.noLeftovers()
	d, err := f.store.Detail(p.ID, f.env())
	f.must(err)
	c := d.Changes[0]
	if d.Problem != "" || c.Problem != "" || len(f.copies()) != 1 || c.CopyPath == "" {
		t.Errorf("detail = %+v, copies = %q", d, f.copies())
	}
	if !strings.Contains(c.Diff, "-Be brief.") {
		t.Errorf("diff = %q", c.Diff)
	}
	_, err = f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStatus)
}

// The proposals that may hold the only copy of an old text go after all the rest,
// however old they are (W-7).
func TestW7_UnfinishedAreKeptLongest(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(f *fixture, id string)
	}{
		{"unfinished", func(*fixture, string) {}},
		{"discarded while unfinished", func(f *fixture, id string) {
			_, err := f.store.Discard(id)
			f.must(err)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			kept := f.unfinished()
			tt.setUp(f, kept.ID)
			open := f.create("", creation(PlaceClaudeRule, "x"))
			oldest := open.ID
			for i := range MaxStored - 2 {
				open.ID, open.CreatedAt = newID(), open.CreatedAt.Add(time.Duration(i+1))
				f.must(f.store.save(&open))
			}
			f.create("", creation(PlaceClaudeRule, "x"))
			_, err := f.store.Get(oldest)
			wantErr(t, err, ErrNotFound)
			if _, err := f.store.Get(kept.ID); err != nil || len(f.copies()) != 1 {
				t.Errorf("the oldest: %v, copies = %q", err, f.copies())
			}
		})
	}
}
