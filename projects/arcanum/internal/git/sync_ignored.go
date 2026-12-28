package git

import (
	"context"
	"errors"
	"fmt"
)

// flagKeepIgnored has a merge or a checkout fail where it would write over an
// ignored file. By default git takes such a file for one that can be made again,
// which a local `.env` cannot.
const flagKeepIgnored = "--no-overwrite-ignore"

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
