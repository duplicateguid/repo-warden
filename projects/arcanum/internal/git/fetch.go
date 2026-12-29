package git

import (
	"context"
	"fmt"
	"slices"
)

// FetchAll fetches every remote and removes stale remote-tracking refs.
//
// `git fetch --all` passes over the remotes that are set to be skipped, but a
// pull always fetches the one its branch tracks. That one, and the remotes in
// needed, are therefore fetched by name when they were passed over: what comes
// next would otherwise work from old refs and report success.
func FetchAll(ctx context.Context, r Runner, repoPath string, needed ...string) error {
	if err := runFetch(ctx, r, repoPath, "--all", "--prune"); err != nil {
		return err
	}
	tracked, err := currentRemote(ctx, r, repoPath)
	if err != nil {
		return err
	}
	if tracked != "" && !slices.Contains(needed, tracked) {
		needed = append(needed, tracked)
	}
	for _, remote := range needed {
		skipped, err := skipsFetchAll(ctx, r, repoPath, remote)
		if err != nil {
			return err
		}
		if !skipped {
			continue
		}
		if err := runFetch(ctx, r, repoPath, "--prune", endOfOptions, remote); err != nil {
			return err
		}
	}
	return nil
}

func runFetch(ctx context.Context, r Runner, repoPath string, args ...string) error {
	out, err := r.Run(ctx, repoPath, append([]string{gitSubcmdFetch}, args...)...)
	if err != nil {
		return fmt.Errorf("fetch --prune: %w: %s", err, out)
	}
	return nil
}

// currentRemote returns the remote that the checked-out branch tracks, or "".
func currentRemote(ctx context.Context, r Runner, repoPath string) (string, error) {
	branch, err := r.Run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", gitRefHead)
	if err != nil {
		return "", onlyInterrupted(err)
	}
	remote, err := r.Run(ctx, repoPath, "config", "--get", "branch."+branch+".remote")
	if err != nil {
		return "", onlyInterrupted(err)
	}
	return remote, nil
}

// skipsFetchAll reports whether `git fetch --all` passes over a remote. Git
// gives the setting two names.
func skipsFetchAll(ctx context.Context, r Runner, repoPath, remote string) (bool, error) {
	for _, name := range []string{"skipFetchAll", "skipDefaultUpdate"} {
		if on, err := configOn(ctx, r, repoPath, "remote."+remote+"."+name); on || err != nil {
			return on, err
		}
	}
	return false, nil
}
