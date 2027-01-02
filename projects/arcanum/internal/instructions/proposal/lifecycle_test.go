package proposal

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/instructions"
)

// The rules of lifecycle.go, and the notices of dropped.go.

const (
	passTighten = "tighten"
	docsAgents  = "code/app/docs/AGENTS.md"
)

// made stores a proposal of the pass for the finding, in code/app.
func (f *fixture) made(pass, finding string, changes ...Change) Proposal {
	f.t.Helper()
	d := draft(appID, changes...)
	d.Pass, d.FindingID = pass, finding
	p, err := f.store.Create(d, f.env())
	f.must(err)
	return p
}

// listed are the IDs of the proposals that the user sees.
func (f *fixture) listed() []string {
	f.t.Helper()
	list, err := f.store.List(f.env())
	f.must(err)
	ids := []string{}
	for _, summary := range list {
		ids = append(ids, summary.ID)
	}
	return ids
}

// dropped are the IDs of the noticed drafts.
func (f *fixture) dropped() []string {
	f.t.Helper()
	dropped, err := f.store.Dropped(f.env())
	f.must(err)
	ids := []string{}
	for _, d := range dropped {
		ids = append(ids, d.ID)
	}
	return ids
}

func wantIDs(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestWhatANewProposalReplaces(t *testing.T) {
	remove, migrate := string(FixRemove), string(FixMigrate)
	type side struct{ pass, finding, file string }
	for _, tt := range []struct {
		name     string
		old, new side
		kept     bool
	}{
		{"a draft of the same file", side{passTighten, "", agentsPath}, side{passTighten, "", agentsPath}, false},
		{"a draft of the file by another name", side{passTighten, "", agentsPath}, side{passTighten, "", claudePath}, false},
		{"a draft for the same finding", side{passTighten, "one", agentsPath}, side{passTighten, "one", docsAgents}, false},
		{"a draft of another file", side{passTighten, "", agentsPath}, side{passTighten, "", docsAgents}, true},
		{"a draft for another finding", side{passTighten, "one", agentsPath}, side{passTighten, "two", docsAgents}, true},
		{"the other fix", side{remove, "one", agentsPath}, side{migrate, "one", agentsPath}, false},
		{"a fix of another finding", side{migrate, "one", agentsPath}, side{remove, "two", docsAgents}, false},
		{"a draft, by a fix", side{passTighten, "one", agentsPath}, side{remove, "one", agentsPath}, true},
		{"a fix, by a draft", side{remove, "one", agentsPath}, side{passTighten, "one", agentsPath}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.write(docsAgents, oldText)
			f.link("AGENTS.md", claudePath)
			old := f.made(tt.old.pass, tt.old.finding, f.change(tt.old.file, newText))
			made := f.made(tt.new.pass, tt.new.finding, f.change(tt.new.file, "Shorter.\n"))
			f.isKept(made.ID)
			if tt.kept {
				f.isKept(old.ID)
			} else {
				f.isGone(old.ID)
			}
			wantIDs(t, "notices", f.dropped())
		})
	}
}

// An agent that fails leaves the draft that waits, and what was applied is never
// replaced.
func TestWhatIsNotReplaced(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	waits := f.create(appID, f.change(agentsPath, newText))
	late := f.change(agentsPath, "Shorter.\n")
	late.OldHash = HashOf([]byte("Another.\n"))
	_, err := f.store.Create(draft(appID, late), f.env())
	wantErr(t, err, ErrStale)
	f.isKept(waits.ID)

	f.apply(waits.ID)
	next := f.change(agentsPath, "Shorter.\n")
	next.OldHash = HashOf([]byte(newText))
	made := f.create(appID, next)
	wantIDs(t, "list", f.listed(), made.ID, waits.ID)
}

// What is written by an Approve or an Undo takes the drafts of its files with it,
// without a notice: the user did it.
func TestAWriteDeletesTheDraftsOfItsFiles(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.write(docsAgents, oldText)
	same := f.create(appID, f.change(agentsPath, newText))
	other := f.create(appID, f.change(docsAgents, newText))
	fix := f.made(string(FixMigrate), "one", f.change(agentsPath, "Moved.\n"))
	f.isKept(same.ID) // until the fix is approved
	f.apply(fix.ID)
	f.isGone(same.ID)
	f.isKept(other.ID)

	again := f.change(agentsPath, newText)
	again.OldHash = HashOf([]byte("Moved.\n"))
	same = f.create(appID, again)
	f.undo(fix.ID)
	f.isGone(same.ID)
	wantIDs(t, "list", f.listed(), other.ID)
	wantIDs(t, "notices", f.dropped())
}

func TestTidyDeletesWhatCanNoLongerBeApplied(t *testing.T) {
	partial := func(env *Env) {
		for i := range env.Report.Repos {
			env.Report.Repos[i].Partial = true
		}
	}
	// A report that was cut short before it came to the file.
	unlisted := func(env *Env) { env.Report.Files = nil }
	for _, tt := range []struct {
		name   string
		pass   string
		change func(f *fixture)
		report func(env *Env)
		gone   bool
		noted  bool
	}{
		{name: "nothing changed", pass: passTighten},
		{name: "the file changed", pass: passTighten, change: func(f *fixture) { f.write(agentsPath, "Mine.\n") }, gone: true, noted: true},
		{name: "the file is gone", pass: passTighten, change: func(f *fixture) { f.remove(agentsPath) }, gone: true, noted: true},
		{name: "the file of a fix changed", pass: string(FixRemove), change: func(f *fixture) { f.write(agentsPath, "Mine.\n") }, gone: true},
		{name: "a fix that can be applied", pass: string(FixRemove)},
		{name: "not listed any more", pass: passTighten, report: unlisted, gone: true, noted: true},
		{name: "not tracked any more", pass: passTighten, report: func(env *Env) { unlisted(env); env.Report.Repos = nil }, gone: true, noted: true},
		{name: "not listed in a partial report", pass: passTighten, report: func(env *Env) { unlisted(env); partial(env) }},
		{
			name: "gone, in a partial report", pass: passTighten, change: func(f *fixture) { f.remove(agentsPath) },
			report: partial, gone: true, noted: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			p := f.made(tt.pass, "one", f.change(agentsPath, newText))
			if tt.change != nil {
				tt.change(f)
			}
			env := f.env()
			if tt.report != nil {
				tt.report(&env)
			}
			f.must(f.store.Tidy(env))
			if tt.gone {
				f.isGone(p.ID)
			} else {
				f.isKept(p.ID)
			}
			if tt.noted {
				wantIDs(t, "notices", f.dropped(), p.ID)
			} else {
				wantIDs(t, "notices", f.dropped())
			}
		})
	}
}

func TestTidyAndAPartialListOfTheUsersFiles(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", oldText)
	p := f.create("", f.change(".claude/CLAUDE.md", newText))
	env := f.env()
	env.Report.Files, env.Report.UserPartial = nil, true
	f.must(f.store.Tidy(env))
	f.isKept(p.ID)
	env.Report.UserPartial = false
	f.must(f.store.Tidy(env))
	f.isGone(p.ID)
}

// Records of a version that kept every preview, and what was discarded, are sorted
// by the rules of now.
func TestTidySortsOlderRecords(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	newest := f.made(string(FixRemove), "one", f.removal(agentsPath))
	older, discarded := newest, newest
	older.ID, older.Pass, older.CreatedAt = newID(), string(FixMigrate), newest.CreatedAt.Add(-time.Minute)
	discarded.ID, discarded.Status = newID(), StatusDiscarded
	f.must(f.store.save(&older))
	f.must(f.store.save(&discarded))
	givenUp := f.unfinished()
	_, err := f.store.Discard(givenUp.ID)
	f.must(err)

	wantIDs(t, "list", f.listed(), givenUp.ID)
	f.isKept(newest.ID)
	f.isGone(older.ID)
	f.isGone(discarded.ID)
	if len(f.copies()) != 1 {
		t.Errorf("copies = %q, want the one of what was given up", f.copies())
	}
	wantIDs(t, "notices", f.dropped())
}

// A finding that goes away by itself takes no draft with it.
func TestADraftOutlivesItsFinding(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, sharedText)
	f.write(claudePath, claudeText)
	finding, ok := findingIn(f.env())
	if !ok {
		t.Fatal("no finding")
	}
	change := f.change(agentsPath, newText)
	change.OldHash = HashOf([]byte(sharedText))
	p := f.made(passTighten, finding, change)
	f.remove(claudePath)
	if _, still := findingIn(f.env()); still {
		t.Fatal("the finding is still there")
	}
	wantIDs(t, "list", f.listed(), p.ID)
}

func TestListThroughAProposalsLife(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	undoable := func() map[string]bool {
		t.Helper()
		list, err := f.store.List(f.env())
		f.must(err)
		can := map[string]bool{}
		for _, summary := range list {
			can[summary.ID] = summary.Undoable
		}
		return can
	}
	want := func(when string, want map[string]bool) {
		t.Helper()
		got := undoable()
		if len(got) != len(want) {
			t.Errorf("%s: list = %v, want %v", when, got, want)
		}
		for id, can := range want {
			if found, ok := got[id]; !ok || found != can {
				t.Errorf("%s: list = %v, want %v", when, got, want)
			}
		}
	}

	first := f.made(string(FixMigrate), "one", f.change(agentsPath, newText))
	want("a preview", nil)
	f.apply(first.ID)
	want("applied", map[string]bool{first.ID: true})

	change := f.change(agentsPath, "Shorter.\n")
	change.OldHash = HashOf([]byte(newText))
	second := f.create(appID, change)
	want("a draft waits", map[string]bool{first.ID: true, second.ID: false})
	f.apply(second.ID)
	want("the newest is the one to undo", map[string]bool{first.ID: false, second.ID: true})

	// Even if the file holds the text of the first again.
	f.write(agentsPath, newText)
	want("edited since", map[string]bool{first.ID: false, second.ID: false})
	d, err := f.store.Detail(first.ID, f.env())
	f.must(err)
	if d.Undoable || !d.Stale || d.Changes[0].Diff == "" {
		t.Errorf("detail = %+v, want a diff without an undo", d)
	}
	f.write(agentsPath, "Shorter.\n")
	f.undo(second.ID)
	want("undone", map[string]bool{first.ID: true})
}

// An unfinished change is listed until it is undone, and once it is given up, too.
func TestAnUnfinishedChangeIsListed(t *testing.T) {
	f := newFixture(t)
	p := f.unfinished()
	wantIDs(t, "list", f.listed(), p.ID)
	f.write(".claude/CLAUDE.md", "Edited since.\n")
	wantIDs(t, "list", f.listed(), p.ID)
	_, err := f.store.Discard(p.ID)
	f.must(err)
	list, err := f.store.List(f.env())
	f.must(err)
	if len(list) != 1 || list[0].ID != p.ID || list[0].Undoable || list[0].Status != StatusDiscarded {
		t.Errorf("list = %+v, want it without an undo", list)
	}
}

func TestNoticesOfDroppedDrafts(t *testing.T) {
	f := newFixture(t)
	wantIDs(t, "notices", f.dropped())
	var ids []string
	for _, rel := range []string{agentsPath, docsAgents} {
		f.write(rel, oldText)
		p := f.create(appID, f.change(rel, newText))
		ids = append(ids, p.ID)
		f.write(rel, "Mine.\n")
		f.must(f.store.Tidy(f.env()))
	}
	f.store = NewStoreWithDir(f.store.dir) // they outlast a restart
	dropped, err := f.store.Dropped(f.env())
	f.must(err)
	wantIDs(t, "notices", f.dropped(), ids[1], ids[0])
	last := dropped[0]
	if last.RepoID != appID || last.DroppedAt.IsZero() || !slices.Equal(last.Files, []SummaryFile{{"~/" + docsAgents, ActionChange}}) {
		t.Errorf("notice = %+v", last)
	}

	f.must(f.store.DismissDropped("another"))
	wantIDs(t, "notices", f.dropped(), ids[1], ids[0])
	f.must(f.store.DismissDropped(ids[1]))
	f.must(f.store.DismissDropped(ids[1]))
	wantIDs(t, "notices", f.dropped(), ids[0])
}

func TestNoticesAreBounded(t *testing.T) {
	f := newFixture(t)
	gone := make([]Proposal, MaxLost)
	for i := range gone {
		gone[i] = Proposal{ID: newID(), Status: StatusOpen, Draft: Draft{Pass: passTighten}}
	}
	f.must(f.store.noteDropped(gone))
	last := Proposal{ID: newID(), Status: StatusOpen, Draft: Draft{Pass: passTighten}}
	f.must(f.store.noteDropped([]Proposal{last}))
	if got := f.dropped(); len(got) != MaxLost || got[0] != last.ID || got[1] != gone[0].ID {
		t.Errorf("notices = %q", got)
	}
}

// A damaged note is said, and the next notice takes its place.
func TestADamagedNoteOfDroppedDrafts(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.must(os.WriteFile(filepath.Join(f.store.dir, droppedName), []byte("{"), 0o600))
	_, err := f.store.Dropped(f.env())
	wantErr(t, err, ErrDamaged)
	wantErr(t, f.store.DismissDropped(p.ID), ErrDamaged)
	f.write(agentsPath, "Mine.\n")
	f.must(f.store.Tidy(f.env()))
	wantIDs(t, "notices", f.dropped(), p.ID)
}

// Files that only Copilot code review reads stay out of either fix.
func TestFixLeavesTheFilesForCodeReview(t *testing.T) {
	const reviewText = "---\napplyTo: \"**\"\nexcludeAgent: \"cloud-agent\"\n---\nBe strict.\n"
	for _, kind := range []FixKind{FixRemove, FixMigrate} {
		fixCase{
			name: string(kind), kind: kind, session: true,
			files:  map[string]string{rootCopilot: copilotText, allRules: reviewText},
			want:   map[string]string{rootCopilot: "", allRules: reviewText},
			reason: "all.instructions.md stays, since only Copilot code review reads it",
		}.run(t)
	}
	f := newFixture(t)
	f.write(allRules, reviewText)
	f.session()
	if id, found := findingIn(f.env()); found {
		t.Errorf("finding %s for a file that is only for code review", id)
	}
	if file, ok := f.env().Report.File(instructions.FileIDOf(f.path(allRules))); !ok || !file.ReviewOnly() {
		t.Errorf("file = %+v, %v", file, ok)
	}
}

// What cannot be deleted is said, and stays. Nothing is noted for it.
func TestADraftThatCannotBeDeleted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes files from a read-only directory")
	}
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.write(agentsPath, "Mine.\n")
	f.must(os.Chmod(f.store.dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(f.store.dir, 0o700) })
	wantErr(t, f.store.Tidy(f.env()), os.ErrPermission)
	f.isKept(p.ID)
	wantIDs(t, "notices", f.dropped())
}

func TestAStoreThatIsNoDirectory(t *testing.T) {
	f := newFixture(t)
	f.write("state", "x")
	if err := f.store.Tidy(f.env()); err == nil {
		t.Error("it was tidied")
	}
	if _, err := f.store.Create(draft("", creation(PlaceClaudeMemory, "")), f.env()); err == nil {
		t.Error("a proposal was stored")
	}
	open := Proposal{ID: newID(), Status: StatusOpen, Draft: Draft{Pass: passTighten}}
	if err := f.store.noteDropped([]Proposal{open}); err == nil {
		t.Error("a notice was stored")
	}
	if err := f.store.save(&open); err == nil {
		t.Error("a record was stored")
	}
}
