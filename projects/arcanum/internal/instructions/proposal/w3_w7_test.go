package proposal

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/instructions"
)

const claudePath = "code/app/CLAUDE.md"

func TestW3_NothingStaleIsWritten(t *testing.T) {
	stale := map[string]func(f *fixture){
		"changed":     func(f *fixture) { f.write(claudePath, "Mine.\n") },
		"gone":        func(f *fixture) { f.remove(claudePath) },
		"made by now": func(f *fixture) { f.write(agentsPath, "Mine.\n") },
	}
	for name, change := range stale {
		for _, when := range []string{"before", "during"} {
			t.Run(name+" "+when, func(t *testing.T) {
				f := newFixture(t)
				f.write(claudePath, oldText)
				f.write("code/app/docs/AGENTS.md", oldText)
				p := f.create(appID, f.change("code/app/docs/AGENTS.md", newText),
					f.removal(claudePath), creation(PlaceRepoAgents, ""))
				env := f.env()
				if when == "before" {
					change(f)
				} else {
					// The first file is written by then, and has to be put back.
					f.store.beforeWrite = func(i int) {
						if i == 1 {
							change(f)
						}
					}
				}
				_, err := f.store.Apply(p.ID, env)
				wantErr(t, err, ErrStale)
				f.holds("code/app/docs/AGENTS.md", oldText)
				if name == "made by now" {
					f.holds(claudePath, oldText)
					f.holds(agentsPath, "Mine.\n")
				}
				f.status(p.ID, StatusOpen)
				f.noLeftovers()
				if left := f.copies(); len(left) != 0 {
					t.Errorf("copies left: %q", left)
				}
			})
		}
	}
}

func TestW3_DraftsForAnotherText(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, "Mine.\n")
	_, err := f.store.Create(draft(appID, f.change(agentsPath, newText)), f.env())
	wantErr(t, err, ErrStale)
	_, err = f.store.Create(draft(appID, creation(PlaceRepoAgents, "")), f.env())
	wantErr(t, err, ErrStale)
	f.write(agentsPath, oldText)
	_, err = f.store.Create(draft(appID, f.change(agentsPath, oldText)), f.env())
	wantErr(t, err, ErrRefused)
}

func TestW3_TwoChangesToOneFile(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.link("AGENTS.md", claudePath)
	_, err := f.store.Create(draft(appID, f.change(agentsPath, newText), f.change(claudePath, "x")), f.env())
	wantErr(t, err, ErrRefused)
}

// A write that cannot be taken back, since its file was changed at once, leaves the
// proposal unfinished, with the copy, and the other files as they were.
func TestW3_RollbackThatFails(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.write(claudePath, oldText)
	f.write("code/app/docs/AGENTS.md", oldText)
	p := f.create(appID, f.change(agentsPath, newText), f.change(claudePath, newText), f.removal("code/app/docs/AGENTS.md"))
	f.store.beforeWrite = func(i int) {
		if i == 2 {
			f.write(claudePath, "Mine.\n")
			f.write("code/app/docs/AGENTS.md", "Mine too.\n")
		}
	}
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.store.beforeWrite = nil
	f.holds(agentsPath, oldText)
	f.holds(claudePath, "Mine.\n")
	f.status(p.ID, StatusUnfinished)
	if len(f.copies()) != 3 {
		t.Errorf("copies = %q", f.copies())
	}
	_, err = f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStale)
	// Once the user has put the texts back, undoing finds nothing left to do.
	f.write(claudePath, oldText)
	f.write("code/app/docs/AGENTS.md", oldText)
	f.undo(p.ID)
}

func TestW4_EveryWriteCanBeUndone(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.write(claudePath, oldText)
	f.must(os.Chmod(f.path(agentsPath), 0o600))
	f.must(os.Chmod(f.path(claudePath), 0o640))
	p := f.create(appID, f.change(agentsPath, newText), f.removal(claudePath))
	f.apply(p.ID)
	f.holds(agentsPath, newText)
	f.holds(claudePath, "")
	f.mode(agentsPath, 0o600)

	copies := f.copies()
	if len(copies) != 2 {
		t.Fatalf("copies = %q", copies)
	}
	for _, path := range copies {
		data, err := os.ReadFile(path)
		f.must(err)
		info, err := os.Stat(path)
		f.must(err)
		if string(data) != oldText || info.Mode().Perm() != 0o600 {
			t.Errorf("%s holds %q, mode %v", path, data, info.Mode())
		}
		if !strings.HasPrefix(filepath.Base(path), time.Now().UTC().Format("2006")) {
			t.Errorf("%s has no date", path)
		}
	}

	f.undo(p.ID)
	f.holds(agentsPath, oldText)
	f.holds(claudePath, oldText)
	f.mode(agentsPath, 0o600)
	f.mode(claudePath, 0o640)
	_, err := f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStatus)
}

func (f *fixture) mode(rel string, want os.FileMode) {
	f.t.Helper()
	info, err := os.Stat(f.path(rel))
	f.must(err)
	if info.Mode().Perm() != want {
		f.t.Errorf("%s has mode %v, want %v", rel, info.Mode().Perm(), want)
	}
}

func TestW4_NoUndoOfAChangedFile(t *testing.T) {
	for name, change := range map[string]func(f *fixture){
		"edited":                   func(f *fixture) { f.write(agentsPath, newText+"Mine.\n") },
		"deleted":                  func(f *fixture) { f.remove(agentsPath) },
		"back by hand":             func(f *fixture) { f.write(agentsPath, oldText) },
		"the removed one is there": func(f *fixture) { f.write(claudePath, "Mine.\n") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.write(claudePath, oldText)
			f.write("code/app/docs/AGENTS.md", oldText)
			p := f.create(appID, f.change(agentsPath, newText), f.removal(claudePath), f.change("code/app/docs/AGENTS.md", newText))
			f.apply(p.ID)
			change(f)
			_, err := f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrStale)
			f.holds("code/app/docs/AGENTS.md", newText)
			f.status(p.ID, StatusApplied)
		})
	}
}

// An undo that fails half way leaves all as it was applied.
func TestW4_UndoIsAllOrNothing(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.write(claudePath, oldText)
	p := f.create(appID, f.change(agentsPath, newText), f.change(claudePath, newText))
	f.apply(p.ID)
	f.store.beforeWrite = func(i int) {
		if i == 1 {
			f.write(agentsPath, "Mine.\n")
		}
	}
	_, err := f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds(claudePath, newText)
	f.status(p.ID, StatusApplied)
	if len(f.copies()) != 2 {
		t.Errorf("copies = %q", f.copies())
	}
}

// The process ended after the first of two writes.
func TestW4_UndoOfAnInterruptedApply(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.write(claudePath, oldText)
	p := f.create(appID, f.change(agentsPath, newText), f.removal(claudePath))
	f.store.beforeWrite = func(i int) {
		if i == 1 {
			panic("killed")
		}
	}
	func() {
		defer func() { _ = recover() }()
		_, _ = f.store.Apply(p.ID, f.env())
	}()
	f.holds(agentsPath, newText)
	f.status(p.ID, StatusUnfinished)
	f.store = NewStoreWithDir(f.store.dir)
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStatus)
	f.undo(p.ID)
	f.holds(agentsPath, oldText)
	f.holds(claudePath, oldText)
}

func TestW4_NothingIsWrittenWithoutACopy(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.write("state/copies", "in the way")
	if _, err := f.store.Apply(p.ID, f.env()); err == nil {
		t.Error("it was applied")
	}
	f.holds(agentsPath, oldText)
	f.status(p.ID, StatusOpen)
}

func TestW4_DamagedCopies(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"changed": func(path string) error { return os.WriteFile(path, []byte(secret), 0o600) },
		"deleted": os.Remove,
		"a link": func(path string) error {
			return errors.Join(os.Remove(path), os.Symlink("/etc/hostname", path))
		},
		"too large": func(path string) error { return os.Truncate(path, MaxFileBytes+1) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			p := f.create(appID, f.change(agentsPath, newText))
			f.apply(p.ID)
			f.must(damage(f.copies()[0]))
			_, err := f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrDamaged)
			f.holds(agentsPath, newText)
			d, err := f.store.Detail(p.ID, f.env())
			f.must(err)
			if d.Problem == "" || d.Changes[0].Problem == "" || d.Changes[0].Diff != "" {
				t.Errorf("detail = %+v", d)
			}
		})
	}
}

func TestW5_RisksAreShownBeforeApproval(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	token := "ghp_" + strings.Repeat("a1", 18)
	f.write(claudePath, oldText)
	p := f.create(appID, f.change(agentsPath, oldText+"token "+token+"\n"), f.removal(claudePath))
	d, err := f.store.Detail(p.ID, f.env())
	f.must(err)
	if risks := d.Changes[0].Risks; len(risks) != 1 || risks[0].Line != 3 {
		t.Errorf("risks = %+v, want line 3", risks)
	}
	if risks := d.Changes[1].Risks; risks == nil || len(risks) != 0 {
		t.Errorf("risks = %#v, want an empty list", risks)
	}
}

func TestW6_RepositoryWritesHoldTheRepository(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.holdErr = errors.New("busy")
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, f.holdErr)
	f.holds(agentsPath, oldText)
	f.status(p.ID, StatusOpen)
	if f.rebuilt != 0 {
		t.Error("a report was asked for")
	}

	f.holdErr = nil
	f.store.beforeWrite = func(int) {
		if len(f.held) != 1 || f.held[0] != f.path("code/app") {
			t.Errorf("held %q while writing", f.held)
		}
		f.held = nil
	}
	f.apply(p.ID)
	f.undo(p.ID)
	if f.rebuilt != 2 {
		t.Errorf("a report was asked for %d times, want 2", f.rebuilt)
	}
}

// Another change got in while the repository was waited for.
func TestW6_AllIsCheckedAgainOnceHeld(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	env := f.env()
	env.Hold = func(_ string, change func() error) error {
		f.write(agentsPath, "Pulled.\n")
		return change()
	}
	_, err := f.store.Apply(p.ID, env)
	wantErr(t, err, ErrStale)
	f.holds(agentsPath, "Pulled.\n")

	f.write(agentsPath, oldText)
	env.Hold = func(_ string, change func() error) error {
		_, err := f.store.Discard(p.ID)
		return errors.Join(err, change())
	}
	_, err = f.store.Apply(p.ID, env)
	wantErr(t, err, ErrNotFound)
	f.holds(agentsPath, oldText)

	p = f.create(appID, f.change(agentsPath, newText))
	env = f.env()
	env.Hold = func(_ string, change func() error) error {
		_, err := f.store.Apply(p.ID, f.env())
		return errors.Join(err, change())
	}
	_, err = f.store.Apply(p.ID, env)
	wantErr(t, err, ErrStatus)
	f.status(p.ID, StatusApplied)
	f.undo(p.ID)

	// The user's link leads into another repository by now.
	f.write("dots/x.md", oldText)
	f.write("code/app/x.md", oldText)
	f.link("../dots/x.md", ".claude/CLAUDE.md")
	p = f.create("", f.change(".claude/CLAUDE.md", newText))
	env = f.env()
	env.Hold = func(_ string, change func() error) error {
		f.remove(".claude/CLAUDE.md")
		f.link("../code/app/x.md", ".claude/CLAUDE.md")
		return change()
	}
	_, err = f.store.Apply(p.ID, env)
	wantErr(t, err, ErrStale)
	f.holds("code/app/x.md", oldText)
}

// A tool's directory can be in a tracked repository, or be one: writing the user's
// file writes in its checkout.
func TestW6_AToolsDirectoryInARepository(t *testing.T) {
	for _, repo := range []string{".", ".claude"} {
		t.Run(repo, func(t *testing.T) {
			f := newFixture(t)
			f.mkdir(repo + "/.git")
			f.write(".claude/rules/real.md", oldText)
			f.link("rules/real.md", ".claude/CLAUDE.md")
			env := f.env()
			opts := instructions.Options{Home: f.home, Repos: []instructions.RepoInput{{ID: "around", Path: f.path(repo)}}}
			env.Report = instructions.Build(t.Context(), opts)
			p, err := f.store.Create(draft("", f.change(".claude/CLAUDE.md", newText)), env)
			f.must(err)
			_, err = f.store.Apply(p.ID, env)
			f.must(err)
			f.holds(".claude/rules/real.md", newText)
			if len(f.held) != 1 || f.held[0] != f.path(repo) {
				t.Errorf("held %q, want %q", f.held, f.path(repo))
			}
		})
	}
}

func TestW6_OneRepositoryAtATime(t *testing.T) {
	f := newFixture(t)
	f.write("dots/x.md", oldText)
	f.write("code/app/x.md", oldText)
	f.link("../../dots/x.md", ".claude/rules/a.md")
	f.link("../../code/app/x.md", ".claude/rules/b.md")
	_, err := f.store.Create(draft("", f.change(".claude/rules/a.md", newText), f.change(".claude/rules/b.md", newText)), f.env())
	wantErr(t, err, ErrRefused)
}

func TestW7_Limits(t *testing.T) {
	f := newFixture(t)
	big := strings.Repeat("a", MaxFileBytes)
	f.write(agentsPath, big+"a")
	_, err := f.store.Create(draft(appID, Change{FileID: f.id(agentsPath), Text: "x", OldHash: HashOf([]byte(big + "a"))}), f.env())
	wantErr(t, err, ErrRefused)

	f.write(agentsPath, big)
	p := f.create(appID, Change{FileID: f.id(agentsPath), Text: strings.Repeat("\x01", MaxFileBytes), OldHash: HashOf([]byte(big))})
	f.apply(p.ID)
	f.undo(p.ID)
	f.holds(agentsPath, big)

	for name, d := range map[string]Draft{
		"a text":     draft("", Change{Place: PlaceClaudeMemory, Text: big + "a", OldHash: Absent}),
		"files":      draft("", rules(MaxChanges+1)...),
		"no files":   draft(""),
		"the reason": {Reason: big, Changes: []Change{creation(PlaceClaudeMemory, "")}},
		"the pass":   {Pass: big, Changes: []Change{creation(PlaceClaudeMemory, "")}},
		"the tool":   {Tool: "vim", Changes: []Change{creation(PlaceClaudeMemory, "")}},
	} {
		if _, err := f.store.Create(d, f.env()); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// rules are n well formed changes, each making another rule.
func rules(n int) []Change {
	changes := make([]Change, n)
	for i := range changes {
		changes[i] = creation(PlaceClaudeRule, "r"+strconv.Itoa(i))
	}
	return changes
}

func TestW7_TheOldestDiscardedGoFirst(t *testing.T) {
	f := newFixture(t)
	env := f.env()
	now := time.Now()
	f.store.now = func() time.Time { now = now.Add(time.Second); return now }
	d := draft("", creation(PlaceClaudeMemory, ""))
	add := func() string {
		t.Helper()
		p, err := f.store.Create(d, env)
		f.must(err)
		return p.ID
	}
	applied := add()
	f.apply(applied)
	d.Changes = []Change{f.change(".claude/CLAUDE.md", "Shorter.\n")}
	d.Changes[0].OldHash = HashOf([]byte(newText))
	env = f.env()
	withCopy := add()
	f.apply(withCopy)
	f.undo(withCopy)
	next := 0
	addRule := func() string { // each for a file of its own, so that it replaces none
		t.Helper()
		next++
		d.Changes = []Change{creation(PlaceClaudeRule, "r"+strconv.Itoa(next))}
		return add()
	}
	var open []string
	for range MaxStored - 2 {
		open = append(open, addRule())
	}
	// Discarding deletes it. A record that says so is from before it did.
	f.tamper(open[5], func(p *Proposal) { p.Status = StatusDiscarded })
	f.must(os.WriteFile(filepath.Join(f.store.dir, open[7]+fileExt), []byte("{"), 0o600))

	// The damaged one takes its turn by the time of its file.
	p, err := f.store.Get(open[0])
	f.must(err)
	at := p.CreatedAt.Add(-time.Millisecond)
	f.must(os.Chtimes(filepath.Join(f.store.dir, open[7]+fileExt), at, at))
	gone := func(id string) {
		t.Helper()
		addRule()
		if _, err := f.store.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s is still there: %v", id, err)
		}
		if stored, damaged, err := f.store.all(); err != nil || len(stored)+len(damaged) > MaxStored {
			t.Errorf("%d proposals, %v", len(stored)+len(damaged), err)
		}
	}
	gone(open[5]) // discarded
	if len(f.copies()) != 1 {
		t.Errorf("copies = %q", f.copies())
	}
	gone(withCopy) // undone
	if len(f.copies()) != 0 {
		t.Errorf("copies = %q", f.copies())
	}
	gone(open[7]) // then the open ones by age, the damaged one among them
	gone(open[0])
	f.status(applied, StatusApplied) // older than all of them
}

// Two names of one file are told by the file itself: on a hard link here, which
// every file system has, and below by the spellings that some take for one.
func TestW3_TwoNamesOfOneFile(t *testing.T) {
	const other = "code/app/docs/AGENTS.md"
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.mkdir("code/app/docs")
	f.must(os.Link(f.path(agentsPath), f.path(other)))
	for _, second := range []Change{f.change(other, "x"), f.removal(other)} {
		_, err := f.store.Create(draft(appID, f.change(agentsPath, newText), second), f.env())
		wantErr(t, err, ErrRefused)
	}
}

// A change through a link that spells the file in another way than its own name.
func TestW3_TwoSpellingsOfOneFile(t *testing.T) {
	tests := []struct{ name, file, spelled string }{
		{"case", "CLAUDE.md", "claude.md"},
		{"Unicode form", ".claude/rules/" + composed, ".claude/rules/" + decomposed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			file := "code/app/" + tt.file
			f.write(file, oldText)
			if _, err := os.Lstat(f.path("code/app/" + tt.spelled)); err != nil {
				t.Skip("the file system takes the two spellings for two names")
			}
			f.link(tt.spelled, agentsPath)
			through := f.change(agentsPath, newText)
			for _, second := range []Change{f.change(file, "x"), f.removal(file)} {
				for _, changes := range [][]Change{{through, second}, {second, through}} {
					_, err := f.store.Create(draft(appID, changes...), f.env())
					wantErr(t, err, ErrRefused)
				}
			}
			// Alone, the change through the link is written and taken back.
			p := f.create(appID, through)
			f.apply(p.ID)
			f.holds(file, newText)
			f.undo(p.ID)
			f.holds(file, oldText)
			f.isLink(agentsPath, tt.spelled)
		})
	}
}
