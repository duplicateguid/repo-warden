package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/repolock"
)

const (
	proposalsPath  = instructionsPath + "/proposals"
	proposedText   = "Use spaces.\n"
	applyWriteBody = `{"mode":"write"}`
)

func proposalPath(id, step string) string { return proposalsPath + "/" + id + step }

// propose stores a proposal that gives the repository's AGENTS.md another text.
func (f instructionsFixture) propose(t *testing.T) string {
	t.Helper()
	env, err := f.server.proposalEnv(newLocalRequest(http.MethodGet, proposalsPath, nil))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.server.proposals.Create(proposal.Draft{
		RepoID: git.PathToID(f.repo), Reason: "Spaces.", Pass: "tighten",
		Changes: []proposal.Change{{
			FileID: f.file(t, "AGENTS.md").ID, Text: proposedText, OldHash: proposal.HashOf([]byte(agentsText)),
		}},
	}, env)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func (f instructionsFixture) agents(t *testing.T, want string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.repo, "AGENTS.md"))
	if err != nil || string(data) != want {
		t.Errorf("AGENTS.md holds %q (%v), want %q", data, err, want)
	}
}

func proposalDetail(t *testing.T, rr *httptest.ResponseRecorder, want proposal.Status) proposal.Detail {
	t.Helper()
	requireStatus(t, rr, http.StatusOK)
	if strings.Contains(rr.Body.String(), "null") {
		t.Errorf("a null in %s", rr.Body)
	}
	var d proposal.Detail
	if err := json.Unmarshal(rr.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Status != want {
		t.Errorf("status = %s, want %s", d.Status, want)
	}
	return d
}

func TestProposalRoutes(t *testing.T) {
	f := newInstructionsFixture(t)
	rr := serveRecorder(f.server, http.MethodGet, proposalsPath, "")
	requireStatus(t, rr, http.StatusOK)
	if got := strings.TrimSpace(rr.Body.String()); got != `{"proposals":[],"undoLost":[],"dropped":[],"agentRepoIds":[]}` {
		t.Errorf("list = %s", got)
	}

	id := f.propose(t)
	rr = serveRecorder(f.server, http.MethodGet, proposalsPath, "")
	var list proposalListResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil || len(list.Proposals) != 1 || list.Proposals[0].ID != id {
		t.Errorf("list = %s, %v", rr.Body, err)
	}
	d := proposalDetail(t, serveRecorder(f.server, http.MethodGet, proposalPath(id, ""), ""), proposal.StatusOpen)
	if !strings.Contains(d.Changes[0].Diff, "-Use tabs.\n+Use spaces.\n") || d.Problem != "" {
		t.Errorf("detail = %+v", d)
	}

	before, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), proposal.StatusApplied)
	f.agents(t, proposedText)
	// A new report was asked for, so what is waited for now ends after it.
	after, err := f.server.requestInstructions(f.server.RepoPaths()).wait(t.Context())
	if err != nil || !after.CheckedAt.After(before.CheckedAt) {
		t.Errorf("the report is of %v, %v", after.CheckedAt, err)
	}

	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/undo"), ""), proposal.StatusUndone)
	f.agents(t, agentsText)
	id = f.propose(t)
	// One that waits is deleted, and there is nothing left to return.
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/discard"), ""), http.StatusNoContent)
	for _, step := range []string{"/apply", "/undo", "/discard"} {
		requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, step), applyWriteBody), http.StatusNotFound)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodGet, proposalPath(id, ""), ""), http.StatusNotFound)
	f.agents(t, agentsText)
}

// A request to apply names a proposal and nothing else.
func TestW1_ApplyRequestsCarryNoPathOrText(t *testing.T) {
	f := newInstructionsFixture(t)
	id := f.propose(t)
	for _, body := range []string{
		"", "{", `{}`, `{"mode":"pr"}`, `{"mode":"pr","MODE":"write"}`, `{"MODE":"write"}`,
		`{"mode":"pr","mode":"write"}`, `{"mode":"write","path":"/etc/passwd"}`, `{"mode":"write","text":"x"}`,
		`{"mode":"write","changes":[]}`,
		applyWriteBody + `{}`, applyWriteBody + ` x`, applyWriteBody + `}`, `{"mode":"` + strings.Repeat("a", maxProposalRequest) + `"}`,
	} {
		requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), body), http.StatusBadRequest)
	}
	f.agents(t, agentsText)
}

func TestW6_ApplyWaitsForNoBusyRepository(t *testing.T) {
	f := newInstructionsFixture(t)
	id := f.propose(t)
	release, err := f.server.locks.Acquire(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), http.StatusConflict)
	f.agents(t, agentsText)
	release()
	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), proposal.StatusApplied)
}

func TestProposalThatCannotBeApplied(t *testing.T) {
	f := newInstructionsFixture(t)
	id := f.propose(t)
	writeInstruction(t, filepath.Join(f.repo, "AGENTS.md"), "Mine.\n")
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), http.StatusConflict)
	f.agents(t, "Mine.\n")
	d := proposalDetail(t, serveRecorder(f.server, http.MethodGet, proposalPath(id, ""), ""), proposal.StatusOpen)
	if !d.Stale {
		t.Errorf("detail = %+v, want it stale", d)
	}
}

func TestProposalRoutesWithoutAReport(t *testing.T) {
	f := newInstructionsFixture(t)
	options := f.server.instructions.options
	for name, set := range map[string]func(){
		"no home": func() {
			f.server.instructions.options = func() (instructions.Options, error) {
				return instructions.Options{}, errors.New("no home")
			}
		},
		"no report": func() {
			calls := 0
			f.server.instructions.options = func() (instructions.Options, error) {
				if calls++; calls > 1 {
					return instructions.Options{}, errors.New("gone")
				}
				return options()
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			set()
			requireStatus(t, serveRecorder(f.server, http.MethodGet, proposalsPath, ""), http.StatusInternalServerError)
		})
	}
}

func TestWriteProposalError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want int
	}{
		{proposal.ErrNotFound, http.StatusNotFound},
		{proposal.ErrStale, http.StatusConflict},
		{proposal.ErrStatus, http.StatusConflict},
		{errAgentAtWork, http.StatusConflict},
		{errAgentSession, http.StatusConflict},
		{repolock.ErrBusy, http.StatusConflict},
		{repolock.ErrClosed, http.StatusServiceUnavailable},
		{proposal.ErrRefused, http.StatusForbidden},
		{proposal.ErrInvalid, http.StatusUnprocessableEntity},
		{fmt.Errorf("%w: %w", proposal.ErrDamaged, proposal.ErrInvalid), http.StatusInternalServerError},
		{errors.New("disk full"), http.StatusInternalServerError},
	} {
		rr := httptest.NewRecorder()
		writeProposalError(rr, tt.err)
		if rr.Code != tt.want {
			t.Errorf("%v: status = %d, want %d", tt.err, rr.Code, tt.want)
		}
	}
}

func TestListLeavesOutDamagedProposals(t *testing.T) {
	f := newInstructionsFixture(t)
	dir := t.TempDir()
	f.server.proposals = proposal.NewStoreWithDir(dir)
	f.propose(t)
	var log strings.Builder
	f.server.logWriter = &log
	writeInstruction(t, filepath.Join(dir, strings.Repeat("0", 32)+".json"), "{")
	rr := serveRecorder(f.server, http.MethodGet, proposalsPath, "")
	var list proposalListResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil || len(list.Proposals) != 1 {
		t.Errorf("list = %s, %v", rr.Body, err)
	}
	if !strings.Contains(log.String(), errProposals) {
		t.Errorf("log = %q", log.String())
	}
}
