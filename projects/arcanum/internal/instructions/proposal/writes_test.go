package proposal

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hook replaces one of the steps of a write for the length of the test.
func hook[T any](t *testing.T, at *T, with T) {
	t.Helper()
	was := *at
	*at = with
	t.Cleanup(func() { *at = was })
}

// The new text of a private file is never in a file that others can read.
func TestW4_TheTemporaryFileHasTheTargetsPermissions(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.must(os.Chmod(f.path(agentsPath), 0o600))
	p := f.create(appID, f.change(agentsPath, newText))
	create, made := createFile, 0
	hook(t, &createFile, func(dir *os.Root, name string, perm fs.FileMode) (*os.File, error) {
		made++
		if perm != 0o600 {
			t.Errorf("made with %v", perm)
		}
		return create(dir, name, perm)
	})
	f.apply(p.ID)
	if made != 1 {
		t.Errorf("%d files made", made)
	}
	f.mode(agentsPath, 0o600)
}

func TestW3_AChangeWhileTheNewTextIsWritten(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	create := createFile
	hook(t, &createFile, func(dir *os.Root, name string, perm fs.FileMode) (*os.File, error) {
		f.write(agentsPath, "Mine.\n")
		return create(dir, name, perm)
	})
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds(agentsPath, "Mine.\n")
	f.noLeftovers()
}

// A file that appears after the last look is not replaced by a new one.
func TestW3_ANewFileReplacesNone(t *testing.T) {
	f := newFixture(t)
	p := f.create(appID, creation(PlaceRepoAgents, ""))
	hook(t, &beforeMove, func() { f.write(agentsPath, "Mine.\n") })
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds(agentsPath, "Mine.\n")
	f.noLeftovers()
}

// A crash leaves the temporary file, with the whole new text in it.
func TestW4_TemporaryFilesOfACrashAreRemoved(t *testing.T) {
	tests := []struct {
		name  string
		leave func(f *fixture, temp string)
		// stays says that what was left is not a temporary file of the proposal.
		stays bool
	}{
		{"a file", func(f *fixture, temp string) { f.write(temp, newText) }, false},
		{"a link", func(f *fixture, temp string) { f.link(f.path("outside/x.md"), temp) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.write(claudePath, oldText)
			f.write("outside/x.md", secret)
			p := f.create(appID, f.change(agentsPath, newText), f.change(claudePath, newText))
			temps := []string{"code/app/" + tempName(p.ID, 0), "code/app/" + tempName(p.ID, 1)}
			other := "code/app/" + tempName(strings.Repeat("0", 32), 0)
			f.write(other, newText)

			// A retried apply.
			tt.leave(f, temps[0])
			f.apply0(p.ID)
			f.holds(temps[0], "")

			// An undo, of an unfinished proposal whose second file was not written.
			f.write(claudePath, oldText)
			f.tamper(p.ID, func(p *Proposal) { p.Status = StatusUnfinished })
			tt.leave(f, temps[0])
			tt.leave(f, temps[1])
			_, err := f.store.Undo(p.ID, f.env())
			f.must(err)
			f.holds(temps[0], "")
			f.holds(temps[1], "")
			f.holds(other, newText)
			f.holds("outside/x.md", secret)
		})
	}
	t.Run("a directory is left", func(t *testing.T) {
		f := newFixture(t)
		f.write(agentsPath, oldText)
		p := f.create(appID, f.change(agentsPath, newText))
		temp := f.path("code/app/" + tempName(p.ID, 0))
		f.must(os.Mkdir(temp, 0o700))
		if _, err := f.store.Apply(p.ID, f.env()); err == nil {
			t.Error("it was applied")
		}
		if _, err := os.Stat(temp); err != nil {
			t.Error(err)
		}
	})
}

// apply0 is apply where other temporary files are around.
func (f *fixture) apply0(id string) {
	f.t.Helper()
	_, err := f.store.Apply(id, f.env())
	f.must(err)
}

func TestW4_UndoKeepsThePermissionsTheFileHas(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	f.apply(p.ID)
	f.must(os.Chmod(f.path(agentsPath), 0o600))
	f.undo(p.ID)
	f.mode(agentsPath, 0o600)
}

func TestW4_UndoOfAnUnfinishedProposalPutsBackWhatItCan(t *testing.T) {
	f := newFixture(t)
	const docs = "code/app/docs/AGENTS.md"
	f.write(claudePath, oldText)
	f.write(docs, oldText)
	p := f.create(appID, creation(PlaceRepoAgents, ""), f.change(claudePath, newText), f.change(docs, newText))
	f.apply(p.ID)
	f.tamper(p.ID, func(p *Proposal) { p.Status = StatusUnfinished })
	f.write(agentsPath, "Mine.\n")
	f.write(claudePath, "Mine too.\n")

	got, err := f.store.Undo(p.ID, f.env())
	if err != nil || got.Status != StatusUnfinished {
		t.Fatalf("undo: %s, %v", got.Status, err)
	}
	f.holds(docs, oldText)
	f.holds(agentsPath, "Mine.\n")
	f.holds(claudePath, "Mine too.\n")
	d, err := f.store.Detail(p.ID, f.env())
	f.must(err)
	for i, left := range []bool{true, true, false} {
		if (d.Changes[i].Problem != "") != left {
			t.Errorf("change %d: problem = %q", i, d.Changes[i].Problem)
		}
	}
	// Nothing more can be put back.
	_, err = f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStale)

	f.remove(agentsPath)
	f.write(claudePath, newText)
	f.undo(p.ID)
	f.holds(claudePath, oldText)
}

// A record that cannot be read may be the only one of an old text.
func TestW7_AnUnreadableRecordIsNotEvicted(t *testing.T) {
	f := newFixture(t)
	kept := strings.Repeat("0", 32)
	f.mkdir("state")
	f.link("nowhere", "state/"+kept+fileExt)
	f.write("state/copies/20260101T000000Z-"+kept+"-0.txt", oldText)
	var first string
	for i := range MaxStored {
		p := f.create("", creation(PlaceClaudeMemory, ""))
		if i == 0 {
			first = p.ID
		}
	}
	if _, err := os.Lstat(f.path("state/" + kept + fileExt)); err != nil {
		t.Error(err)
	}
	if len(f.copies()) != 1 {
		t.Errorf("copies = %q", f.copies())
	}
	_, err := f.store.Get(first)
	wantErr(t, err, ErrNotFound)

	// With nothing else to drop, there is no room.
	f.must(os.RemoveAll(f.store.dir))
	f.mkdir("state")
	for i := range MaxStored {
		f.link("nowhere", "state/"+fmt.Sprintf("%032x", i)+fileExt)
	}
	_, err = f.store.Create(draft("", creation(PlaceClaudeMemory, "")), f.env())
	if err == nil {
		t.Error("it was stored")
	}
}

func TestW7_AnOversizedRecordIsNotRead(t *testing.T) {
	f := newFixture(t)
	p := f.create("", creation(PlaceClaudeMemory, ""))
	path := filepath.Join(f.store.dir, p.ID+fileExt)
	data, err := os.ReadFile(path)
	f.must(err)
	// Still the same JSON.
	data = append(data, []byte(strings.Repeat(" ", maxRecordBytes+1-len(data)))...)
	f.must(os.WriteFile(path, data, 0o600))
	_, err = f.store.Get(p.ID)
	wantErr(t, err, ErrDamaged)
}

func TestDiffQuotesNamesThatAreNotPlain(t *testing.T) {
	tests := map[string]string{
		"AGENTS.md":           "+++ b/AGENTS.md\n",
		"a b/é.md":            "+++ b/a b/é.md\n",
		"a\n+++ b/x.md":       `+++ "b/a\n+++ b/x.md"` + "\n",
		"a\x1b[2K.md":         `+++ "b/a\x1b[2K.md"` + "\n",
		"a\u202eb.md":         `+++ "b/a\u202eb.md"` + "\n",
		"tab\there/AGENTS.md": `+++ "b/tab\there/AGENTS.md"` + "\n",
		"carriage\rreturn.md": `+++ "b/carriage\rreturn.md"` + "\n",
	}
	for name, want := range tests {
		if got := unified(name, "a\n", "b\n", false, false); !strings.Contains(got, want) {
			t.Errorf("%q: diff = %q, want %q", name, got, want)
		}
	}
}

func TestW5_ACutListOfRisksIsSaid(t *testing.T) {
	f := newFixture(t)
	line := "ghp_" + strings.Repeat("a1", 18) + "\n"
	p := f.create("", Change{Place: PlaceClaudeMemory, Text: strings.Repeat(line, 51), OldHash: Absent})
	d, err := f.store.Detail(p.ID, f.env())
	f.must(err)
	if !d.Changes[0].RisksCut || len(d.Changes[0].Risks) != 50 {
		t.Errorf("%d risks, cut %v", len(d.Changes[0].Risks), d.Changes[0].RisksCut)
	}
}
