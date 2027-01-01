package proposal

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

const (
	repoClaude  = "code/app/CLAUDE.md"
	repoCopilot = "code/app/.github/copilot-instructions.md"
	userClaude  = ".claude/CLAUDE.md"
	ruleA       = ".claude/rules/a.md"
	ruleB       = ".claude/rules/b.md"
)

const (
	// The two spellings of one name: composed (NFC) and decomposed (NFD).
	composed   = "caf\u00e9.md"
	decomposed = "cafe\u0301.md"
)

// repoChain is AGENTS.md -> .github/copilot-instructions.md -> CLAUDE.md.
func repoChain(f *fixture) {
	f.write(repoClaude, oldText)
	f.link("../CLAUDE.md", repoCopilot)
	f.link(".github/copilot-instructions.md", agentsPath)
}

// userChain is rules/a.md -> rules/b.md -> CLAUDE.md.
func userChain(f *fixture) {
	f.write(userClaude, oldText)
	f.link("../CLAUDE.md", ruleB)
	f.link("b.md", ruleA)
}

// isLink checks that rel is still the symlink that names target.
func (f *fixture) isLink(rel, target string) {
	f.t.Helper()
	if got, err := os.Readlink(f.path(rel)); err != nil || got != target {
		f.t.Errorf("%s names %q (%v), want %q", rel, got, err, target)
	}
}

// A proposal never removes a link, whatever else it changes.
func TestW4_NoRemovalOfALink(t *testing.T) {
	tests := []struct {
		name    string
		setUp   func(f *fixture)
		repoID  string
		removed string
		target  string
		changed string
	}{
		{"a repository's", repoChain, appID, repoCopilot, "../CLAUDE.md", repoClaude},
		{"with a change through it", repoChain, appID, repoCopilot, "../CLAUDE.md", agentsPath},
		{"the first of a chain", repoChain, appID, agentsPath, ".github/copilot-instructions.md", repoClaude},
		{"a user's rule", userChain, "", ruleB, "../CLAUDE.md", userClaude},
		{"a user's into a tracked repository", func(f *fixture) {
			f.write("dots/x.md", oldText)
			f.link("../../dots/x.md", ruleA)
		}, "", ruleA, "../../dots/x.md", ""},
		{"one to nothing", func(f *fixture) {
			f.link("gone.md", agentsPath)
		}, appID, agentsPath, "gone.md", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setUp(f)
			proposals := [][]Change{{f.removal(tt.removed)}}
			if tt.changed != "" {
				changed := f.change(tt.changed, newText)
				proposals = append(proposals,
					[]Change{f.removal(tt.removed), changed}, []Change{changed, f.removal(tt.removed)})
			}
			for _, changes := range proposals {
				_, err := f.store.Create(draft(tt.repoID, changes...), f.env())
				wantErr(t, err, ErrRefused)
			}
			f.isLink(tt.removed, tt.target)
		})
	}
}

// The name is a link only by the time the removal is approved.
func TestW4_NoApplyThatRemovesALink(t *testing.T) {
	f := newFixture(t)
	f.write(repoClaude, oldText)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.removal(agentsPath))
	env := f.env() // the report is older than the link
	f.remove(agentsPath)
	f.link("CLAUDE.md", agentsPath)

	for _, env := range []Env{env, f.env()} {
		d, err := f.store.Detail(p.ID, env)
		f.must(err)
		if d.Problem == "" {
			t.Error("the detail names no problem")
		}
		_, err = f.store.Apply(p.ID, env)
		wantErr(t, err, ErrRefused)
	}
	f.status(p.ID, StatusOpen)
	f.isLink(agentsPath, "CLAUDE.md")
	f.holds(repoClaude, oldText)
}

// Here the link is put there after everything was checked, just before the write.
func TestW4_NoRemovalOfALinkPutThereDuringApply(t *testing.T) {
	f := newFixture(t)
	f.write(repoClaude, oldText)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.removal(agentsPath))
	f.store.beforeWrite = func(int) {
		f.remove(agentsPath)
		f.link("CLAUDE.md", agentsPath)
	}
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.status(p.ID, StatusOpen)
	f.isLink(agentsPath, "CLAUDE.md")
	f.holds(repoClaude, oldText)
}

// A link stays removable by no proposal also where AGENTS.md names it in another
// Unicode spelling, which only some file systems take for the same name. On the
// others AGENTS.md leads to nothing, and a change through it is stale.
func TestW4_NoRemovalOfALinkNamedInAnotherSpelling(t *testing.T) {
	const link = "code/app/.claude/rules/" + composed
	const target, agentsTarget = "../../CLAUDE.md", ".claude/rules/" + decomposed
	f := newFixture(t)
	f.write(repoClaude, oldText)
	f.link(target, link)
	f.link(agentsTarget, agentsPath)
	change := f.change(agentsPath, newText)

	for _, changes := range [][]Change{{f.removal(link)}, {f.removal(link), change}} {
		_, err := f.store.Create(draft(appID, changes...), f.env())
		wantErr(t, err, ErrRefused)
	}
	_, err := f.store.Create(draft(appID, change, f.removal(link)), f.env())
	if !errors.Is(err, ErrRefused) && !errors.Is(err, ErrStale) {
		t.Errorf("err = %v", err)
	}
	f.isLink(link, target)
	f.isLink(agentsPath, agentsTarget)
	f.holds(repoClaude, oldText)
}

// Ordinary files are removed, also one that a link leads to or one in a linked
// directory, and come back, with their directory where that is gone by then.
func TestW4_RemovingOrdinaryFiles(t *testing.T) {
	tests := []struct {
		name    string
		setUp   func(f *fixture)
		repoID  string
		removed []string
		gone    string
	}{
		{"one that links lead to", repoChain, appID, []string{repoClaude}, ""},
		{"two, and a directory since", func(f *fixture) {
			f.write(repoClaude, oldText)
			f.write(repoCopilot, oldText)
		}, appID, []string{repoClaude, repoCopilot}, "code/app/.github"},
		{"one in a linked directory", func(f *fixture) {
			f.write("dots/rules/a.md", oldText)
			f.link("../dots/rules", ".claude/rules")
		}, "", []string{ruleA}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setUp(f)
			changes := make([]Change, 0, len(tt.removed))
			for _, rel := range tt.removed {
				changes = append(changes, f.removal(rel))
			}
			p := f.create(tt.repoID, changes...)
			f.apply(p.ID)
			for _, rel := range tt.removed {
				if _, err := os.Lstat(f.path(rel)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s is there: %v", rel, err)
				}
			}
			if tt.gone != "" {
				f.remove(tt.gone) // as git does with an empty directory
			}
			f.undo(p.ID)
			for _, rel := range tt.removed {
				f.holds(rel, oldText)
			}
		})
	}
}
