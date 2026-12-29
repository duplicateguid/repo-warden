package git

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"
)

// worktreeRead is a worktree whose status could be read.
type worktreeRead struct {
	*WorktreeInfo
	tree treeStatus
}

// enrichWorktrees fills in what git says about the live ones among the
// worktrees of the repository at repoPath. Each is asked for its status, and
// the rest is asked of the repository for all of them at once: they share its
// commits and refs. Its caller has a reading, which fails when a command here
// was stopped.
func enrichWorktrees(ctx context.Context, repoPath string, worktrees []WorktreeInfo) {
	var reads []worktreeRead
	for i := range worktrees {
		if tree, ok := readWorktree(ctx, &worktrees[i]); ok {
			reads = append(reads, worktreeRead{WorktreeInfo: &worktrees[i], tree: tree})
		}
	}
	addHistory(ctx, repoPath, reads)
	addMerged(ctx, repoPath, reads)
}

// readWorktree fills in the working-tree status of a worktree. ok is false when
// there is none to read.
func readWorktree(ctx context.Context, wt *WorktreeInfo) (tree treeStatus, ok bool) {
	if wt.IsBare || wt.Prunable {
		return treeStatus{}, false
	}
	if _, err := os.Stat(wt.Path); err != nil {
		wt.Prunable = true
		wt.PrunableReason = "working directory missing"
		return treeStatus{}, false
	}
	tree, err := readStatus(ctx, wt.Path, "--untracked-files="+untrackedFilesNormal)
	if err != nil {
		wt.Status = StatusClean
		return treeStatus{}, false
	}
	wt.Status = tree.status()
	wt.UncommittedChanges = tree.changes
	wt.Ahead, wt.Behind, wt.HasUpstream = tree.ahead, tree.behind, tree.compared
	wt.RemoteGone = tree.upstreamGone()
	return tree, true
}

// addHistory fills in the last commit of each worktree and whether it is on a
// remote.
func addHistory(ctx context.Context, repoPath string, reads []worktreeRead) {
	heads := headsOf(reads)
	commits := commitsAt(ctx, repoPath, heads)
	// No commit counts as unpushed when git cannot tell.
	unpushed, _ := notReachableFrom(ctx, repoPath, heads, "--remotes")
	for _, read := range reads {
		read.LastCommit = commits[read.tree.head]
		read.LastCommitAt = read.LastCommit.At
		read.Unpushed = unpushed[read.tree.head]
	}
}

// addMerged finds the linked worktrees whose HEAD has been merged into the
// default branch, and those among them that are fresh. A worktree on the
// default branch itself is never considered merged, nor is one with a conflict.
func addMerged(ctx context.Context, repoPath string, reads []worktreeRead) {
	var linked []worktreeRead
	for _, read := range reads {
		if !read.IsMain && !read.tree.conflict && read.tree.head != "" {
			linked = append(linked, read)
		}
	}
	if len(linked) == 0 {
		return
	}
	defaultBranch, err := GetDefaultBranch(ctx, repoPath)
	if err != nil {
		return
	}
	target := resolveDefaultRef(ctx, repoPath, defaultBranch)
	if target == "" {
		return
	}
	unmerged, ok := notReachableFrom(ctx, repoPath, headsOf(linked), target)
	if !ok {
		return
	}
	for _, read := range linked {
		read.Merged = read.Branch != defaultBranch && !unmerged[read.tree.head]
		read.Fresh = read.Merged && read.tree.changes == 0 && freshBranch(ctx, repoPath, read.Branch, read.tree.upstream)
	}
}

// headsOf returns the commits the worktrees are at, each once.
func headsOf(reads []worktreeRead) []string {
	seen := map[string]bool{"": true}
	var heads []string
	for _, read := range reads {
		if head := read.tree.head; !seen[head] {
			seen[head] = true
			heads = append(heads, head)
		}
	}
	return heads
}

// commitsAt returns the subject and committer time of the commits with these
// ids. One that cannot be read is not in the result.
func commitsAt(ctx context.Context, repoPath string, ids []string) map[string]Commit {
	if len(ids) == 0 {
		return nil
	}
	// A NUL separates the fields: a subject cannot hold one.
	args := append([]string{"log", "--no-walk=unsorted", "--format=%H%x00%ct%x00%s"}, ids...)
	out, err := answer(ctx, repoPath, append(args, endOfOptions)...)
	if err != nil {
		return nil
	}
	commits := make(map[string]Commit, len(ids))
	for line := range strings.Lines(out) {
		id, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\x00")
		stamp, subject, _ := strings.Cut(rest, "\x00")
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil {
			continue
		}
		commits[id] = Commit{Subject: subject, At: time.Unix(seconds, 0).UTC()}
	}
	return commits
}

// notReachableFrom returns those of the commits with these ids that revision, a
// ref or an option that stands for several, does not contain. ok is false when
// git cannot tell.
func notReachableFrom(ctx context.Context, repoPath string, ids []string, revision string) (missing map[string]bool, ok bool) {
	if len(ids) == 0 {
		return nil, true
	}
	// Git lists every commit that revision lacks. A commit that revision
	// contains is not listed, and neither are its ancestors.
	args := append([]string{gitRevList}, ids...)
	out, err := answer(ctx, repoPath, append(args, "--not", revision, endOfOptions)...)
	if err != nil {
		return nil, false
	}
	asked := make(map[string]bool, len(ids))
	for _, id := range ids {
		asked[id] = true
	}
	missing = map[string]bool{}
	for line := range strings.Lines(out) {
		if id := strings.TrimSpace(line); asked[id] {
			missing[id] = true
		}
	}
	return missing, true
}

// resolveDefaultRef returns a ref for the default branch that exists in the
// repository, preferring the local branch over its remote.
func resolveDefaultRef(ctx context.Context, repoPath, defaultBranch string) string {
	for _, ref := range []string{defaultBranch, remoteOriginPrefix + defaultBranch} {
		_, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", "--quiet", ref)
		if err == nil {
			return ref
		}
	}
	return ""
}
