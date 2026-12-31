// Package familiar describes live agent sessions ("familiars") and the
// worktrees they are in. internal/tsgen generates the dashboard's types from
// these.
//
// Entry points: NewCache, Join, ReadLineage and PlanPrune.
package familiar

import (
	"slices"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

// SessionStatus is what a live session is doing.
type SessionStatus string

const (
	StatusBusy    SessionStatus = "busy"
	StatusIdle    SessionStatus = "idle"
	StatusWaiting SessionStatus = "waiting"
)

// Origin says who made a session or worktree. A row with a session takes the
// session's origin; a worktree without one is "claude" when it is under
// <repo>/.claude/worktrees, otherwise "user".
type Origin string

const (
	OriginClaudeDesktop Origin = "claude-desktop"
	OriginClaudeCLI     Origin = "claude-cli"
	OriginClaude        Origin = "claude"
	OriginUser          Origin = "user"
	OriginUnknown       Origin = "unknown"
)

// WorktreeState is the state of a worktree, or of a session in no tracked repo.
type WorktreeState string

const (
	StateNeedsYou WorktreeState = "needs-you"
	StateActive   WorktreeState = "active"
	StateResting  WorktreeState = "resting"
	StateAtRisk   WorktreeState = "at-risk"
	StateParked   WorktreeState = "parked"
	StateLanded   WorktreeState = "landed"
	StateOrphaned WorktreeState = "orphaned"
)

// urgencyOrder lists the states, most urgent first.
var urgencyOrder = []WorktreeState{
	StateNeedsYou, StateActive, StateResting, StateAtRisk, StateParked, StateLanded, StateOrphaned,
}

// WorktreeStates returns every state, most urgent first.
func WorktreeStates() []WorktreeState {
	return slices.Clone(urgencyOrder)
}

// Urgency ranks a state: the lower the number, the more urgent. An unknown or
// empty state ranks after every known one.
func (s WorktreeState) Urgency() int {
	if i := slices.Index(urgencyOrder, s); i >= 0 {
		return i
	}
	return len(urgencyOrder)
}

const (
	// EventFamiliarChanged is a silent live-refresh signal: sessions or
	// worktree states changed.
	EventFamiliarChanged notification.EventType = "familiar_changed"
	// EventSessionWaiting is a user-facing notification: a session started
	// waiting for the user.
	EventSessionWaiting = notification.EventSessionWaiting
	// SessionWaitingCategory is the preference category of EventSessionWaiting,
	// which notification.CategoryOf looks up because the type name has no
	// "category." prefix.
	SessionWaitingCategory = notification.CategorySystem
)

// Session is one live agent session.
type Session struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Cwd    string        `json:"cwd"`
	Status SessionStatus `json:"status"`
	// WaitingFor is set only while Status is "waiting".
	WaitingFor  string    `json:"waitingFor,omitempty"`
	StatusSince time.Time `json:"statusSince"`
	StartedAt   time.Time `json:"startedAt"`
	Origin      Origin    `json:"origin"`
	// HostSessionID is the desktop app's own id for a session it runs, which
	// its links name. Any other form than the app's is dropped on reading.
	HostSessionID string `json:"hostSessionId,omitempty"`
	// PID is the process running the session. It is not sent.
	PID int `json:"-"`
}

// PRRef points at the pull request of a worktree's branch.
type PRRef struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	// State is as GitHub reports it: OPEN, CLOSED or MERGED.
	State   string `json:"state"`
	IsDraft bool   `json:"isDraft"`
	Title   string `json:"title,omitempty"`
	// Checks sums up the checks of the head commit: "pass", "fail" or
	// "pending". It is absent without checks.
	Checks string `json:"checks,omitempty"`
	// Review is GitHub's review decision: APPROVED, CHANGES_REQUESTED or
	// REVIEW_REQUIRED.
	Review string `json:"review,omitempty"`
}

// Cleanup is what a prune that does not include parked worktrees would do with
// a linked worktree.
type Cleanup struct {
	WouldRemove bool `json:"wouldRemove"`
	// KeptReason says why the worktree would be kept; empty when WouldRemove.
	KeptReason string `json:"keptReason,omitempty"`
}

// Familiar is one row of GET /api/familiars: a live session (with its worktree
// when it is in a tracked repo), or a linked worktree with no live session.
type Familiar struct {
	// ID is stable across reads and restarts: "<repoId>:<worktree path>" for a
	// row with a worktree, else the session id. Sessions sharing a worktree
	// after the first to start add "#<session id>".
	ID    string        `json:"id"`
	State WorktreeState `json:"state"`
	// StateSince is the session's StatusSince, or the last commit time without
	// a session.
	StateSince time.Time `json:"stateSince,omitzero"`
	Origin     Origin    `json:"origin"`
	// RepoID, RepoName and Worktree are empty for an unattached session.
	RepoID   string            `json:"repoId,omitempty"`
	RepoName string            `json:"repoName,omitempty"`
	Session  *Session          `json:"session,omitempty"`
	Worktree *git.WorktreeInfo `json:"worktree,omitempty"`
	PR       *PRRef            `json:"pr,omitempty"`
	// NothingToLose marks a parked worktree that is clean, fully pushed, not
	// locked, holds nothing else and has no live session: a prune that asks
	// for parked worktrees removes it. Absent means false.
	NothingToLose bool `json:"nothingToLose,omitempty"`
	// Cleanup is what a clean-up without parked worktrees would do with this
	// row's worktree, as Pruner.Preview decides it. It is absent for a main or
	// bare checkout and for a row without a worktree.
	Cleanup *Cleanup `json:"cleanup,omitempty"`
	// Parent is the id of the session that started this row's session or
	// subagent worktree, when that session is listed. Otherwise ParentName is
	// its desktop title or remembered name, when one is known. At most one of the two is set.
	Parent     string `json:"parent,omitempty"`
	ParentName string `json:"parentName,omitempty"`
}

// ListResponse is the body of GET /api/familiars. Slices are sent as [] rather
// than null.
type ListResponse struct {
	// Available is false when there is no session registry.
	Available bool `json:"available"`
	// ToolFound is true when the user directory of Claude Code or Copilot
	// exists. The destination is hidden without it.
	ToolFound bool `json:"toolFound"`
	// Rows are the rows in tracked repos, most urgent first. A main checkout
	// appears only while it has a live session.
	Rows []Familiar `json:"rows"`
	// Unattached are the sessions whose directory is in no tracked repo.
	Unattached []Familiar `json:"unattached"`
	// Counts covers Rows and Unattached and has every state as a key. The count
	// of "needs-you" is therefore the number of waiting sessions, which the
	// Summons shows.
	Counts map[WorktreeState]int `json:"counts"`
	// SessionsCheckedAt is when the session registry was last read, and
	// WorktreesReadAt when the least recently read repository's worktrees
	// were. Each is absent when there was no such read.
	SessionsCheckedAt *time.Time `json:"sessionsCheckedAt,omitempty"`
	WorktreesReadAt   *time.Time `json:"worktreesReadAt,omitempty"`
}

// Worktree is one entry of the per-repo worktrees response.
type Worktree struct {
	git.WorktreeInfo
	// State is empty for a main or bare worktree that has no live session.
	State      WorktreeState `json:"state,omitempty"`
	StateSince time.Time     `json:"stateSince,omitzero"`
	// Session is the most urgent live session in this worktree.
	Session *Session `json:"session,omitempty"`
	PR      *PRRef   `json:"pr,omitempty"`
	// NothingToLose is as on Familiar.
	NothingToLose bool `json:"nothingToLose,omitempty"`
}

// RepoSummary is what the repo list adds to each git.RepoInfo: embed both in
// the response struct.
type RepoSummary struct {
	// WorktreeState is the most urgent state among the repo's worktrees. Only
	// the repo list sends this and WorktreeCount.
	WorktreeState WorktreeState `json:"worktreeState,omitempty"`
	// WorktreeCount counts linked worktrees, not the main checkout.
	WorktreeCount int `json:"worktreeCount"`
}

// TerminalRequest is the body of POST /api/repos/{id}/terminal. Without a path
// the main checkout opens.
type TerminalRequest struct {
	Path string `json:"path,omitempty"`
}

// OpenMethod is how a terminal request or POST /api/familiars/{sessionId}/resume
// was met.
type OpenMethod string

const (
	MethodTerminal  OpenMethod = "terminal-emulator"
	MethodClipboard OpenMethod = "clipboard"
)

// TerminalResponse is the body of POST /api/repos/{id}/terminal.
type TerminalResponse struct {
	Method OpenMethod `json:"method" ts:"Exclude<OpenMethod, 'clipboard'>"`
	// Terminal is the terminal emulator whose window was opened.
	Terminal string `json:"terminal"`
}

// ResumeResponse is the body of POST /api/familiars/{sessionId}/resume.
type ResumeResponse struct {
	Method OpenMethod `json:"method"`
	// Terminal is the terminal emulator whose window was opened.
	Terminal string `json:"terminal,omitempty"`
	// Command is the command to copy when no window could be opened.
	Command string `json:"command,omitempty"`
}

// PruneSkip is a worktree a prune left in place, and why.
type PruneSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// PruneOptions is the optional body of POST /api/repos/{id}/worktrees/prune.
type PruneOptions struct {
	IncludeParked bool `json:"includeParked"`
}

// PruneResponse is the body of POST /api/repos/{id}/worktrees/prune.
type PruneResponse struct {
	Worktrees []Worktree `json:"worktrees"`
	// Removed holds the paths of the removed worktrees.
	Removed []string    `json:"removed"`
	Skipped []PruneSkip `json:"skipped"`
}
