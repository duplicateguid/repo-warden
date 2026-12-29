package git

import (
	"context"
	"fmt"
	"strings"
)

const (
	// flagNoAutoStash and flagNoSquash go against merge.autoStash and
	// branch.<name>.mergeOptions: the first resets the working tree, the second
	// leaves HEAD where it is.
	flagNoAutoStash = "--no-autostash"
	flagNoSquash    = "--no-squash"
)

// moveOnto brings the checked-out branch onto the commit: by a rebase when the
// branch has commits to replay, and else by a fast-forward. Git can stop a rebase
// half-way even with nothing to replay, for instance when an attribute that it
// brings makes a file look modified that it has just written, and the abort then
// resets the working tree.
func moveOnto(ctx context.Context, repoPath, onto string) error {
	replays, err := hasCommitsToReplay(ctx, repoPath, onto)
	if err != nil {
		return err
	}
	if replays {
		return Rebase(ctx, repoPath, onto)
	}
	return fastForwardOnto(ctx, repoPath, onto)
}

// hasCommitsToReplay reports whether the branch has commits that onto lacks.
func hasCommitsToReplay(ctx context.Context, repoPath, onto string) (bool, error) {
	out, err := answer(ctx, repoPath, gitRevList, "--max-count=1", onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return false, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	return strings.TrimSpace(out) != "", nil
}

// fastForwardOnto is the fast-forward of a task branch. Git either does all of it
// or refuses, and changes nothing, when a file that it has to write has changes.
func fastForwardOnto(ctx context.Context, repoPath, onto string) error {
	out, err := run(ctx, repoPath, "-c", configNoDirectoryRenames, "-c", recurseOption+"=false",
		"merge", flagFFOnly, flagNoAutoStash, flagNoSquash, flagKeepIgnored, onto)
	if err != nil {
		return fmt.Errorf("fast-forward to %s: %w: %s", onto, err, out)
	}
	return nil
}
