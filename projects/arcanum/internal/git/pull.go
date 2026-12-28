package git

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// thisRepository, as the remote of a pull, has it integrate a ref that is
// already here.
const thisRepository = "."

// Pull fetches every remote and then integrates the upstream of the current
// branch the way `git pull` would, by the user's settings.
//
// The second half is separate from the first so that it is a local write, which
// ending ctx leaves to finish: a `git pull` that is stopped can have written
// half of the files, or have begun a rebase.
func Pull(ctx context.Context, repoPath string) error {
	if err := FetchAll(ctx, packageRunner{}, repoPath); err != nil {
		return err
	}
	submodules := ReadSubmodules(ctx, packageRunner{}, repoPath)
	if err := integrateUpstream(ctx, repoPath); err != nil {
		return err
	}
	return submodules.Update(ctx)
}

// integrateUpstream updates the current branch from what was fetched.
func integrateUpstream(ctx context.Context, repoPath string) error {
	upstream, err := run(ctx, repoPath, gitSubcmdRevParse, "--symbolic-full-name", currentUpstream)
	if err != nil {
		return fmt.Errorf("finding the upstream branch: %w: %s", err, upstream)
	}
	ff, err := gitConfig(ctx, repoPath, "pull.ff", "merge.ff")
	if err != nil {
		return err
	}
	if !configOff(ff) {
		// On its own because it makes no commit, so it never asks for the
		// passphrase of a signing key and can finish on an interrupt too.
		_, err := run(ctx, repoPath, gitSubcmdPull, flagFFOnly, flagNoRecurse, thisRepository, upstream)
		if err == nil || boundedexec.Interrupted(err) {
			return err
		}
	}
	return integrateDiverged(ctx, repoPath, upstream)
}

// integrateDiverged rebases or merges, whichever the user has set for a pull.
func integrateDiverged(ctx context.Context, repoPath, upstream string) error {
	rebase, err := rebaseArgs(ctx, repoPath)
	if err != nil {
		return err
	}
	args := rebase
	if args == nil {
		// Git reads the rest of the settings, and refuses when there are none.
		args = []string{gitSubcmdPull, flagNoRecurse, thisRepository, upstream}
	}
	out, err := run(ctx, repoPath, args...)
	if err == nil {
		return nil
	}
	if rebase != nil && (boundedexec.Interrupted(err) || boundedexec.Signaled(err)) {
		// One that stopped on a conflict is left for the user to resolve. One
		// that was stopped has nothing to resolve.
		_ = AbortRebase(context.WithoutCancel(ctx), repoPath)
	}
	return fmt.Errorf(gitOutputErrorFormat, err, out)
}

// rebaseArgs returns the rebase that a pull of the current branch is set to do,
// or nil for a merge. It names no upstream: git then finds where the branch
// forked from its upstream, as a pull does, which a pull from this repository
// would not.
func rebaseArgs(ctx context.Context, repoPath string) ([]string, error) {
	branch, err := parseBranch(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	ff, err := gitConfig(ctx, repoPath, "pull.ff")
	if err != nil {
		return nil, err
	}
	mode, err := gitConfig(ctx, repoPath, "branch."+branch+".rebase", "pull.rebase")
	if err != nil {
		return nil, err
	}
	switch {
	case mode == "" || configOff(mode) || ff == "only":
		return nil, nil
	case mode == "merges" || mode == "m":
		return []string{gitSubcmdRebase, "--rebase-merges"}, nil
	default:
		return []string{gitSubcmdRebase}, nil
	}
}

// gitConfig returns the value of the first of keys that is set, in lower case,
// and "" when none is.
func gitConfig(ctx context.Context, repoPath string, keys ...string) (string, error) {
	for _, key := range keys {
		out, err := run(ctx, repoPath, "config", "--get", key)
		if boundedexec.Interrupted(err) {
			return "", err
		}
		if err == nil && out == "" {
			// A key without a value is a yes.
			return "true", nil
		}
		if err == nil {
			return strings.ToLower(out), nil
		}
	}
	return "", nil
}

// configOff reports whether a setting is one of git's spellings of no.
func configOff(value string) bool {
	return slices.Contains([]string{"false", "no", "off", "0"}, value)
}

// configOn reports whether a yes-or-no setting is on. One that is not set, or
// that git cannot read as either, is off.
func configOn(ctx context.Context, r Runner, repoPath, key string) (bool, error) {
	out, err := r.Run(ctx, repoPath, "config", "--get", "--type=bool", key)
	return err == nil && out == "true", onlyInterrupted(err)
}
