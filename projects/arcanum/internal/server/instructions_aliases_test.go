package server

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/instructions/proposal"
)

// One checkout that is tracked under two paths is one repository to an agent session,
// a pass and a write, whichever path each was asked for under.

// track sets the tracked paths of the server.
func track(s *Server, paths ...string) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.Repos = nil
	for _, path := range paths {
		s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: path})
	}
}

// linkedPath is a path to the directory that goes through a linked parent of it.
func linkedPath(t *testing.T, dir string) string {
	t.Helper()
	parent := filepath.Join(t.TempDir(), "linked")
	linkInstruction(t, filepath.Dir(dir), parent)
	return filepath.Join(parent, filepath.Base(dir))
}

// underBothPaths runs the test with the fixture's repository tracked under its own
// path and a linked one, and f at one of them while other is the other.
func underBothPaths(t *testing.T, fixture func(t *testing.T) instructionsFixture, test func(t *testing.T, f instructionsFixture, other string)) {
	t.Helper()
	for name, sessionIsLinked := range map[string]bool{"session at the linked path": true, "session at its own path": false} {
		t.Run(name, func(t *testing.T) {
			f := fixture(t)
			own, linked := f.repo, linkedPath(t, f.repo)
			track(f.server, own, linked)
			if sessionIsLinked {
				test(t, f, linked)
				return
			}
			f.repo = linked
			test(t, f, own)
		})
	}
}

func plainFixture(t *testing.T) instructionsFixture { return newInstructionsFixture(t) }

func TestW6_NothingIsWrittenWhileASessionIsOpenUnderAnotherPath(t *testing.T) {
	underBothPaths(t, plainFixture, func(t *testing.T, f instructionsFixture, other string) {
		id := f.propose(t)
		ended, err := f.server.agentSessionStarted(other)
		if err != nil {
			t.Fatal(err)
		}
		both := []string{git.PathToID(f.repo), git.PathToID(other)}
		slices.Sort(both)
		if got := f.proposalList(t).AgentRepoIDs; !slices.Equal(got, both) {
			t.Errorf("agents work in %q, want %q", got, both)
		}
		f.refusedForAgent(t, proposalPath(id, "/apply"), applyWriteBody)
		f.agents(t, agentsText)
		ended()
		proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), proposal.StatusApplied)

		ended, err = f.server.agentSessionStarted(other)
		if err != nil {
			t.Fatal(err)
		}
		f.refusedForAgent(t, proposalPath(id, "/undo"), "")
		f.agents(t, proposedText)
		ended()
		proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/undo"), ""), proposal.StatusUndone)
	})
}

func TestW6_ASessionUnderAnotherPathWaitsForAWrite(t *testing.T) {
	underBothPaths(t, plainFixture, func(t *testing.T, f instructionsFixture, other string) {
		started, finish, written := startWhileWriting(t, f, other)
		select {
		case got := <-started:
			t.Fatalf("it started during the write: %v", got.err)
		case <-time.After(stillWaiting):
		}
		finish()
		got := <-started
		if got.err != nil || !written.Load() {
			t.Fatalf("started = %v, written = %v", got.err, written.Load())
		}
		got.ended()
	})
}

func TestASessionAndAPassUnderAnotherPathKeepApart(t *testing.T) {
	sleeping := func(t *testing.T) instructionsFixture { return newPassFixture(t, "exec sleep 60") }
	for name, target := range map[string]func(t *testing.T, f instructionsFixture) string{
		"a file of the repository": func(t *testing.T, f instructionsFixture) string { return f.file(t, "AGENTS.md").ID },
		"a file linked into it":    func(t *testing.T, f instructionsFixture) string { return f.linkedUserFile(t) },
	} {
		t.Run(name, func(t *testing.T) {
			underBothPaths(t, sleeping, func(t *testing.T, f instructionsFixture, other string) {
				body := tightenBody(target(t, f))
				ended, err := f.server.agentSessionStarted(other)
				if err != nil {
					t.Fatal(err)
				}
				f.refusedForAgent(t, passesPath, body)
				f.noAgentRan(t)
				ended()

				f.requestPass(t, http.MethodPost, passesPath, body, http.StatusAccepted)
				if _, err := f.server.agentSessionStarted(other); !errors.Is(err, errShortening) {
					t.Errorf("err = %v, want %v", err, errShortening)
				}
				f.requestPass(t, http.MethodPost, cancelPassPath, "", http.StatusAccepted)
				f.endedPass(t, pass.StatusStopped)
			})
		})
	}
}

// The path that a proposal is written under is cleaned, and the one that is
// configured need not be.
func TestW6_NothingIsWrittenInARepositoryWhosePathIsNotClean(t *testing.T) {
	f := newInstructionsFixture(t)
	f.repo += string(filepath.Separator)
	track(f.server, f.repo)
	id := f.propose(t)
	defer f.startAgent(t)()
	f.refusedForAgent(t, proposalPath(id, "/apply"), applyWriteBody)
	f.agents(t, agentsText)
}

func TestCheckoutIDs(t *testing.T) {
	f := newInstructionsFixture(t)
	linked, elsewhere := linkedPath(t, f.repo), t.TempDir()
	// The working directory is what an empty path would be taken for.
	t.Chdir(f.repo)
	track(f.server, f.repo, linked, elsewhere)
	for path, want := range map[string][]string{
		f.repo:                           {f.repo, linked},
		linked:                           {f.repo, linked},
		elsewhere:                        {elsewhere},
		filepath.Join(elsewhere, "gone"): {filepath.Join(elsewhere, "gone")},
	} {
		got := f.server.checkoutIDs(path)
		slices.Sort(got)
		ids := []string{}
		for _, same := range want {
			ids = append(ids, git.PathToID(same))
		}
		slices.Sort(ids)
		if got = slices.Compact(got); !slices.Equal(got, ids) {
			t.Errorf("%s: %q, want %q", path, got, ids)
		}
	}

	// A session of a path that is not tracked is listed under that alone.
	gone := git.PathToID(filepath.Join(elsewhere, "gone"))
	defer f.server.agents.mark(gone)()
	if got := f.server.agentRepoIDs(); !slices.Equal(got, []string{gone}) {
		t.Errorf("agents work in %q, want %q", got, gone)
	}
}
