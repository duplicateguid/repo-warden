package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	if res, err := additionInTheWay(ctx, repoPath, onto); res != nil || err != nil {
		return res, err
	}
	return replayInTheWay(ctx, repoPath, onto)
}

// replayInTheWay returns a result that skips the sync when a file that is not
// tracked is at a path that a commit of the branch touches. A rebase onto the
// commit replays those one by one, so it writes paths that neither HEAD nor the
// commit has.
func replayInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "log", "--format=", "--no-show-signature", flagRaw, flagNul, "--no-renames", flagShowSubmodules, onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	found, err := untrackedAtWrites(ctx, repoPath, out)
	if err != nil || found == "" {
		return nil, err
	}
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("%s is not tracked here, and a commit of the branch touches it; move it away to sync", found),
	}, nil
}

// additionInTheWay returns a result that skips the sync when a file that is not
// tracked is where a rebase onto the commit would write a file that the commit
// adds. A rebase overwrites an ignored one, and has no option to refuse. Whether
// it is ignored now says nothing: the stash puts the committed rules back.
func additionInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "diff", flagRaw, flagNul, "--diff-filter=A", "--no-renames", flagShowSubmodules, gitRefHead, onto, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("comparing with %s: %w: %s", onto, err, out)
	}
	found, err := untrackedAtWrites(ctx, repoPath, out)
	if err != nil || found == "" {
		return nil, err
	}
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("%s is not tracked here, and %s adds a file in its place; move it away to sync", found, onto),
	}, nil
}

const (
	flagRaw = "--raw"
	// flagShowSubmodules has a diff list submodules, whatever the user's settings.
	flagShowSubmodules = "--ignore-submodules=none"
	modeSubmodule      = "160000"
	modeNone           = "000000"
)

// untrackedAtWrites is untrackedAt for the paths in raw, which is what a diff
// printed with --raw -z. Git keeps a directory where it adds a submodule, so one
// there is not in the way; a file or a link there is deleted.
func untrackedAtWrites(ctx context.Context, repoPath, raw string) (string, error) {
	var paths []string
	for pair := range slices.Chunk(nulSeparated(raw), 2) {
		modes := strings.Fields(strings.TrimPrefix(pair[0], ":"))
		if len(pair) != 2 || len(modes) != 5 {
			return "", fmt.Errorf("listing what a rebase writes: unexpected output: %s", raw)
		}
		if !isSubmodule(modes[0], modes[1]) || !isDirectory(filepath.Join(repoPath, pair[1])) {
			paths = append(paths, pair[1])
		}
	}
	slices.Sort(paths)
	return untrackedAt(ctx, repoPath, slices.Compact(paths))
}

// isSubmodule reports whether a change from one mode to another adds, moves or
// removes a submodule, and writes no file.
func isSubmodule(from, to string) bool {
	return to == modeSubmodule || to == modeNone && from == modeSubmodule
}

func isDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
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
