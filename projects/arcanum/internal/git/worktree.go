package git

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// WorktreeInfo describes a single git worktree linked to a repository.
type WorktreeInfo struct {
	Path               string     `json:"path"`
	Branch             string     `json:"branch"`
	Head               string     `json:"head"`
	IsMain             bool       `json:"isMain"`
	IsBare             bool       `json:"isBare"`
	Detached           bool       `json:"detached"`
	Locked             bool       `json:"locked"`
	LockReason         string     `json:"lockReason,omitempty"`
	Prunable           bool       `json:"prunable"`
	PrunableReason     string     `json:"prunableReason,omitempty"`
	Merged             bool       `json:"merged"`
	Status             RepoStatus `json:"status"`
	UncommittedChanges int        `json:"uncommittedChanges"`
	// Ahead and Behind count commits against the branch's upstream; both are
	// zero when it has none.
	Ahead  int `json:"ahead"`
	Behind int `json:"behind"`
	// LastCommitAt is the committer time of HEAD, zero when unknown.
	LastCommitAt time.Time `json:"lastCommitAt,omitzero"`
	// RemoteGone reports that the upstream branch was deleted on the remote.
	RemoteGone bool `json:"remoteGone"`
	// Unpushed reports that HEAD has commits that are on no remote, which Ahead
	// misses for a branch without an upstream. It is not part of the API.
	Unpushed bool `json:"-"`
}

const (
	gitRefHead = "HEAD"
	// upstreamTrackGone is what %(upstream:track) prints for a deleted upstream.
	upstreamTrackGone = "[gone]"
)

// ListWorktrees returns the worktrees linked to the repository at repoPath,
// including per-worktree working-tree status. The first entry is always the
// main worktree.
func ListWorktrees(repoPath string) ([]WorktreeInfo, error) {
	worktrees, err := listWorktreesRaw(repoPath)
	if err != nil {
		return nil, err
	}
	defaultBranch, _ := GetDefaultBranch(repoPath)
	for i := range worktrees {
		enrichWorktreeStatus(&worktrees[i], defaultBranch)
	}
	return worktrees, nil
}

// listWorktreesRaw parses the worktree list without computing per-worktree
// status. The first entry is always the main worktree.
func listWorktreesRaw(repoPath string) ([]WorktreeInfo, error) {
	out, err := runner.Run(repoPath, gitSubcmdWorktree, "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("listing worktrees: %w: %s", err, out)
	}

	worktrees := parseWorktreeList(out)
	for i := range worktrees {
		worktrees[i].IsMain = i == 0
	}
	return worktrees, nil
}

// parseWorktreeList parses the output of `git worktree list --porcelain`.
func parseWorktreeList(out string) []WorktreeInfo {
	var worktrees []WorktreeInfo
	var current *WorktreeInfo

	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			if current != nil {
				worktrees = append(worktrees, *current)
				current = nil
			}
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			if current != nil {
				worktrees = append(worktrees, *current)
			}
			current = &WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")}
			continue
		}
		if current != nil {
			applyWorktreeAttr(current, line)
		}
	}
	if current != nil {
		worktrees = append(worktrees, *current)
	}
	return worktrees
}

// applyWorktreeAttr sets a single porcelain attribute on a worktree entry.
func applyWorktreeAttr(wt *WorktreeInfo, line string) {
	attr, rest, _ := strings.Cut(line, " ")
	switch attr {
	case gitRefHead:
		wt.Head = shortSHA(rest)
	case "branch":
		wt.Branch = strings.TrimPrefix(rest, "refs/heads/")
	case "bare":
		wt.IsBare = true
	case "detached":
		wt.Detached = true
	case "locked":
		wt.Locked = true
		wt.LockReason = rest
	case "prunable":
		wt.Prunable = true
		wt.PrunableReason = rest
	}
}

// enrichWorktreeStatus computes the working-tree status for a live worktree,
// including whether its branch has been merged into the default branch.
func enrichWorktreeStatus(wt *WorktreeInfo, defaultBranch string) {
	if wt.IsBare || wt.Prunable {
		return
	}
	_, err := os.Stat(wt.Path)
	if err != nil {
		wt.Prunable = true
		wt.PrunableReason = "working directory missing"
		return
	}

	statusOut, err := runner.Run(wt.Path, "status", "--porcelain")
	if err != nil {
		wt.Status = StatusClean
		return
	}
	wt.UncommittedChanges = countUncommitted(statusOut)
	enrichWorktreeHistory(wt)
	if detectConflicts(statusOut) {
		wt.Status = StatusConflict
		return
	}
	wt.Status = determineStatus(wt.UncommittedChanges, wt.Ahead, wt.Behind)
	if !wt.IsMain {
		wt.Merged = worktreeMerged(wt.Path, wt.Branch, defaultBranch)
	}
}

// enrichWorktreeHistory fills in the commit and upstream details of a worktree
// whose directory exists.
func enrichWorktreeHistory(wt *WorktreeInfo) {
	wt.Ahead, wt.Behind = parseAheadBehind(wt.Path)
	wt.LastCommitAt = lastCommitTime(wt.Path)
	wt.RemoteGone = upstreamGone(wt.Path, wt.Branch)
	wt.Unpushed = hasUnpushedCommits(wt.Path)
}

// lastCommitTime returns the committer time of HEAD in UTC, or the zero time
// when there is none.
func lastCommitTime(wtPath string) time.Time {
	out, err := runner.Run(wtPath, "log", "-1", "--format=%ct", gitRefHead)
	if err != nil {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// upstreamGone reports whether branch tracks an upstream whose ref no longer
// exists, as after a pruning fetch of a deleted remote branch.
func upstreamGone(wtPath, branch string) bool {
	if branch == "" {
		return false
	}
	out, err := runner.Run(wtPath, "for-each-ref", "--format=%(upstream:track)", "refs/heads/"+branch)
	return err == nil && strings.TrimSpace(out) == upstreamTrackGone
}

// hasUnpushedCommits reports whether HEAD has commits that no remote-tracking
// ref contains. It is false when git cannot tell.
func hasUnpushedCommits(wtPath string) bool {
	out, err := runner.Run(wtPath, "rev-list", "--count", gitRefHead, "--not", "--remotes")
	if err != nil {
		return false
	}
	count, err := strconv.Atoi(strings.TrimSpace(out))
	return err == nil && count > 0
}

// worktreeMerged reports whether the worktree's HEAD has already been merged
// into the repository's default branch. A worktree checked out on the default
// branch itself is never considered merged.
func worktreeMerged(wtPath, branch, defaultBranch string) bool {
	if defaultBranch == "" || branch == defaultBranch {
		return false
	}
	target := resolveDefaultRef(wtPath, defaultBranch)
	if target == "" {
		return false
	}
	_, err := runner.Run(wtPath, "merge-base", "--is-ancestor", gitRefHead, target)
	return err == nil
}

// resolveDefaultRef returns a ref for the default branch that exists in the
// worktree's object store, preferring the local branch over its remote.
func resolveDefaultRef(wtPath, defaultBranch string) string {
	for _, ref := range []string{defaultBranch, remoteOriginPrefix + defaultBranch} {
		_, err := runner.Run(wtPath, gitSubcmdRevParse, "--verify", "--quiet", ref)
		if err == nil {
			return ref
		}
	}
	return ""
}

// IsStaleWorktree reports whether a worktree should be cleaned up by a prune:
// either its working directory is gone, or its branch is merged into the
// default branch and the worktree is clean (no uncommitted changes, conflicts,
// or lock). Dirty merged worktrees are preserved — work may have continued
// after the merge.
func IsStaleWorktree(wt *WorktreeInfo) bool {
	if wt.IsMain {
		return false
	}
	if wt.Prunable {
		return true
	}
	return wt.Merged && !wt.Locked && wt.UncommittedChanges == 0 && wt.Status != StatusConflict
}

// RemoveWorktree removes the worktree at worktreePath from the repository at
// repoPath. When force is true, removal proceeds even if the worktree is dirty
// or locked. The path follows "--" so git can never read it as an option.
func RemoveWorktree(repoPath, worktreePath string, force bool) error {
	args := []string{gitSubcmdWorktree, "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, endOfOptions, worktreePath)
	if out, err := runner.Run(repoPath, args...); err != nil {
		return fmt.Errorf("removing worktree: %w: %s", err, out)
	}
	return nil
}

// PruneWorktrees removes administrative entries for worktrees whose working
// directories no longer exist.
func PruneWorktrees(repoPath string) error {
	if out, err := runner.Run(repoPath, gitSubcmdWorktree, "prune"); err != nil {
		return fmt.Errorf("pruning worktrees: %w: %s", err, out)
	}
	return nil
}

// PruneStaleWorktrees cleans up stale worktrees: it removes merged, clean
// worktrees and prunes administrative entries whose working directories are
// gone. Dirty, locked, unmerged, or conflicted worktrees are left untouched.
func PruneStaleWorktrees(repoPath string) error {
	worktrees, err := ListWorktrees(repoPath)
	if err != nil {
		return err
	}
	for i := range worktrees {
		wt := &worktrees[i]
		if wt.Prunable || !IsStaleWorktree(wt) {
			continue
		}
		if rmErr := RemoveWorktree(repoPath, wt.Path, false); rmErr != nil {
			return rmErr
		}
	}
	return PruneWorktrees(repoPath)
}

// shortSHA truncates a full commit SHA to 7 characters.
func shortSHA(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
