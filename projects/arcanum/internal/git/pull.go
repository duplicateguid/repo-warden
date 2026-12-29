package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// thisRepository, as the remote of a pull, has it integrate a ref that is
// already here.
const thisRepository = "."

const (
	detailMergeUncommitted = "the branch and its upstream have diverged, and a merge needs a tree without uncommitted changes. Commit, stash or discard them, then pull again"
	detailMergeInTheWay    = "files that git does not track are where the merge would overwrite them. Move them away, then pull again"
	detailMergeHidden      = "a merge could overwrite files marked assume-unchanged. Unmark them with `git update-index --no-assume-unchanged <file>`, then pull again"
)

// ForRetry rewords what FastForward, or a check before a rebase, says for an
// operation that is not a sync: it asks to try again, not to sync.
func ForRetry(err error) error {
	reword := strings.NewReplacer("sync again", "try again", "to sync", "to go on").Replace
	if stopped := (*BlockedError)(nil); errors.As(err, &stopped) {
		block := *stopped.Block
		block.Detail = reword(block.Detail)
		return &BlockedError{Block: &block}
	}
	if stopped := (*notMovedError)(nil); errors.As(err, &stopped) {
		return &notMovedError{status: stopped.status, detail: reword(stopped.detail)}
	}
	return err
}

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

// integrateUpstream updates the current branch from what was fetched, unless it
// lacks nothing: by a fast-forward when it has no commits of its own, and otherwise by the rebase or
// the merge that the user has set.
//
// Neither runs while it could take away something that is not committed: the
// error is then a *BlockedError that names the files, and nothing has moved.
func integrateUpstream(ctx context.Context, repoPath string) error {
	upstream, err := run(ctx, repoPath, gitSubcmdRevParse, "--symbolic-full-name", currentUpstream)
	if err != nil {
		return fmt.Errorf("finding the upstream branch: %w: %s", err, upstream)
	}
	ahead, behind, out, err := upstreamDistance(ctx, repoPath)
	if err != nil {
		return fmt.Errorf("comparing with %s: %w: %s", upstream, err, out)
	}
	if behind == 0 {
		// A rebase would still drop a commit that the upstream removed, and
		// flatten a merge.
		return nil
	}
	branch, err := checkedOutBranch(ctx, repoPath)
	if err != nil {
		return err
	}
	if ahead == 0 {
		ff, err := gitConfig(ctx, repoPath, "pull.ff", "merge.ff")
		if err != nil {
			return err
		}
		if !configOff(ff) {
			return ForRetry(FastForward(ctx, repoPath, branch, upstream))
		}
	}
	p := &pull{repoPath: repoPath, branch: branch, upstream: upstream}
	rebase, err := rebaseArgs(ctx, repoPath, branch)
	switch {
	case err != nil:
		return err
	case rebase != nil:
		return p.rebase(ctx, rebase)
	}
	if ahead > 0 {
		if err := refusal(ctx, repoPath, branch); err != nil {
			return err
		}
	}
	return p.merge(ctx)
}

// checkedOutBranch returns the name that the settings of the checked-out branch
// are under. `rev-parse --abbrev-ref` calls it heads/<name> when a tag has the
// same name.
func checkedOutBranch(ctx context.Context, repoPath string) (string, error) {
	branch, err := run(ctx, repoPath, "branch", "--show-current")
	if err != nil {
		return "", fmt.Errorf("getting branch: %w", err)
	}
	return branch, nil
}

// refusal says why git would not merge two branches that have diverged, whatever
// the working tree is like, and returns nil when it would.
func refusal(ctx context.Context, repoPath, branch string) error {
	ff, err := gitConfig(ctx, repoPath, "pull.ff", "merge.ff")
	if err != nil {
		return err
	}
	if ff == "only" {
		return errors.New("the branch and its upstream have diverged, and pull.ff or merge.ff allows a fast-forward only. Rebase or merge the branch yourself")
	}
	set, err := gitConfig(ctx, repoPath, "pull.ff", "branch."+branch+".rebase", "pull.rebase")
	if err != nil {
		return err
	}
	if set == "" {
		return errors.New("the branch and its upstream have diverged, and no pull strategy is set. Set pull.rebase to true or false, then pull again")
	}
	return nil
}

// pull is the integration of a fetched upstream into the checked-out branch, by
// a rebase or a merge.
type pull struct{ repoPath, branch, upstream string }

// rebase runs a rebase with the given options. A conflict is left for the user
// to resolve, since they asked for the pull.
func (p *pull) rebase(ctx context.Context, options []string) error {
	if err := readyToRebase(ctx, p.repoPath, p.branch, p.upstream); err != nil {
		return ForRetry(err)
	}
	command, err := rebaseCommand(ctx, p.repoPath, p.branch, p.upstream, options...)
	if err != nil {
		return ForRetry(err)
	}
	out, err := run(ctx, p.repoPath, command...)
	if err == nil {
		return nil
	}
	failed := fmt.Errorf(gitOutputErrorFormat, err, out)
	cleanup := context.WithoutCancel(ctx)
	if !mayBeRebasing(cleanup, p.repoPath) {
		if reason := whyNotRebased(cleanup, p.repoPath, p.branch, p.upstream, failed); reason != nil {
			return ForRetry(reason)
		}
		return failed
	}
	if boundedexec.Interrupted(err) || boundedexec.Signaled(err) {
		// One that was stopped has nothing to resolve.
		return p.abort(cleanup, failed)
	}
	return failed
}

// abort aborts a rebase that was stopped, and says how to go on when that fails.
func (p *pull) abort(ctx context.Context, failed error) error {
	abortErr := AbortRebase(ctx, p.repoPath)
	switch {
	case mayBeRebasing(ctx, p.repoPath):
		return fmt.Errorf("the rebase was stopped and could not be aborted, so it is still in progress. Finish it with `git rebase --continue`, or abort it with `git rebase --abort`: %w", errors.Join(failed, abortErr))
	case abortErr != nil || !p.isCheckedOut(ctx):
		return fmt.Errorf("the rebase was stopped, and aborting it failed part-way, which can leave no branch checked out. Go back with `git checkout %s`: %w", p.branch, errors.Join(failed, abortErr))
	}
	return failed
}

func (p *pull) isCheckedOut(ctx context.Context) bool {
	current, err := checkedOutBranch(ctx, p.repoPath)
	return err == nil && current == p.branch
}

// merge runs `git pull` on what was fetched, for git to read the rest of the
// settings, and to refuse when there are none.
func (p *pull) merge(ctx context.Context) error {
	settings, err := plainMergeSettings(ctx, p.repoPath, p.branch)
	if err != nil {
		return ForRetry(err)
	}
	update, err := p.readyToMerge(ctx)
	if err != nil {
		return ForRetry(err)
	}
	out, err := run(ctx, p.repoPath, append(settings, gitSubcmdPull, flagNoAutoStash, flagNoRecurse, thisRepository, p.upstream)...)
	if err == nil {
		return nil
	}
	failed := fmt.Errorf(gitOutputErrorFormat, err, out)
	return ForRetry(p.whyNotMerged(context.WithoutCancel(ctx), update, failed))
}

// readyToMerge returns a *BlockedError when a merge of the upstream, or the
// abort of one, could take away something that is not committed. The merge has
// to follow at once. It returns what the merge brings in.
func (p *pull) readyToMerge(ctx context.Context) (*fileUpdate, error) {
	hidden, err := AssumedUnchanged(ctx, p.repoPath)
	if err != nil {
		return nil, err
	}
	if len(hidden) > 0 {
		return nil, blocked(SyncBlockHidden, p.branch, detailMergeHidden, hidden)
	}
	// Git writes what the upstream changed since the branches parted.
	writes, err := writesSinceFork(ctx, p.repoPath, p.upstream)
	if err != nil {
		return nil, err
	}
	submodules, err := submodulesReplaced(ctx, p.repoPath, writes)
	if err != nil {
		return nil, err
	}
	if len(submodules) > 0 {
		return nil, blocked(SyncBlockInTheWay, p.branch, detailSubmodule, submodules)
	}
	update := &fileUpdate{repoPath: p.repoPath, branch: p.branch, ref: p.upstream, writes: writes}
	present := slices.DeleteFunc(slices.Clone(writes), func(w write) bool { return w.to == modeNone })
	untracked, err := untrackedAtWrites(ctx, p.repoPath, present)
	if err != nil {
		return nil, err
	}
	if len(untracked) > 0 {
		return nil, blocked(SyncBlockInTheWay, p.branch, detailMergeInTheWay, untracked)
	}
	uncommitted, err := UncommittedFiles(ctx, p.repoPath)
	if err != nil {
		return nil, err
	}
	if len(uncommitted) > 0 {
		return nil, blocked(SyncBlockUncommitted, p.branch, detailMergeUncommitted, uncommitted)
	}
	return update, nil
}

// whyNotMerged returns what a failed merge left behind when it stopped part-way,
// and otherwise failed. A conflict is left for the user to resolve.
func (p *pull) whyNotMerged(ctx context.Context, update *fileUpdate, failed error) error {
	if busy, err := operationInProgress(ctx, p.repoPath); err != nil || busy {
		return errors.Join(failed, err)
	}
	after, err := update.localFiles(ctx)
	if err != nil {
		return errors.Join(failed, err)
	}
	if partial := update.leftBehind(ctx, after, failed.Error()); partial != nil {
		return partial
	}
	return failed
}

// rebaseArgs returns the options of the rebase that a pull of the branch is set
// to do, or nil for a merge. It names no upstream: git then finds where the branch
// forked from its upstream, as a pull does, which a pull from this repository
// would not.
func rebaseArgs(ctx context.Context, repoPath, branch string) ([]string, error) {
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
		return []string{"--rebase-merges"}, nil
	default:
		return []string{}, nil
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
