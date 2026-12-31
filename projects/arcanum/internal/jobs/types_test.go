package jobs

import "testing"

func TestStateFinished(t *testing.T) {
	tests := map[State]bool{
		StateQueued: false, StateRunning: false, StateDone: true, StateFailed: true,
		StateCancelled: true, StateInterrupted: true, "": false, "unheard-of": false,
	}
	for state, want := range tests {
		if got := state.Finished(); got != want {
			t.Errorf("%q.Finished() = %v, want %v", state, got, want)
		}
	}
}

func TestFilterMatches(t *testing.T) {
	job := Job{State: StateRunning, RepoID: "repo"}
	tests := []struct {
		name   string
		filter Filter
		want   bool
	}{
		{name: "empty", want: true},
		{name: "state", filter: Filter{States: []State{StateQueued, StateRunning}}, want: true},
		{name: "other state", filter: Filter{States: []State{StateDone}}},
		{name: "repo", filter: Filter{RepoID: "repo"}, want: true},
		{name: "other repo", filter: Filter{RepoID: "else"}},
		{name: "state and other repo", filter: Filter{States: []State{StateRunning}, RepoID: "else"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.matches(job); got != tt.want {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
		})
	}
}
