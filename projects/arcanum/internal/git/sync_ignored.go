package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// flagKeepIgnored has a merge or a checkout fail where it would write over an
// ignored file. By default git takes such a file for one that can be made again,
// which a local `.env` cannot.
const flagKeepIgnored = "--no-overwrite-ignore"

// unsafeToRebase returns a result that skips the sync when a rebase onto the
// commit could take away something that is not committed. It is asked before each
// rebase of a sync, before that rebase moves anything.
func unsafeToRebase(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	edited, err := hiddenEdit(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	if edited != "" {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(hiddenEditFmt+"; unmark it to sync", edited)}, nil
	}
	if res, err := ignoredInTheWay(ctx, repoPath, onto); res != nil || err != nil {
		return res, err
	}
	return replayInTheWay(ctx, repoPath, onto)
}

// replayInTheWay returns a result that skips the sync when a file that is not
// tracked is at a path that a commit of the branch writes. A rebase onto the
// commit replays those one by one, so it writes paths that neither HEAD nor the
// commit has. Every untracked file counts, not only an ignored one: the new base
// can bring the rule that ignores it.
func replayInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "log", "--format=", "--no-show-signature", "--name-only", flagNul, "--no-renames", flagIgnoreSubmodules, onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	paths := nulSeparated(out)
	slices.Sort(paths)
	found, err := untrackedAt(ctx, repoPath, slices.Compact(paths))
	if err != nil || found == "" {
		return nil, err
	}
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("%s is not tracked here, and a commit of the branch writes it; move it away to sync", found),
	}, nil
}

// ignoredInTheWay returns a result that skips the sync when an ignored file is
// where a rebase onto the commit would write a file that the commit adds. A
// rebase has no option to refuse, and overwrites it.
func ignoredInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "diff", "--name-only", flagNul, "--diff-filter=A", "--no-renames", flagIgnoreSubmodules, gitRefHead, onto, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("comparing with %s: %w: %s", onto, err, out)
	}
	ignored, err := untrackedAt(ctx, repoPath, nulSeparated(out), "--ignored", "--exclude-standard")
	if err != nil || ignored == "" {
		return nil, err
	}
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("%s is ignored here, and %s adds a file in its place; move it away to sync", ignored, onto),
	}, nil
}

// backAt returns HEAD to savedHead for a sync that stops with result or err,
// and returns those with what came of it.
func backAt(ctx context.Context, repoPath, savedHead string, result *SyncResult, err error) (*SyncResult, error) {
	restoreErr := restoreHead(ctx, repoPath, savedHead)
	if err != nil {
		return nil, errors.Join(err, restoreErr)
	}
	if restoreErr != nil {
		result.Detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return result, nil
}
