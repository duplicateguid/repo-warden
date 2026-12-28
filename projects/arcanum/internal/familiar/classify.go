package familiar

import (
	"slices"
	"time"

	"udit.ca/arcanum/internal/git"
)

// Classify returns the state of a worktree given the live sessions in it. A
// main or bare worktree without a session has no state.
//
// Without a session, uncommitted work keeps a worktree parked or at risk even
// when its branch was merged or deleted on the remote, so that it is never
// offered to a prune. A fresh worktree is parked, although its commit is in
// the default branch: it was made to be worked in.
func Classify(wt git.WorktreeInfo, sessions []Session, now time.Time, staleAfter time.Duration) WorktreeState {
	if len(sessions) > 0 {
		return mostUrgentState(sessions)
	}
	if wt.IsMain || wt.IsBare {
		return ""
	}
	dirty := wt.UncommittedChanges > 0 || wt.Status == git.StatusConflict
	switch {
	case wt.Prunable:
		return StateOrphaned
	case dirty:
		return unfinishedState(wt.LastCommitAt, now, staleAfter)
	case wt.Fresh:
		return StateParked
	case wt.Merged:
		return StateLanded
	case wt.RemoteGone:
		return StateOrphaned
	case wt.Ahead > 0 || wt.Unpushed:
		return unfinishedState(wt.LastCommitAt, now, staleAfter)
	default:
		return StateParked
	}
}

// unfinishedState tells parked work from work at risk of being forgotten. A
// worktree whose last commit time is unknown is parked.
func unfinishedState(lastCommit, now time.Time, staleAfter time.Duration) WorktreeState {
	if !lastCommit.IsZero() && now.Sub(lastCommit) >= staleAfter {
		return StateAtRisk
	}
	return StateParked
}

// sessionState is the state a single live session gives its worktree. A status
// other than waiting or busy counts as resting.
func sessionState(s Session) WorktreeState {
	switch s.Status {
	case StatusWaiting:
		return StateNeedsYou
	case StatusBusy:
		return StateActive
	case StatusIdle:
		return StateResting
	}
	return StateResting
}

// mostUrgentState returns the most urgent state among sessions, which must not
// be empty.
func mostUrgentState(sessions []Session) WorktreeState {
	states := make([]WorktreeState, len(sessions))
	for i, s := range sessions {
		states[i] = sessionState(s)
	}
	return slices.MinFunc(states, func(a, b WorktreeState) int { return a.Urgency() - b.Urgency() })
}
