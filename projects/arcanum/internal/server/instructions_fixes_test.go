package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
)

func fixPath(findingID string) string { return instructionsPath + "/findings/" + findingID + "/fix" }

func TestFixInstructionFinding(t *testing.T) {
	f := newInstructionsFixture(t)
	writeInstruction(t, filepath.Join(f.repo, "CLAUDE.md"), "Run the tests.\n")
	report, err := f.server.currentInstructions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(report.Findings, func(found instructions.Finding) bool {
		return found.Kind == instructions.KindDrift
	})
	if i < 0 {
		t.Fatalf("no drift finding in %+v", report.Findings)
	}
	id := report.Findings[i].ID

	cases := []struct {
		name, path, body string
		want             int
	}{
		{"no body", fixPath(id), "", http.StatusBadRequest},
		{"another fix", fixPath(id), `{"fix":"tighten"}`, http.StatusBadRequest},
		{"a path too", fixPath(id), `{"fix":"remove","path":"/etc"}`, http.StatusBadRequest},
		{"a key in another case", fixPath(id), `{"Fix":"remove"}`, http.StatusBadRequest},
		{"no such finding", fixPath("nothing"), `{"fix":"remove"}`, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(f.server, http.MethodPost, c.path, c.body), c.want)
		})
	}

	rr := serveRecorder(f.server, http.MethodPost, fixPath(id), `{ "fix": "migrate" }`)
	requireStatus(t, rr, http.StatusOK)
	var made fixFindingResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	f.agents(t, agentsText)
	rr = serveRecorder(f.server, http.MethodGet, proposalPath(made.ProposalID, ""), "")
	requireStatus(t, rr, http.StatusOK)
	var d proposal.Detail
	if err := json.Unmarshal(rr.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	// Not proposalDetail: a removal's diff names /dev/null.
	if d.Status != proposal.StatusOpen || d.FindingID != id || len(d.Changes) != 2 {
		t.Errorf("detail = %+v", d)
	}
}
