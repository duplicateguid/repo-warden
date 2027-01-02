package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/instructions/proposal"
)

// What waits for the user, as the tab is told of it, and what an agent session and a
// pass keep each other from.

const (
	fixRemoveBody  = `{"fix":"remove"}`
	fixMigrateBody = `{"fix":"migrate"}`
	failingAgent   = "exit 3"
)

func (f instructionsFixture) proposalList(t *testing.T) proposalListResponse {
	t.Helper()
	rr := serveRecorder(f.server, http.MethodGet, proposalsPath, "")
	requireStatus(t, rr, http.StatusOK)
	var list proposalListResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// listsOnly fails the test unless the proposals listed are those with the ids.
func (f instructionsFixture) listsOnly(t *testing.T, ids ...string) {
	t.Helper()
	got := []string{}
	for _, summary := range f.proposalList(t).Proposals {
		got = append(got, summary.ID)
	}
	if !slices.Equal(got, ids) {
		t.Errorf("listed = %q, want %q", got, ids)
	}
}

// driftFinding gives the repository a CLAUDE.md of its own text, and returns the
// finding about it.
func (f instructionsFixture) driftFinding(t *testing.T) string {
	t.Helper()
	writeInstruction(t, filepath.Join(f.repo, "CLAUDE.md"), "Run the tests.\n")
	report, err := waitBuild(t, f.server.requestInstructions(f.server.RepoPaths()))
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range report.Findings {
		if found.Kind == instructions.KindDrift {
			return found.ID
		}
	}
	t.Fatalf("no drift finding in %+v", report.Findings)
	return ""
}

func (f instructionsFixture) fix(t *testing.T, findingID, body string) string {
	t.Helper()
	rr := serveRecorder(f.server, http.MethodPost, fixPath(findingID), body)
	requireStatus(t, rr, http.StatusOK)
	var made fixFindingResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	return made.ProposalID
}

// refusedForAgent fails the test unless the request is refused since an agent works
// in the repository.
func (f instructionsFixture) refusedForAgent(t *testing.T, path, body string) {
	t.Helper()
	rr := serveRecorder(f.server, http.MethodPost, path, body)
	requireStatus(t, rr, http.StatusConflict)
	if !strings.Contains(rr.Body.String(), agentSessionText) {
		t.Errorf("%s: body = %s", path, rr.Body)
	}
}

func (f instructionsFixture) startAgent(t *testing.T) (ended func()) {
	t.Helper()
	ended, err := f.server.agentSessionStarted(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	return ended
}

func TestAFixIsAPreviewAndIsNotListed(t *testing.T) {
	f := newInstructionsFixture(t)
	finding := f.driftFinding(t)
	draft := f.propose(t)
	migrate := f.fix(t, finding, fixMigrateBody)
	f.listsOnly(t, draft)
	remove := f.fix(t, finding, fixRemoveBody)
	requireStatus(t, serveRecorder(f.server, http.MethodGet, proposalPath(migrate, ""), ""), http.StatusNotFound)

	// Closing its diff deletes it, and the draft stays.
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(remove, "/discard"), ""), http.StatusNoContent)
	requireStatus(t, serveRecorder(f.server, http.MethodGet, proposalPath(remove, ""), ""), http.StatusNotFound)
	f.listsOnly(t, draft)

	// Approved, it is listed, and the draft for the file that it wrote is gone.
	migrate = f.fix(t, finding, fixMigrateBody)
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(migrate, "/apply"), applyWriteBody), http.StatusOK)
	f.listsOnly(t, migrate)
	if list := f.proposalList(t); !list.Proposals[0].Undoable || len(list.Dropped) != 0 {
		t.Errorf("list = %+v, want it undoable and no notice", list)
	}
}

func TestShortenReplacesTheDraftOnlyWhenItSucceeds(t *testing.T) {
	f := newPassFixture(t, tabsAnswer)
	body := tightenBody(f.file(t, "AGENTS.md").ID)
	shorten := func(want pass.Status) string {
		t.Helper()
		f.requestPass(t, http.MethodPost, passesPath, body, http.StatusAccepted)
		return f.endedPass(t, want).ProposalID
	}
	first := shorten(pass.StatusSucceeded)
	f.listsOnly(t, first)
	f.useClaude(t, failingAgent)
	shorten(pass.StatusFailed)
	f.listsOnly(t, first)
	f.useClaude(t, tabsAnswer)
	second := shorten(pass.StatusSucceeded)
	if second == first {
		t.Error("no new draft was made")
	}
	f.listsOnly(t, second)
}

func TestADraftIsDroppedWhenItsFileChanges(t *testing.T) {
	for name, reread := range map[string]func(t *testing.T, f instructionsFixture){
		// By the list that is asked for, as the page that is open does.
		"when listed": func(*testing.T, instructionsFixture) {},
		// Without a page: the next report finds it.
		"when the files are read again": func(t *testing.T, f instructionsFixture) {
			if _, err := waitBuild(t, f.server.requestInstructions(f.server.RepoPaths())); err != nil {
				t.Fatal(err)
			}
			entries, err := f.server.proposals.Dropped(proposal.Env{})
			if err != nil || len(entries) != 1 {
				t.Errorf("notices = %+v, %v", entries, err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newInstructionsFixture(t)
			id := f.propose(t)
			writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), "Mine.\n")
			reread(t, f)
			list := f.proposalList(t)
			if len(list.Proposals) != 0 || len(list.Dropped) != 1 || list.Dropped[0].ID != id || list.Dropped[0].RepoID != git.PathToID(f.repo) {
				t.Errorf("list = %+v", list)
			}
			requireStatus(t, serveRecorder(f.server, http.MethodGet, proposalPath(id, ""), ""), http.StatusNotFound)

			// The notice stays until it is dismissed.
			if again := f.proposalList(t); len(again.Dropped) != 1 {
				t.Errorf("notices = %+v", again.Dropped)
			}
			requireStatus(t, serveRecorder(f.server, http.MethodDelete, proposalsPath+"/dropped/"+id, ""), http.StatusNoContent)
			if again := f.proposalList(t); len(again.Dropped) != 0 {
				t.Errorf("notices = %+v", again.Dropped)
			}
		})
	}
}

func TestNotesThatCannotBeRead(t *testing.T) {
	f := newInstructionsFixture(t)
	dir := t.TempDir()
	f.server.proposals = proposal.NewStoreWithDir(dir)
	var log strings.Builder
	f.server.logWriter = &log
	id := f.propose(t)
	writeInstruction(t, filepath.Join(dir, "dropped.json"), "{")
	writeInstruction(t, filepath.Join(dir, "undo-lost.json"), "{")
	f.listsOnly(t, id)
	if got := log.String(); !strings.Contains(got, "dropped.json") || !strings.Contains(got, "undo-lost.json") {
		t.Errorf("log = %q", got)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodDelete, proposalsPath+"/dropped/"+id, ""), http.StatusInternalServerError)
}

// A report is made even if what waits cannot be looked through.
func TestAReportWithoutAStoreOfProposals(t *testing.T) {
	f := newInstructionsFixture(t)
	path := filepath.Join(t.TempDir(), "file")
	writeInstruction(t, path, "x")
	f.server.proposals = proposal.NewStoreWithDir(path)
	var log strings.Builder
	f.server.logWriter = &log
	if _, err := waitBuild(t, f.server.requestInstructions(f.server.RepoPaths())); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), errProposals) {
		t.Errorf("log = %q", log.String())
	}
}

// A pass whose proposal cannot be checked any more ends with the reason.
func TestAPassThatCannotPropose(t *testing.T) {
	const reason = "no home"
	f := newPassFixture(t, "while [ ! -e \"$HOME/go\" ]; do sleep 0.01; done\n"+tabsAnswer)
	var broken atomic.Bool
	options := f.server.instructions.options
	f.server.instructions.options = func() (instructions.Options, error) {
		if broken.Load() {
			return instructions.Options{}, errors.New(reason)
		}
		return options()
	}
	f.requestPass(t, http.MethodPost, passesPath, tightenBody(f.file(t, "AGENTS.md").ID), http.StatusAccepted)
	broken.Store(true)
	writeInstruction(t, filepath.Join(f.home, "go"), "")
	if p := f.endedPass(t, pass.StatusFailed); !strings.Contains(p.Error, reason) || p.ProposalID != "" {
		t.Errorf("pass = %+v", p)
	}
	broken.Store(false)
	f.listsOnly(t)
}

// The draft stays while an agent works, and can be turned down but not approved.
func TestDraftsAreKeptWhileAnAgentWorks(t *testing.T) {
	f := newPassFixture(t, tabsAnswer)
	writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), agentsText)
	finding := f.driftFinding(t)
	writeInstruction(t, filepath.Join(f.repo, "docs", "AGENTS.md"), longText)
	id := f.propose(t)
	ended := f.startAgent(t)
	f.listsOnly(t, id)
	if got := f.proposalList(t).AgentRepoIDs; !slices.Equal(got, []string{git.PathToID(f.repo)}) {
		t.Errorf("agents work in %q", got)
	}
	f.refusedForAgent(t, proposalPath(id, "/apply"), applyWriteBody)
	f.refusedForAgent(t, fixPath(finding), fixRemoveBody)
	if _, err := waitBuild(t, f.server.requestInstructions(f.server.RepoPaths())); err != nil {
		t.Fatal(err)
	}
	f.refusedForAgent(t, passesPath, tightenBody(f.file(t, "docs/AGENTS.md").ID))
	f.noAgentRan(t)
	f.agents(t, agentsText)
	f.listsOnly(t, id)

	// It can be approved once the session has ended and its file is as it was.
	ended()
	if got := f.proposalList(t).AgentRepoIDs; len(got) != 0 {
		t.Errorf("agents still work in %q", got)
	}
	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), proposal.StatusApplied)

	// Undo is off meanwhile too, and the history stays.
	defer f.startAgent(t)()
	f.refusedForAgent(t, proposalPath(id, "/undo"), "")
	f.listsOnly(t, id)
}

func TestADraftIsTurnedDownWhileAnAgentWorks(t *testing.T) {
	f := newInstructionsFixture(t)
	id := f.propose(t)
	defer f.startAgent(t)()
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/discard"), ""), http.StatusNoContent)
	f.listsOnly(t)
}

func TestADraftWhoseFileTheAgentChangesIsDropped(t *testing.T) {
	f := newInstructionsFixture(t)
	id := f.propose(t)
	defer f.startAgent(t)()
	writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), "The agent's.\n")
	if list := f.proposalList(t); len(list.Proposals) != 0 || len(list.Dropped) != 1 || list.Dropped[0].ID != id {
		t.Errorf("list = %+v", list)
	}
}

// linkedUserFile makes the user's CLAUDE.md a link to a long file of the repository,
// and returns its ID.
func (f instructionsFixture) linkedUserFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(f.home, ".claude", "rules", "mine.md")
	writeInstruction(t, filepath.Join(f.repo, "rules", "mine.md"), longText)
	linkInstruction(t, filepath.Join(f.repo, "rules"), filepath.Dir(path))
	return instructions.FileIDOf(path)
}

// Neither starts while the other is at work on a file of the repository, or on one
// of the user's own that is linked into it.
func TestASessionAndAPassKeepApart(t *testing.T) {
	for name, target := range map[string]func(t *testing.T, f instructionsFixture) string{
		"a file of the repository": func(t *testing.T, f instructionsFixture) string { return f.file(t, "AGENTS.md").ID },
		"a file linked into it":    func(t *testing.T, f instructionsFixture) string { return f.linkedUserFile(t) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPassFixture(t, "exec sleep 60")
			body := tightenBody(target(t, f))
			ended := f.startAgent(t)
			f.refusedForAgent(t, passesPath, body)
			f.noAgentRan(t)
			ended()

			f.requestPass(t, http.MethodPost, passesPath, body, http.StatusAccepted)
			if _, err := f.server.agentSessionStarted(f.repo); !errors.Is(err, errShortening) {
				t.Errorf("err = %v, want %v", err, errShortening)
			}
			if f.server.agentAtWork(f.repo) {
				t.Error("the refused session left its mark")
			}
			elsewhere, err := f.server.agentSessionStarted(t.TempDir())
			if err != nil {
				t.Errorf("a session in another repository: %v", err)
			} else {
				elsewhere()
			}

			f.requestPass(t, http.MethodPost, cancelPassPath, "", http.StatusAccepted)
			f.endedPass(t, pass.StatusStopped)
			f.startAgent(t)()
		})
	}
}

// Each of two sessions counts, and the end of one is counted once.
func TestTwoSessionsInARepository(t *testing.T) {
	f := newInstructionsFixture(t)
	first, second := f.startAgent(t), f.startAgent(t)
	first()
	first()
	if !f.server.agentAtWork(f.repo) {
		t.Error("the second session is not seen")
	}
	second()
	if f.server.agentAtWork(f.repo) {
		t.Error("a session is still seen")
	}
}

// Without a report it is not known whether a file is being shortened.
func TestNoSessionWithoutAReport(t *testing.T) {
	f := newInstructionsFixture(t)
	want := errors.New("no home")
	f.server.instructions.options = func() (instructions.Options, error) { return instructions.Options{}, want }
	if _, err := f.server.agentSessionStarted(f.repo); !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
	if f.server.agentAtWork(f.repo) {
		t.Error("the repository is marked")
	}
}
