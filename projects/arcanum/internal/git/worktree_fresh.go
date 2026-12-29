package git

import (
	"context"
	"strings"
)

const (
	// refHeadsPrefix is where the local branches are.
	refHeadsPrefix = "refs/heads/"
	// reflogCreated starts the reflog entry git writes when it creates a
	// branch.
	reflogCreated = "branch: Created from "
)

// freshBranch reports whether branch was created and has not been used since:
// its reflog holds only its creation, and it has no upstream of its own.
// upstream is the short name of its upstream, "" for none. Any doubt, as with a
// detached HEAD, a missing reflog or a git error, is not fresh.
func freshBranch(ctx context.Context, repoPath, branch, upstream string) bool {
	if branch == "" || !onlyCreated(ctx, repoPath, branch) {
		return false
	}
	return upstream == "" || !tracksOwnBranch(ctx, repoPath, branch)
}

// onlyCreated reports whether the reflog of branch has exactly one entry, its
// creation. An older entry that expired leaves another kind of entry behind.
func onlyCreated(ctx context.Context, repoPath, branch string) bool {
	out, err := run(ctx, repoPath, "reflog", "show", "--format=%gs", refHeadsPrefix+branch, "--")
	if err != nil {
		return false
	}
	entry := strings.TrimSpace(out)
	return strings.HasPrefix(entry, reflogCreated) && !strings.Contains(entry, "\n")
}

// tracksOwnBranch reports whether the upstream of branch is the branch of the
// same name, its copy on a remote. Another upstream, such as the default branch
// that `git worktree add -b x path origin/main` sets, is not its own. It is
// true when git cannot tell.
func tracksOwnBranch(ctx context.Context, repoPath, branch string) bool {
	ref := refHeadsPrefix + branch
	out, err := run(ctx, repoPath, "for-each-ref", "--format=%(upstream:remoteref)", ref)
	return err != nil || strings.TrimSpace(out) == ref
}
