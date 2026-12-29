package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	detailUncommitted = "the update changes files that have uncommitted changes. Commit, stash or discard those, then sync again"
	detailInTheWay    = "files that git does not track are where the update writes. Move them away, then sync again"
	detailSubmodule   = "a checked-out submodule is where the update puts something else, which would delete it. Move its directory away, then sync again"
	detailHidden      = "the update changes files that git was told to take as unchanged. Unmark them with `git update-index --no-assume-unchanged --no-skip-worktree <file>`, deal with their changes, then sync again"
	detailPartial     = "the update stopped part-way, before the branch moved, and left these files changed. Check with `git diff HEAD` that no change is your own, put them back with `git restore --staged --worktree --source=HEAD <file>`"
)

// fileUpdate is a move of the working tree from HEAD to a commit, by a git
// command that refuses to overwrite what is not committed.
type fileUpdate struct {
	repoPath, branch string
	// ref is the commit that the working tree goes to.
	ref    string
	writes []write
	before localFiles
}

// localFiles are files in the working tree that git would not get back.
type localFiles struct {
	uncommitted []string
	// untracked are only those at paths that the update adds.
	untracked []string
}

// newFileUpdate looks at what the update to ref writes and at what is not
// committed, for a command that is to run at once. It fails for a submodule in
// the way, which git would delete without a word.
func newFileUpdate(ctx context.Context, repoPath, branch, ref string) (*fileUpdate, error) {
	writes, err := writesTo(ctx, repoPath, ref)
	if err != nil {
		return nil, err
	}
	submodules, err := submodulesReplaced(ctx, repoPath, writes)
	if err != nil {
		return nil, err
	}
	if len(submodules) > 0 {
		return nil, blocked(SyncBlockInTheWay, branch, detailSubmodule, submodules)
	}
	u := &fileUpdate{repoPath: repoPath, branch: branch, ref: ref, writes: writes}
	u.before, err = u.localFiles(ctx)
	return u, err
}

func (u *fileUpdate) localFiles(ctx context.Context) (files localFiles, err error) {
	if files.untracked, err = untrackedAtWrites(ctx, u.repoPath, added(u.writes)); err != nil {
		return files, err
	}
	files.uncommitted, err = UncommittedFiles(ctx, u.repoPath)
	return files, err
}

// refused explains why the command failed with err after it printed out. It goes
// by the files, not by git's message: that is for people, and can be translated.
// failed is the format of the detail when no file is the reason.
func (u *fileUpdate) refused(ctx context.Context, failed, out string, err error) error {
	ctx = context.WithoutCancel(ctx)
	after, readErr := u.localFiles(ctx)
	if readErr != nil {
		return errors.Join(fmt.Errorf(gitOutputErrorFormat, err, out), readErr)
	}
	if partial := u.leftBehind(ctx, after, out); partial != nil {
		return partial
	}
	if boundedexec.Interrupted(err) {
		return err
	}
	paths := u.paths()
	if files := overlapping(after.uncommitted, paths); len(files) > 0 {
		return blocked(SyncBlockUncommitted, u.branch, detailUncommitted, files)
	}
	if len(after.untracked) > 0 {
		return blocked(SyncBlockInTheWay, u.branch, detailInTheWay, after.untracked)
	}
	if readErr := u.overHidden(ctx); readErr != nil {
		return joinUnlessBlocked(fmt.Errorf(gitOutputErrorFormat, err, out), readErr)
	}
	if out == "" {
		out = err.Error()
	}
	return &notMovedError{status: SyncStatusFailed, detail: fmt.Sprintf(failed, out)}
}

// overHidden returns a *BlockedError when the update writes files whose changes
// git was told not to look at.
func (u *fileUpdate) overHidden(ctx context.Context) error {
	marked, err := markedInPlace(ctx, u.repoPath)
	if err != nil {
		return err
	}
	if files := overlapping(marked, u.paths()); len(files) > 0 {
		return blocked(SyncBlockHidden, u.branch, detailHidden, files)
	}
	return nil
}

// joinUnlessBlocked returns the reason alone when it names files, and otherwise
// the failure too.
func joinUnlessBlocked(failure, reason error) error {
	if stopped := (*BlockedError)(nil); errors.As(reason, &stopped) {
		return stopped
	}
	return errors.Join(failure, reason)
}

// leftBehind returns an error when the command changed files before it failed,
// for instance on a full disk, and nil when it did not. A file that the user
// saved after the look at the files is not one of them.
func (u *fileUpdate) leftBehind(ctx context.Context, after localFiles, out string) error {
	mayBeGits := func(names []string) []string {
		return slices.DeleteFunc(names, func(name string) bool { return !u.mayHaveWritten(ctx, name) })
	}
	changed := mayBeGits(overlapping(without(after.uncommitted, u.before.uncommitted), u.paths()))
	created := mayBeGits(without(after.untracked, u.before.untracked))
	if len(changed)+len(created) == 0 {
		return nil
	}
	detail := detailPartial
	if len(created) > 0 {
		detail += ", delete the new ones (" + listFiles(created[:min(len(created), MaxBlockedFiles)], len(created)) + ")"
	}
	detail += ", and sync again."
	if out != "" {
		detail += " Git said: " + out
	}
	return blocked(SyncBlockPartial, u.branch, detail, append(changed, created...))
}

// mayHaveWritten reports whether what is at name can come from the update: the
// file that it puts there, whole or cut off, or nothing, since git deletes a file
// before it writes the new one. It is also true when that cannot be told.
func (u *fileUpdate) mayHaveWritten(ctx context.Context, name string) bool {
	path := filepath.Join(u.repoPath, name)
	info, err := os.Lstat(path)
	if err != nil {
		return true
	}
	if !info.Mode().IsRegular() {
		return !info.IsDir()
	}
	got, err := os.ReadFile(path) //nolint:gosec // a path that git named, in the repository
	if err != nil {
		return true
	}
	want, err := answer(ctx, u.repoPath, gitSubcmdCatFile, "--filters", u.ref+":"+name)
	return err != nil || strings.HasPrefix(want, string(got))
}

func (u *fileUpdate) paths() []string {
	paths := make([]string, len(u.writes))
	for i, w := range u.writes {
		paths[i] = w.path
	}
	return paths
}

// without returns the names that are not in others.
func without(names, others []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(others, name) })
}

const (
	configNoRecurse = recurseOption + "=false"
	// configTwoHead overrides a strategy that the user set for merges of two heads.
	configTwoHead = "pull.twohead=ort"
	// configNoDirectoryRenames keeps a new file of a replayed commit in the
	// directory where the user put it, although upstream renamed that one. Git
	// would otherwise write it to a path that nothing has looked at.
	configNoDirectoryRenames = "merge.directoryRenames=false"
	// flagNoAutoStash has git refuse where the user's settings would have it put
	// changes aside by itself, which resets the working tree.
	flagNoAutoStash = "--no-autostash"
	flagNoSquash    = "--no-squash"
	// flagKeepIgnored has a merge or a checkout fail where it would write over an
	// ignored file. By default git takes such a file for one that can be made
	// again, which a local `.env` cannot.
	flagKeepIgnored = "--no-overwrite-ignore"
)

// FastForward moves the checked-out branch forward to ref as last fetched, and
// keeps the uncommitted changes. It is not a pull, which would talk to the remote
// again and could then be stopped while it writes the files.
//
// Git does all of it or refuses. When files are the reason, the error is a
// *BlockedError. Submodules stay where they are: see Submodules.
func FastForward(ctx context.Context, repoPath, branch, ref string) error {
	settings, err := plainMergeSettings(ctx, repoPath, branch)
	if err != nil {
		return err
	}
	update, err := newFileUpdate(ctx, repoPath, branch, ref)
	if err != nil {
		return err
	}
	out, err := run(ctx, repoPath, append(settings, "merge", flagFFOnly, flagNoAutoStash, flagNoSquash, flagKeepIgnored, ref)...)
	if err != nil {
		return update.refused(ctx, detailFastForwardFailed, out, err)
	}
	return nil
}

// plainMergeSettings are the options before `merge` that turn off what the user
// has set for merges of the branch. --ff-only does not prevent all of it: with
// `-s ours` as a merge option of the branch, or pull.twohead=ours, git makes a
// merge commit that drops the update, and reports success.
func plainMergeSettings(ctx context.Context, repoPath, branch string) ([]string, error) {
	settings := []string{"-c", configNoDirectoryRenames, "-c", configNoRecurse, "-c", configTwoHead}
	option := "branch." + branch + ".mergeOptions"
	if !strings.Contains(option, "=") {
		return append(settings, "-c", option+"="), nil
	}
	// -c takes what follows the first "=" for the value.
	_, err := run(ctx, repoPath, "config", "--get", option)
	switch {
	case boundedexec.Interrupted(err):
		return nil, err
	case err == nil:
		return nil, &notMovedError{
			status: SyncStatusSkipped,
			detail: fmt.Sprintf("%s has merge options, which cannot be turned off for a branch with = in its name; remove the setting %s to sync", branch, option),
		}
	}
	return settings, nil
}
