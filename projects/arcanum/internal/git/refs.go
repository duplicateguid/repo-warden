package git

// Git looks a short name up among the tags first, so a tag called like a branch,
// or like origin/<branch>, would be read in its place, with a warning mixed into
// the output. What git is to read as a revision is therefore named in full, and
// the name of the checked-out branch is read in a way that a tag does not alter.

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const (
	localRefsPrefix        = "refs/heads/"
	remoteRefsOriginPrefix = "refs/remotes/origin/"
	// remoteOriginPrefix is for messages: git is given remoteRef.
	remoteOriginPrefix = "origin/"
	// detachedHead stands for the branch when HEAD is detached.
	detachedHead    = "HEAD"
	flagShowCurrent = "--show-current"
)

// localRef is the full name of a local branch.
func localRef(branch string) string { return localRefsPrefix + branch }

// remoteRef is the full name of the remote-tracking ref of a branch on origin.
func remoteRef(branch string) string { return remoteRefsOriginPrefix + branch }

// shortRef is a full ref name of a branch as users write it, for messages.
func shortRef(ref string) string {
	if branch, ok := strings.CutPrefix(ref, localRefsPrefix); ok {
		return branch
	}
	return strings.TrimPrefix(ref, "refs/remotes/")
}

// checkedOutBranch returns the checked-out branch, or "HEAD" when detached.
// `rev-parse --abbrev-ref` would call it heads/<name> when a tag has the same
// name.
func checkedOutBranch(ctx context.Context, r Runner, repoPath string) (string, error) {
	branch, err := r.Run(ctx, repoPath, "branch", flagShowCurrent)
	if err != nil {
		return "", fmt.Errorf("getting current branch: %w", err)
	}
	if branch = strings.TrimSpace(branch); branch == "" {
		return detachedHead, nil
	}
	return branch, nil
}

// answeredNo reports whether err is git's answer "no" to a yes-or-no question
// such as `merge-base --is-ancestor`, which is exit code 1. Any other failure
// says nothing about the question.
func answeredNo(err error) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
