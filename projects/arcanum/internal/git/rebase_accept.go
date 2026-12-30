package git

// The two ends of a kept rebase. Accept pushes what a resolver made of it, after
// checking that it is a finished rebase of the branch that lost nothing.
// RollBack leaves the branch as a sync that aborts the conflict does. Both change
// the repository, so their caller holds its lock.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

// ErrNotAccepted is wrapped by the error of KeptRebase.Accept when the rebase
// is not in a state that can be pushed.
var ErrNotAccepted = errors.New("the result of the rebase is not accepted")

// conflictMarker is a line that git writes around the sides of a conflict, or
// before the base between them. The line of "=" between the sides is not looked
// for: a heading is underlined with the same.
var conflictMarker = regexp.MustCompile(`(?m)^(<{7,}|>{7,}|\|{7,})(?: |\r?$)`)

func notAccepted(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrNotAccepted}, args...)...)
}

// Accept pushes the branch with the result of the rebase, with the same lease as
// a sync. It takes the result only if the rebase has ended and rewrote the
// branch, the branch is checked out, no file is in conflict or has more conflict
// markers than either side had, the new tip descends from Onto and no longer has
// the old commits, and no commit that was to be replayed is gone, which `git
// rebase --skip` and a resolution that takes all of one side would do. Otherwise
// the error wraps ErrNotAccepted and nothing is changed: call RollBack then.
//
// A push that fails is a result with SyncStatusFailed, and the branch is put
// back, as for any sync. After a push the submodules are brought along as a
// sync brings them. An error means that nothing was pushed.
func (k *KeptRebase) Accept(ctx context.Context) (*SyncResult, error) {
	if err := k.check(ctx); err != nil {
		return nil, err
	}
	b := &taskBranch{
		repoPath: k.RepoPath, name: k.Branch, defaultBranch: k.target(),
		remoteSHA: k.RemoteSHA, start: k.Start, back: k.Back,
	}
	result, err := b.push(ctx)
	if err != nil {
		return nil, err
	}
	deleteRef(ctx, k.RepoPath, uncheckedRef(k.Branch))
	changed := result.Status == SyncStatusSynced || headOrNone(context.WithoutCancel(ctx), k.RepoPath) != k.Start
	if syncDone(result, nil) {
		result = k.followSubmodules(ctx, result)
	}
	result.Changed = changed
	return result, nil
}

// followSubmodules updates the submodules after the push. It has no error, since
// what was pushed cannot be rolled back.
func (k *KeptRebase) followSubmodules(ctx context.Context, result *SyncResult) *SyncResult {
	detail := result.Detail
	followed, err := submodulesResult(ctx, k.Submodules.read(k.RepoPath), result)
	if err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: detail + ", but " + err.Error()}
	}
	return followed
}

// check returns why the repository is not what Accept may push.
func (k *KeptRebase) check(ctx context.Context) error {
	if err := k.checkEnded(ctx); err != nil {
		return err
	}
	tip, err := getCurrentHead(ctx, k.RepoPath)
	if err != nil {
		return err
	}
	if err := k.checkRebased(ctx, tip); err != nil {
		return err
	}
	if err := k.checkNothingLost(ctx, tip); err != nil {
		return err
	}
	marked, err := k.markedFiles(ctx, tip)
	if err != nil {
		return err
	}
	if len(marked) > 0 {
		return notAccepted("conflict markers are left in %s", listFiles(marked[:min(len(marked), MaxBlockedFiles)], len(marked)))
	}
	return nil
}

// checkRebased returns why tip is not what a rebase of the branch onto Onto
// makes.
func (k *KeptRebase) checkRebased(ctx context.Context, tip string) error {
	if tip == k.Back || tip == k.OrigHead {
		return notAccepted("%s is where it was before the rebase", k.Branch)
	}
	onTop, err := descendsFrom(ctx, k.RepoPath, tip, k.Onto)
	if err != nil {
		return err
	}
	if !onTop {
		return notAccepted("%s does not descend from %s", k.Branch, shortRef(k.ontoRef()))
	}
	// A rebase makes new commits. A merge of Onto keeps the old ones.
	merged, err := descendsFrom(ctx, k.RepoPath, tip, k.OrigHead)
	if err != nil {
		return err
	}
	if merged {
		return notAccepted("%s was not rebased: it still has the commits that it had", k.Branch)
	}
	return nil
}

// checkNothingLost returns why tip lacks a commit that the rebase was to make.
// Git drops one by itself when its change is in Onto already, and a branch
// stacked on one that was squash-merged is refused for that.
func (k *KeptRebase) checkNothingLost(ctx context.Context, tip string) error {
	made, err := authorIdentities(ctx, k.RepoPath, k.Onto+".."+tip)
	if err != nil {
		return err
	}
	if n := lacking(k.Authors, made); n > 0 {
		return notAccepted("%s is missing a commit that was to be replayed: %d of %d are not on %s", k.Branch, n, len(k.Authors), shortRef(k.ontoRef()))
	}
	// As a sync does after a rebase onto the branch on the remote.
	if !k.OntoDefault && !localCommitsSurvived(ctx, k.RepoPath, k.Branch, k.RemoteSHA, k.Start) {
		return notAccepted("%s has diverged from %s%s: a commit of the branch is gone", k.Branch, remoteOriginPrefix, k.Branch)
	}
	return nil
}

// lacking counts those of wanted that are not in have, each as often as it is
// there.
func lacking(wanted, have []string) int {
	left := map[string]int{}
	for _, one := range have {
		left[one]++
	}
	n := 0
	for _, one := range wanted {
		if left[one] == 0 {
			n++
		}
		left[one]--
	}
	return n
}

// checkEnded returns why the rebase has not ended with the branch checked out
// and no file in conflict.
func (k *KeptRebase) checkEnded(ctx context.Context) error {
	dir, err := gitDir(ctx, k.RepoPath)
	if err != nil {
		return err
	}
	if holdsOperation(dir) {
		return notAccepted(detailInProgress)
	}
	current, err := GetCurrentBranch(ctx, k.RepoPath)
	if err != nil {
		return err
	}
	if current != k.Branch {
		return notAccepted("%s is checked out, not %s", current, k.Branch)
	}
	unmerged, err := unmergedFiles(ctx, k.RepoPath)
	if err != nil {
		return err
	}
	if len(unmerged) > 0 {
		return notAccepted("files are in conflict: %s", listFiles(unmerged[:min(len(unmerged), MaxBlockedFiles)], len(unmerged)))
	}
	return nil
}

// markedFiles lists the files that the commits of tip change and that have more
// conflict markers than the file had on either side. Those are all that can
// have been in conflict, also in a later commit of the rebase than Files names.
func (k *KeptRebase) markedFiles(ctx context.Context, tip string) ([]string, error) {
	writes, err := diffWrites(ctx, k.RepoPath, k.Onto, tip)
	if err != nil {
		return nil, err
	}
	var marked []string
	for _, w := range writes {
		if w.to == modeNone || w.to == modeSubmodule {
			continue
		}
		added, err := k.addsMarkers(ctx, tip, w.path)
		if err != nil {
			return nil, err
		}
		if added {
			marked = append(marked, w.path)
		}
	}
	return marked, nil
}

// addsMarkers reports whether the file has more markers of one kind at tip than
// it had on either side.
func (k *KeptRebase) addsMarkers(ctx context.Context, tip, path string) (bool, error) {
	after, err := markersAt(ctx, k.RepoPath, tip, path)
	if err != nil || len(after) == 0 {
		return false, err
	}
	var sides []map[byte]int
	for _, side := range []string{k.Back, k.Onto} {
		// A side that does not have the file has no markers in it.
		before, err := markersAt(ctx, k.RepoPath, side, path)
		if err = onlyInterrupted(err); err != nil {
			return false, err
		}
		sides = append(sides, before)
	}
	for kind, n := range after {
		if n > sides[0][kind] && n > sides[1][kind] {
			return true, nil
		}
	}
	return false, nil
}

// markersAt counts the conflict markers of a file in a commit, by their first
// character.
func markersAt(ctx context.Context, repoPath, commit, path string) (map[byte]int, error) {
	out, err := answer(ctx, repoPath, gitSubcmdCatFile, "blob", commit+":"+path)
	if err != nil {
		return nil, fmt.Errorf("reading %s at %s: %w", path, commit, err)
	}
	counts := map[byte]int{}
	for _, marker := range conflictMarker.FindAllString(out, -1) {
		counts[marker[0]]++
	}
	return counts, nil
}

// errOnOrigin says that the branch has been pushed since the sync.
var errOnOrigin = errors.New("the branch is on origin")

const detailOnOrigin = "%s has commits that are on origin now, so the rebase is not rolled back"

// RollBack aborts the rebase, or takes back what was made of it, and returns the
// branch to Back. The result is that of a sync which aborted the conflict
// itself. An edit of a tracked file that was made while the rebase was stopped
// is lost with the abort, as with `git rebase --abort`. It runs also after ctx
// has ended.
//
// A branch that has been pushed since the sync stays as it is, and the result is
// SyncStatusSkipped. It returns an error, and leaves the branch alone, when
// another rebase is under way, when going back would write over a file that git
// does not track, or when git cannot do it without overwriting what is not
// committed.
func (k *KeptRebase) RollBack(ctx context.Context) (*SyncResult, error) {
	ctx = context.WithoutCancel(ctx)
	discarded, err := k.takeBack(ctx)
	if errors.Is(err, errOnOrigin) {
		deleteRef(ctx, k.RepoPath, uncheckedRef(k.Branch))
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(detailOnOrigin, k.Branch), Changed: true}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("rolling back the rebase of %s: %w", k.Branch, err)
	}
	deleteRef(ctx, k.RepoPath, uncheckedRef(k.Branch))
	return k.rolledBack(ctx, discarded)
}

// takeBack undoes the rebase, returns the branch to Back and, for a rebase that
// had ended, returns the commit that it discards, or "".
func (k *KeptRebase) takeBack(ctx context.Context) (string, error) {
	dir, err := gitDir(ctx, k.RepoPath)
	if err != nil {
		return "", err
	}
	if holdsRebase(dir) {
		return "", k.abort(ctx)
	}
	tip, err := commitOf(ctx, k.RepoPath, localRef(k.Branch))
	if tip == "" && err == nil {
		err = fmt.Errorf("%s is gone", k.Branch)
	}
	if err != nil || tip == k.Back {
		return "", err
	}
	published, err := k.published(ctx, tip)
	if published {
		return "", errOnOrigin
	}
	if err != nil {
		return "", err
	}
	if tip == k.OrigHead {
		// The rebase was aborted, which leaves what the sync did before it.
		return "", k.moveBack(ctx)
	}
	// A tip without Onto is not what the rebase made: someone else moved the
	// branch, and it stays.
	rebased, err := descendsFrom(ctx, k.RepoPath, tip, k.Onto)
	if err != nil || !rebased {
		return "", err
	}
	return tip, k.moveBack(ctx)
}

// abort aborts the stopped rebase, unless it is not the one that was kept.
func (k *KeptRebase) abort(ctx context.Context) error {
	state, err := readRebaseState(ctx, k.RepoPath)
	if err != nil || state.branch != k.Branch || state.onto != k.Onto || state.origHead != k.OrigHead {
		return errors.Join(errors.New("another rebase is in progress, which is left alone"), err)
	}
	back := k.Back
	published, err := k.published(ctx, k.OrigHead)
	if err != nil {
		return err
	}
	if published {
		// The abort returns to what was pushed, and there it stays.
		back = k.OrigHead
	}
	if err := k.clearToWrite(ctx, k.OrigHead, back); err != nil {
		return err
	}
	err = abortAndRestore(ctx, k.RepoPath, k.Branch, k.ontoRef(), back, true, errors.New(k.Conflict))
	if aborted := (*conflictError)(nil); errors.As(err, &aborted) {
		return aborted.restore
	}
	return err
}

// moveBack puts the branch back to Back after its rebase had ended.
func (k *KeptRebase) moveBack(ctx context.Context) error {
	current, err := GetCurrentBranch(ctx, k.RepoPath)
	if err != nil {
		return err
	}
	if current == k.Branch {
		if err := k.clearToWrite(ctx, k.Back); err != nil {
			return err
		}
		return keepReset(ctx, k.RepoPath, k.Back)
	}
	// Git refuses while a worktree has the branch checked out.
	out, err := run(ctx, k.RepoPath, "branch", "--force", k.Branch, k.Back)
	if err != nil {
		return fmt.Errorf("moving %s to %s: %w: %s", k.Branch, k.Back, err, out)
	}
	return nil
}

// clearToWrite returns an error that names the files that git does not track,
// ignored or not, where going to one of the commits writes. Neither an abort nor
// a reset keeps an ignored one.
func (k *KeptRebase) clearToWrite(ctx context.Context, commits ...string) error {
	var writes []write
	for _, commit := range commits {
		to, err := writesTo(ctx, k.RepoPath, commit)
		if err != nil {
			return err
		}
		writes = append(writes, added(to)...)
	}
	untracked, err := untrackedAtWrites(ctx, k.RepoPath, writes)
	if err != nil {
		return err
	}
	if len(untracked) > 0 {
		return fmt.Errorf("files that git does not track are where going back writes; move them away: %s", listFiles(untracked[:min(len(untracked), MaxBlockedFiles)], len(untracked)))
	}
	return nil
}

// rolledBack is the result of a rebase that was rolled back. discarded is as
// takeBack returns it.
func (k *KeptRebase) rolledBack(ctx context.Context, discarded string) (*SyncResult, error) {
	var result *SyncResult
	if k.OntoDefault {
		result = defaultConflictResult(k.Conflict, nil)
	} else {
		var err error
		result, err = onRemoteBranch(ctx, k.RepoPath, k.Branch, k.Start, divergedResult(k.Branch, nil))
		if err != nil {
			return nil, err
		}
	}
	if discarded != "" {
		result.Detail += "; discarded the result of the rebase, " + discarded
	}
	// A fast-forward that went before the rebase stays.
	result.Changed = k.Back != k.Start
	return result, nil
}
