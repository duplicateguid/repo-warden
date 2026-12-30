package git

// The clean-up of a merged branch has to know what origin had of it: a commit
// beyond that was never pushed. The fetch of a sync prunes the only record of
// it, origin/<branch>, so it is read before that. It is then kept under a ref of
// Arcanum's own, since a clean-up can stop, for uncommitted changes for one, and
// be finished by a later sync.

import (
	"context"
	"strings"
)

// prunedRefsPrefix is followed by the name of a branch whose remote-tracking ref
// a sync has seen being pruned. The ref under it is the commit that was there.
const prunedRefsPrefix = "refs/arcanum/pruned/"

func prunedRef(branch string) string { return prunedRefsPrefix + branch }

// lastPushed returns the commit of origin/<branch> as it was before this sync
// fetches, or as an earlier sync kept it, and "" when neither is there. It is
// also "" for the default branch and a detached HEAD, which no clean-up removes.
func lastPushed(ctx context.Context, repoPath, branch, defaultBranch string) (string, error) {
	if branch == defaultBranch || branch == detachedHead {
		return "", nil
	}
	sha, err := commitOf(ctx, repoPath, remoteRef(branch))
	switch {
	case err != nil:
		return "", err
	case sha != "":
		// The branch is on origin, so what was kept of it is out of date.
		forgetPushed(ctx, repoPath, branch)
		return sha, nil
	}
	return commitOf(ctx, repoPath, prunedRef(branch))
}

// commitOf returns the commit that a ref is at, and "" when there is no such
// ref. A git that was stopped before it answered is an error.
func commitOf(ctx context.Context, repoPath, ref string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", "--quiet", ref)
	if err != nil {
		return "", onlyInterrupted(err)
	}
	return strings.TrimSpace(out), nil
}

// keepPushed keeps what origin/<branch> was at, when the fetch has removed it.
// It does so after a fetch that failed or was stopped too, since that can have
// pruned the ref all the same. When it cannot, a later sync keeps the branch.
func keepPushed(ctx context.Context, repoPath, branch, sha string) {
	if sha == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if exists, err := remoteRefExists(ctx, repoPath, branch); exists || err != nil {
		return
	}
	_, _ = run(ctx, repoPath, gitSubcmdUpdateRef, prunedRef(branch), sha)
}

// forgetPushed drops what was kept of a branch, if anything was.
func forgetPushed(ctx context.Context, repoPath, branch string) {
	_, _ = run(ctx, repoPath, gitSubcmdUpdateRef, "-d", prunedRef(branch))
}
