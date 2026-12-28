package familiar

import (
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

const testStaleAfter = 7 * 24 * time.Hour

var testNow = time.Date(2026, 1, 12, 12, 0, 0, 0, time.UTC)

func TestClassify(t *testing.T) {
	recent := testNow.Add(-time.Hour)
	old := testNow.Add(-testStaleAfter)
	waiting := Session{Status: StatusWaiting}
	busy := Session{Status: StatusBusy}
	idle := Session{Status: StatusIdle}

	tests := []struct {
		name     string
		wt       git.WorktreeInfo
		sessions []Session
		want     WorktreeState
	}{
		{"waiting session", git.WorktreeInfo{}, []Session{waiting}, StateNeedsYou},
		{"busy session", git.WorktreeInfo{}, []Session{busy}, StateActive},
		{"idle session", git.WorktreeInfo{}, []Session{idle}, StateResting},
		{"unknown status", git.WorktreeInfo{}, []Session{{Status: "other"}}, StateResting},
		{"most urgent session wins", git.WorktreeInfo{}, []Session{idle, waiting, busy}, StateNeedsYou},
		{"session outranks orphaned", git.WorktreeInfo{Prunable: true}, []Session{idle}, StateResting},
		{"session in main", git.WorktreeInfo{IsMain: true}, []Session{busy}, StateActive},
		{"main without session", git.WorktreeInfo{IsMain: true, UncommittedChanges: 1}, nil, ""},
		{"bare without session", git.WorktreeInfo{IsBare: true}, nil, ""},
		{"old uncommitted work", git.WorktreeInfo{UncommittedChanges: 2, LastCommitAt: old}, nil, StateAtRisk},
		{"old conflict", git.WorktreeInfo{Status: git.StatusConflict, LastCommitAt: old}, nil, StateAtRisk},
		{"old commits ahead", git.WorktreeInfo{Ahead: 1, LastCommitAt: old}, nil, StateAtRisk},
		{"old commits with no upstream", git.WorktreeInfo{Unpushed: true, LastCommitAt: old}, nil, StateAtRisk},
		{"recent uncommitted work", git.WorktreeInfo{UncommittedChanges: 1, LastCommitAt: recent}, nil, StateParked},
		{"recent unpushed work", git.WorktreeInfo{Unpushed: true, LastCommitAt: recent}, nil, StateParked},
		{"unknown commit time", git.WorktreeInfo{Unpushed: true}, nil, StateParked},
		{"old but all pushed", git.WorktreeInfo{LastCommitAt: old}, nil, StateParked},
		{"merged and clean", git.WorktreeInfo{Merged: true, LastCommitAt: old}, nil, StateLanded},
		{"merged, remote deleted", git.WorktreeInfo{Merged: true, RemoteGone: true}, nil, StateLanded},
		{"fresh", git.WorktreeInfo{Merged: true, Fresh: true, LastCommitAt: old}, nil, StateParked},
		{"merged but dirty", git.WorktreeInfo{Merged: true, UncommittedChanges: 1, LastCommitAt: recent}, nil, StateParked},
		{"folder gone", git.WorktreeInfo{Prunable: true}, nil, StateOrphaned},
		{"remote deleted", git.WorktreeInfo{RemoteGone: true, Unpushed: true, LastCommitAt: old}, nil, StateOrphaned},
		{"remote deleted but dirty", git.WorktreeInfo{RemoteGone: true, UncommittedChanges: 1, LastCommitAt: old}, nil, StateAtRisk},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.wt, tt.sessions, testNow, testStaleAfter); got != tt.want {
				t.Errorf("Classify = %q, want %q", got, tt.want)
			}
		})
	}
}
