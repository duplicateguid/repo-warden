// Package git does arc's git operations: status, branches, fetch, sync, amend and
// worktrees, all through the git binary and never a Git library.
// Every git process starts in the Runner, which gives it a deadline by the kind
// of command; nothing else here may start one.
// Entry points: GetRepoInfo, Fetch, Pull, SyncRepo, ListWorktrees.
package git
