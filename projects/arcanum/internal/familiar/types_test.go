package familiar

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"udit.ca/arcanum/internal/git"
)

func readFixture(t *testing.T) ([]byte, ListResponse) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "familiars.json"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var resp ListResponse
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decoding fixture: %v", err)
	}
	return raw, resp
}

func TestUrgency(t *testing.T) {
	last := len(WorktreeStates())
	tests := []struct {
		state WorktreeState
		want  int
	}{
		{StateNeedsYou, 0},
		{StateActive, 1},
		{StateResting, 2},
		{StateAtRisk, 3},
		{StateParked, 4},
		{StateLanded, 5},
		{StateOrphaned, 6},
		{"", last},
		{"unheard-of", last},
	}
	for _, tt := range tests {
		if got := tt.state.Urgency(); got != tt.want {
			t.Errorf("%q.Urgency() = %d, want %d", tt.state, got, tt.want)
		}
	}
}

func TestWorktreeStatesReturnsCopy(t *testing.T) {
	WorktreeStates()[0] = StateOrphaned
	if got := WorktreeStates()[0]; got != StateNeedsYou {
		t.Errorf("first state = %q after mutating a copy", got)
	}
}

// The fixture must survive a round trip, so no field is dropped, renamed or
// added by the Go types.
func TestFixtureRoundTrip(t *testing.T) {
	raw, resp := readFixture(t)
	out, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("round trip differs:\n%s", out)
	}
}

func TestFixtureCoversEveryState(t *testing.T) {
	_, resp := readFixture(t)
	if len(resp.Rows) != len(WorktreeStates()) || len(resp.Unattached) == 0 {
		t.Fatalf("rows = %d, unattached = %d", len(resp.Rows), len(resp.Unattached))
	}
	for i, state := range WorktreeStates() {
		if resp.Rows[i].State != state {
			t.Errorf("row %d state = %q, want %q", i, resp.Rows[i].State, state)
		}
	}

	counts := map[WorktreeState]int{}
	for _, state := range WorktreeStates() {
		counts[state] = 0
	}
	for _, row := range append(resp.Rows, resp.Unattached...) {
		counts[row.State]++
	}
	if !reflect.DeepEqual(counts, resp.Counts) {
		t.Errorf("counts = %v, rows give %v", resp.Counts, counts)
	}
}

func TestWorktreeAndRepoSummaryEmbedding(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  []string
		omits []string
	}{
		{"main without session", Worktree{}, []string{"path", "ahead", "behind", "remoteGone"}, []string{"state", "stateSince", "session", "pr", "lastCommitAt"}},
		{"with state", Worktree{State: StateParked}, []string{"state"}, nil},
		{"repo summary", RepoSummary{}, []string{"worktreeCount"}, []string{"worktreeState"}},
		{"nothing known of the commit and upstream", git.WorktreeInfo{}, nil, []string{"lastCommit", "hasUpstream"}},
		{"commit and upstream", git.WorktreeInfo{LastCommit: git.Commit{Subject: "s", At: testNow}, HasUpstream: true},
			[]string{"lastCommit", "hasUpstream"}, nil},
		{"row without details", Familiar{}, nil, []string{"cleanup"}},
		{"row kept by a clean-up", Familiar{Cleanup: &Cleanup{KeptReason: PruneSkipLocked}}, []string{"cleanup"}, nil},
		{"removable", Cleanup{WouldRemove: true}, []string{"wouldRemove"}, []string{"keptReason"}},
		{"kept", Cleanup{KeptReason: PruneSkipLocked}, []string{"wouldRemove", "keptReason"}, nil},
		{"bare pull request", PRRef{}, nil, []string{"title", "checks", "review"}},
		{"detailed pull request", PRRef{Title: "t", Checks: "pass", Review: "APPROVED"},
			[]string{"title", "checks", "review"}, nil},
		{"session not waiting", Session{}, nil, []string{"waitingFor"}},
		{"session waiting", Session{WaitingFor: "input"}, []string{"waitingFor"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range tt.want {
				if _, ok := got[key]; !ok {
					t.Errorf("missing %q in %s", key, raw)
				}
			}
			for _, key := range tt.omits {
				if _, ok := got[key]; ok {
					t.Errorf("unexpected %q in %s", key, raw)
				}
			}
		})
	}
}
