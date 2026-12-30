package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const (
	detailRebaseUncommitted = "the commits of the branch have to be rebased, which uncommitted changes prevent. Commit, stash or discard them, then sync again"
	detailRebaseInTheWay    = "files that git does not track are where a rebase would overwrite them: the update or a commit of the branch writes there. Move them away, then sync again"
	detailRebaseHidden      = "the commits of the branch have to be rebased, which could overwrite files marked assume-unchanged. Unmark them with `git update-index --no-assume-unchanged <file>`, then sync again"
)

// flagStrategyORT is for every rebase. With pull.twohead=ours one that names no
// strategy drops each commit as "already upstream", and `-c pull.twohead` does
// not override it there.
const flagStrategyORT = "--strategy=ort"

// configNoUpdateRefs has a rebase move the checked-out branch alone. With
// rebase.updateRefs, git also moves the other local branches that point at a
// replayed commit, which a sync that fails would not move back.
const configNoUpdateRefs = "rebase.updateRefs=false"

// rebaseSettings returns the settings, as name=value, that turn off what the
// user or the repository has set that would make a rebase lose commits, or move
// another branch. onto is the commit that the rebase goes to; it can bring a
// .gitmodules of its own. label starts the message of a rebase that cannot run.
func rebaseSettings(ctx context.Context, repoPath, label, onto string) ([]string, error) {
	settings := []string{configNoDirectoryRenames, configNoRecurse, configNoUpdateRefs}
	ignored, err := ignoredSubmodules(ctx, repoPath, onto)
	if err != nil {
		return nil, err
	}
	// With ignore=all two commits that only move submodules look like the same
	// patch, and the one of the branch is dropped as applied.
	for _, name := range ignored {
		if strings.Contains(name, "=") {
			// -c takes what follows the first "=" for the value.
			return nil, &notMovedError{
				status: SyncStatusSkipped,
				detail: fmt.Sprintf("%s: the submodule %s has an ignore setting, which cannot be turned off for a name with = in it; remove the setting to sync", label, name),
			}
		}
		settings = append(settings, "submodule."+name+".ignore=none")
	}
	return settings, nil
}

// rebaseCommand returns a rebase with the given options, under rebaseSettings.
func rebaseCommand(ctx context.Context, repoPath, branch, onto string, options ...string) ([]string, error) {
	settings, err := rebaseSettings(ctx, repoPath, branch, onto)
	if err != nil {
		return nil, err
	}
	var command []string
	for _, setting := range settings {
		command = append(command, "-c", setting)
	}
	command = append(command, gitSubcmdRebase, flagNoAutoStash, flagStrategyORT)
	return append(command, options...), nil
}

// ignoredSubmodules names the submodules with an ignore setting: in the config,
// or in the .gitmodules of the working tree or of onto.
func ignoredSubmodules(ctx context.Context, repoPath, onto string) ([]string, error) {
	const prefix, suffix = "submodule.", ".ignore"
	var names []string
	for _, source := range [][]string{nil, {"--file", gitModulesFile}, {"--blob", onto + ":" + gitModulesFile}} {
		args := append([]string{"config"}, source...)
		out, err := answer(ctx, repoPath, append(args, "--name-only", flagNul, "--get-regexp", `^submodule\..*\.ignore$`)...)
		if err != nil {
			// Git fails when it finds none, and when there is no such file.
			if err := onlyInterrupted(err); err != nil {
				return nil, err
			}
			continue
		}
		for _, key := range nulSeparated(out) {
			names = append(names, strings.TrimSuffix(strings.TrimPrefix(key, prefix), suffix))
		}
	}
	return sortedOnce(names), nil
}

// Rebase runs git rebase onto the given ref (e.g. "refs/remotes/origin/main"),
// following no directory rename. It fails when there are uncommitted changes.
// See readyToRebase for what it would overwrite.
func Rebase(ctx context.Context, repoPath, onto string) error {
	return rebaseWith(ctx, repoPath, onto)
}

// rebaseWith is Rebase with further settings, as name=value.
func rebaseWith(ctx context.Context, repoPath, onto string, settings ...string) error {
	command, err := rebaseCommand(ctx, repoPath, "rebase onto "+shortRef(onto), onto, onto)
	if err != nil {
		return err
	}
	for _, setting := range settings {
		command = append([]string{"-c", setting}, command...)
	}
	out, err := run(ctx, repoPath, command...)
	if err != nil {
		return fmt.Errorf("rebase onto %s: %w: %s", shortRef(onto), err, out)
	}
	return nil
}

// AbortRebase aborts an in-progress rebase.
func AbortRebase(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, gitSubcmdRebase, flagAbort)
	if err != nil {
		return fmt.Errorf("rebase abort: %w: %s", err, out)
	}
	return nil
}

// hasCommitsToReplay reports whether the branch has commits that onto lacks. A
// branch without any is fast-forwarded: git can stop a rebase half-way even then,
// for instance when an attribute that it brings makes a file look modified that
// it has just written, and the abort resets the working tree.
func hasCommitsToReplay(ctx context.Context, repoPath, onto string) (bool, error) {
	out, err := answer(ctx, repoPath, gitRevList, "--max-count=1", onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return false, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	return strings.TrimSpace(out) != "", nil
}

// readyToRebase returns a *BlockedError when a rebase of the branch onto the
// commit, or the abort of one, could take away something that is not committed.
// The rebase has to follow at once.
func readyToRebase(ctx context.Context, repoPath, branch, onto string) error {
	hidden, err := AssumedUnchanged(ctx, repoPath)
	if err != nil {
		return err
	}
	if len(hidden) > 0 {
		return blocked(SyncBlockHidden, branch, detailRebaseHidden, hidden)
	}
	if err := inTheWayOfRebase(ctx, repoPath, branch, onto, gitRefHead); err != nil {
		return err
	}
	uncommitted, err := UncommittedFiles(ctx, repoPath)
	if err != nil {
		return err
	}
	if len(uncommitted) > 0 {
		return blocked(SyncBlockUncommitted, branch, detailRebaseUncommitted, uncommitted)
	}
	return nil
}

// inTheWayOfRebase returns a *BlockedError when a rebase onto the commit, with
// the commits of tip replayed, would write over something that git does not
// track, ignored or not, or over a submodule with content. A rebase overwrites an
// ignored file, and has no option to refuse. Whether a file is ignored now says
// nothing: the new base can bring other rules. It also writes its own copy of a
// file that conflicts with a directory (see conflictCopies), and the abort then
// deletes what it put there.
func inTheWayOfRebase(ctx context.Context, repoPath, branch, onto, tip string) error {
	update, err := writesTo(ctx, repoPath, onto)
	if err != nil {
		return err
	}
	replayed, err := writesOfCommits(ctx, repoPath, onto, tip)
	if err != nil {
		return err
	}
	submodules, err := submodulesReplaced(ctx, repoPath, append(update, replayed...))
	if err != nil {
		return err
	}
	if len(submodules) > 0 {
		return blocked(SyncBlockInTheWay, branch, detailSubmodule, submodules)
	}
	put := added(update)
	for _, w := range replayed {
		// A commit that only deletes a path writes nothing there.
		if w.to != modeNone {
			put = append(put, w)
		}
	}
	untracked, err := untrackedAtWrites(ctx, repoPath, put)
	if err != nil {
		return err
	}
	atCopies, err := untrackedAt(ctx, repoPath, conflictCopies(put))
	if err != nil {
		return err
	}
	if untracked = sortedOnce(append(untracked, atCopies...)); len(untracked) > 0 {
		return blocked(SyncBlockInTheWay, branch, detailRebaseInTheWay, untracked)
	}
	return nil
}

// conflictError says that a rebase was aborted.
type conflictError struct {
	err error
	// restore is why the branch is not back at the commit that it was to go to.
	restore error
}

func (e *conflictError) Error() string { return withRestore(e.err.Error(), e.restore) }

// withRestore adds to detail why the branch was not put back, unless it was.
func withRestore(detail string, restoreErr error) string {
	if restoreErr == nil {
		return detail
	}
	return detail + fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
}

// rebaseOrGoBack rebases the branch onto a commit, right after readyToRebase. When
// git cannot, it aborts the rebase, returns the branch to back and gives a
// *conflictError. An abort that fails is left to the user: a hard reset in its
// place would take what they have edited meanwhile.
func rebaseOrGoBack(ctx context.Context, repoPath, branch, onto, back string) error {
	err := Rebase(ctx, repoPath, onto)
	if err == nil {
		return nil
	}
	return goBack(ctx, repoPath, branch, onto, back, err)
}

// goBack is what rebaseOrGoBack does after the rebase failed with rebaseErr.
func goBack(ctx context.Context, repoPath, branch, onto, back string, rebaseErr error) error {
	ctx = context.WithoutCancel(ctx)
	started := mayBeRebasing(ctx, repoPath)
	if !started {
		if reason := whyNotRebased(ctx, repoPath, branch, onto, rebaseErr); reason != nil {
			return reason
		}
	}
	return abortAndRestore(ctx, repoPath, branch, onto, back, started, rebaseErr)
}

// abortAndRestore aborts the rebase of the branch, which failed with rebaseErr,
// and returns the branch to back. started says that the rebase was under way.
func abortAndRestore(ctx context.Context, repoPath, branch, onto, back string, started bool, rebaseErr error) error {
	abortErr := AbortRebase(ctx, repoPath)
	switch {
	case mayBeRebasing(ctx, repoPath):
		return &notMovedError{
			status: SyncStatusFailed,
			detail: fmt.Sprintf("a rebase onto %s stopped and could not be aborted, so it is still in progress. Finish it with `git rebase --continue`, or abort it with `git rebase --abort`: %v", shortRef(onto), errors.Join(abortErr, rebaseErr)),
		}
	case started && (abortErr != nil || !isCheckedOut(ctx, repoPath, branch)):
		// Git reports success when it could not go back to the branch.
		return &notMovedError{
			status: SyncStatusFailed,
			detail: fmt.Sprintf("a rebase onto %s stopped, and aborting it failed part-way, which can leave no branch checked out. The branch is where it was before that rebase: go back to it with `git checkout %s`, then sync again: %v", shortRef(onto), branch, errors.Join(abortErr, rebaseErr)),
		}
	}
	return &conflictError{err: rebaseErr, restore: restoreHead(ctx, repoPath, back)}
}

// whyNotRebased explains by the files why a rebase that failed with rebaseErr did
// not start. It returns nil when they are not the reason.
func whyNotRebased(ctx context.Context, repoPath, branch, onto string, rebaseErr error) error {
	if stopped := (*notMovedError)(nil); errors.As(rebaseErr, &stopped) {
		return stopped
	}
	writes, err := writesTo(ctx, repoPath, onto)
	if err != nil {
		return errors.Join(rebaseErr, err)
	}
	// readyToRebase found no local files, so there were none before.
	u := &fileUpdate{repoPath: repoPath, branch: branch, ref: onto, writes: writes}
	after, err := u.localFiles(ctx)
	if err != nil {
		return errors.Join(rebaseErr, err)
	}
	if partial := u.leftBehind(ctx, after, rebaseErr.Error()); partial != nil {
		return partial
	}
	// A change made after the check.
	err = readyToRebase(ctx, repoPath, branch, onto)
	if err == nil {
		err = u.overHidden(ctx)
	}
	if err == nil {
		return nil
	}
	return joinUnlessBlocked(rebaseErr, err)
}

func isCheckedOut(ctx context.Context, repoPath, branch string) bool {
	current, err := GetCurrentBranch(ctx, repoPath)
	return err == nil && current == branch
}

// mayBeRebasing is IsRebaseInProgress, but yes when that cannot be told.
func mayBeRebasing(ctx context.Context, repoPath string) bool {
	dir, err := gitDir(ctx, repoPath)
	return err != nil || holdsRebase(dir)
}
