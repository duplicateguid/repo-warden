package refresh

import (
	"context"
	"errors"
	"testing"
)

type fixedRunner struct {
	out string
	err error
}

func (r fixedRunner) Run(context.Context, string, ...string) (string, error) { return r.out, r.err }

func TestPreviewRepo(t *testing.T) {
	tests := []struct {
		name       string
		runner     fixedRunner
		wantStatus BranchStatus
		wantError  bool
	}{
		{name: "behind", runner: fixedRunner{out: "main|origin/main|[behind 2]"}, wantStatus: StatusUpdated},
		{name: "current", runner: fixedRunner{out: "main|origin/main|"}, wantStatus: StatusUpToDate},
		{name: "diverged", runner: fixedRunner{out: "main|origin/main|[ahead 1, behind 2]"}, wantStatus: StatusSkipped},
		{name: "no upstream", runner: fixedRunner{out: "scratch||"}, wantStatus: StatusNoUpstream},
		{name: "listing fails", runner: fixedRunner{err: errors.New("boom")}, wantError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PreviewRepo(t.Context(), "/repo", tc.runner)

			if tc.wantError {
				if got.Error == "" {
					t.Fatal("Error is empty, want listing failure")
				}
				return
			}
			if len(got.Branches) != 1 || got.Branches[0].Status != tc.wantStatus {
				t.Fatalf("branches = %+v, want one with status %d", got.Branches, tc.wantStatus)
			}
		})
	}
}
