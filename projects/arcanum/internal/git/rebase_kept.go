package git

// A sync that is asked to keeps a rebase that stops on a conflict: it leaves it
// stopped in the working tree, for a resolver to finish, and returns a
// KeptRebase. The result of the resolver is then taken or undone with its Accept
// and RollBack.
//
// Two refs of Arcanum's own, per branch, go with it. The first is written before
// the rebase and is the tip to go back to. The second is written when the rebase
// is kept, and is the commit that the branch is rebased onto. While it is there,
// no sync touches the branch once the rebase has ended: the sync would push what
// nothing has looked at.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// preRebaseRefsPrefix is followed by the name of a branch. The ref under it
	// is where the branch was before a sync rebased it. It goes with the next
	// sync of the branch that succeeds.
	preRebaseRefsPrefix = "refs/arcanum/pre-rebase/"
	// uncheckedRefsPrefix is followed by the name of a branch whose rebase a
	// resolver has. The ref under it is the commit that the rebase goes to.
	uncheckedRefsPrefix = "refs/arcanum/unchecked/"
)

const (
	detailHandedOver = "rebase conflicts: handed to an agent"
	detailUnchecked  = "a rebase of %s that was handed to an agent has not been accepted, so the branch is left alone. To keep what is there, push it; to undo it, run `git reset --keep %s`"
)

const (
	// The files of a stopped rebase, in the git directory.
	rebaseMergeDir = "rebase-merge"
	rebaseOntoFile = "onto"
	rebaseHeadName = "head-name"
	rebaseOrigHead = "orig-head"
	rebaseTodoFile = "git-rebase-todo"
	rebaseDoneFile = "done"
	rebaseHead     = "REBASE_HEAD"

	// configKeepMessages is for a rebase that is kept. `git rebase --continue`
	// runs without an editor, and git would still take the lines that start with
	// "#" out of the message, as if someone had edited it.
	configKeepMessages = "commit.cleanup=scissors"

	envConfigCount = "GIT_CONFIG_COUNT"
	// envNoEditor has `git rebase --continue` keep the message of a commit
	// instead of opening an editor for it.
	envNoEditor = "GIT_EDITOR=true"
)

func preRebaseRef(branch string) string { return preRebaseRefsPrefix + branch }

func uncheckedRef(branch string) string { return uncheckedRefsPrefix + branch }

// SyncOption changes how SyncRepo syncs.
type SyncOption func(*syncOptions)

type syncOptions struct{ keepConflict bool }

// KeepConflict has a rebase of a task branch that stops on a conflict left
// stopped in the working tree instead of aborted: see SyncResult.Kept. Whoever
// asks for it has to end it with KeptRebase.Accept or KeptRebase.RollBack.
func KeepConflict() SyncOption {
	return func(o *syncOptions) { o.keepConflict = true }
}

// KeptRebase is a rebase of a task branch that stopped on a conflict and is
// left so. Its fields are what it takes to accept or roll back the rebase, also
// by a process that did not run the sync, so they can be saved.
type KeptRebase struct {
	RepoPath      string `json:"repoPath"`
	Branch        string `json:"branch"`
	DefaultBranch string `json:"defaultBranch"`
	// OntoDefault says that the rebase goes to the default branch on origin,
	// and not to the branch itself there.
	OntoDefault bool `json:"ontoDefault"`
	// Onto is the commit that the branch is rebased onto.
	Onto string `json:"onto"`
	// Start is where the branch was before the sync.
	Start string `json:"start"`
	// Back is where the branch returns to when the rebase is rolled back.
	Back string `json:"back"`
	// OrigHead is where the branch was when this rebase started, which an abort
	// of it returns to. It differs from Back when the sync had rebased the
	// branch onto its branch on origin before.
	OrigHead string `json:"origHead"`
	// RemoteSHA is origin/<Branch> as the sync fetched it, the lease of the push.
	RemoteSHA string `json:"remoteSHA"`
	// Files are those in conflict where the rebase stopped. A later commit can
	// conflict in others.
	Files []string `json:"files"`
	// Authors has the author name, email and date of each commit that the
	// rebase was still to make or had made. A rebase keeps them.
	Authors []string `json:"authors"`
	// Conflict is what git said when it stopped.
	Conflict string `json:"conflict"`
	// Settings are those, as name=value, that the rebase was started with.
	Settings []string `json:"settings"`
	// Submodules is what the sync noted of the submodules before it began.
	Submodules KeptSubmodules `json:"submodules"`
}

// KeptSubmodules is what Accept needs to bring the submodules along as the sync
// would have: see Submodules.
type KeptSubmodules struct {
	// Follow says that submodule.recurse is on.
	Follow bool `json:"follow"`
	// Left are the submodules to leave alone, and Staged those of them whose
	// commit in the index was not that of HEAD.
	Left   []string `json:"left"`
	Staged []string `json:"staged"`
	// Unknown is why it is not known which those are.
	Unknown string `json:"unknown,omitempty"`
}

// note returns what was read of the submodules, to be kept.
func (s *Submodules) note() KeptSubmodules {
	noted := KeptSubmodules{Follow: s.follow, Left: s.kept, Staged: s.staged}
	if s.err != nil {
		noted.Unknown = s.err.Error()
	}
	return noted
}

// read returns the submodules of the repository as they were noted.
func (n KeptSubmodules) read(repoPath string) *Submodules {
	s := &Submodules{runner: packageRunner{}, repoPath: repoPath, follow: n.Follow, kept: n.Left, staged: n.Staged}
	if n.Unknown != "" {
		s.err = errors.New(n.Unknown)
	}
	return s
}

// Env returns what to add to the environment of a git that goes on with the
// rebase, such as that of an agent, after what the process has itself. It turns
// off the settings that the sync turned off when it started the rebase, which
// `git rebase --continue` does not remember, and needs no editor or terminal.
func (k *KeptRebase) Env() []string {
	// What the process was given by the same means stays in front.
	first, err := strconv.Atoi(os.Getenv(envConfigCount))
	if err != nil || first < 0 {
		first = 0
	}
	env := []string{envNoEditor, envNoPrompt, envConfigCount + "=" + strconv.Itoa(first+len(k.Settings))}
	for i, setting := range k.Settings {
		name, value, _ := strings.Cut(setting, "=")
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", first+i, name),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", first+i, value))
	}
	return env
}

// ontoRef is the ref that the rebase was asked to go to.
func (k *KeptRebase) ontoRef() string { return remoteRef(k.target()) }

// target is the branch on origin that the rebase goes to.
func (k *KeptRebase) target() string {
	if k.OntoDefault {
		return k.DefaultBranch
	}
	return k.Branch
}

// handedOver is the result of a sync that leaves its rebase to a resolver.
func handedOver(kept *KeptRebase) *SyncResult {
	return &SyncResult{Status: SyncStatusSkipped, Detail: detailHandedOver, Kept: kept}
}

// rebase is rebaseOrGoBack, except when the sync is to keep conflicts: a rebase
// that stops on one is then left as it is and returned. Without the ref to go
// back to, the rebase is an ordinary one.
func (b *taskBranch) rebase(ctx context.Context, onto string, ontoDefault bool) (*KeptRebase, error) {
	if !b.keep {
		return nil, rebaseOrGoBack(ctx, b.repoPath, b.name, onto, b.back)
	}
	// Read before the rebase, which can leave .gitmodules in conflict. A failure
	// is one of the rebase too, which reports it.
	settings, settingsErr := rebaseSettings(ctx, b.repoPath, b.name, onto)
	keep := settingsErr == nil && setRef(ctx, b.repoPath, preRebaseRef(b.name), b.back) == nil
	err := rebaseWith(ctx, b.repoPath, onto, configKeepMessages)
	if err == nil {
		return nil, nil
	}
	if keep {
		kept := &KeptRebase{
			RepoPath: b.repoPath, Branch: b.name, DefaultBranch: b.defaultBranch, OntoDefault: ontoDefault,
			Start: b.start, Back: b.back, RemoteSHA: b.remoteSHA, Conflict: err.Error(), Settings: append(settings, configKeepMessages),
		}
		if kept.keepStopped(ctx) {
			return kept, nil
		}
	}
	return nil, goBack(ctx, b.repoPath, b.name, onto, b.back, err)
}

// keepStopped fills in what the stopped rebase says and reports whether it can
// be left to a resolver: it is under way and has files in conflict, and the sync
// has not been told to stop. When that cannot be told, the answer is no.
func (k *KeptRebase) keepStopped(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	state, err := readRebaseState(ctx, k.RepoPath)
	if err != nil || state.branch != k.Branch {
		return false
	}
	files, err := unmergedFiles(ctx, k.RepoPath)
	if err != nil || len(files) == 0 {
		return false
	}
	authors, err := authorsOf(ctx, k.RepoPath, state.picked)
	if err != nil {
		return false
	}
	k.Onto, k.OrigHead, k.Files, k.Authors = state.onto, state.origHead, files, authors
	return setRef(ctx, k.RepoPath, uncheckedRef(k.Branch), k.Onto) == nil
}

// rebaseState is what git keeps of a rebase that has stopped.
type rebaseState struct {
	branch, onto, origHead string
	// picked are the commits that the rebase replays: those done, the one that
	// stopped among them, and those to come.
	picked []string
}

// readRebaseState reads the state of the rebase under way, and fails when there
// is none that git can continue.
func readRebaseState(ctx context.Context, repoPath string) (rebaseState, error) {
	var state rebaseState
	dir, err := gitDir(ctx, repoPath)
	if err != nil {
		return state, err
	}
	contents := map[string]string{}
	for _, name := range []string{rebaseHeadName, rebaseOntoFile, rebaseOrigHead, rebaseDoneFile, rebaseTodoFile} {
		content, err := os.ReadFile(filepath.Join(dir, rebaseMergeDir, name)) //nolint:gosec // a file of git's own
		if err != nil {
			return state, fmt.Errorf("reading the state of the rebase: %w", err)
		}
		contents[name] = string(content)
	}
	state.branch = strings.TrimPrefix(strings.TrimSpace(contents[rebaseHeadName]), localRefsPrefix)
	state.onto = strings.TrimSpace(contents[rebaseOntoFile])
	state.origHead = strings.TrimSpace(contents[rebaseOrigHead])
	state.picked = append(picks(contents[rebaseDoneFile]), picks(contents[rebaseTodoFile])...)
	return state, nil
}

var (
	errOtherRebase    = errors.New("another rebase is in progress, which is left alone")
	errOtherOperation = errors.New("another merge, cherry-pick or revert is in progress, which is left alone")
	// RollBack aborts the kept rebase, and what was started goes with it.
	errStartedSince = errors.New("another merge, cherry-pick or revert was started while the rebase was stopped")
)

// Stopped reports whether the kept rebase is still the one under way, for a
// resolver to go on with: see Env. It is false, with no error, when nothing is
// under way, since the rebase has ended or been aborted, which Accept tells
// apart. It is an error when another rebase, a merge, a cherry-pick or a revert
// is under way, and when that cannot be told.
func (k *KeptRebase) Stopped(ctx context.Context) (bool, error) {
	dir, err := gitDir(ctx, k.RepoPath)
	if err != nil {
		return false, err
	}
	if !holdsRebase(dir) {
		if holdsOperation(dir) {
			return false, errOtherOperation
		}
		return false, nil
	}
	if err := k.checkOwnRebase(ctx); err != nil {
		return false, err
	}
	if startedSince(dir) {
		return false, errStartedSince
	}
	return true, nil
}

// checkOwnRebase returns why the rebase under way is not the one that was kept.
func (k *KeptRebase) checkOwnRebase(ctx context.Context) error {
	state, err := readRebaseState(ctx, k.RepoPath)
	if err != nil || state.branch != k.Branch || state.onto != k.Onto || state.origHead != k.OrigHead {
		return errors.Join(errOtherRebase, err)
	}
	return nil
}

// startedSince reports whether a merge, a cherry-pick or a revert was started
// while the rebase was stopped. Some versions of git keep a CHERRY_PICK_HEAD of
// their own, for the commit that the rebase stopped at.
func startedSince(dir string) bool {
	stoppedAt, _ := os.ReadFile(filepath.Join(dir, rebaseHead)) //nolint:gosec // a file of git's own
	for _, name := range operationHeads {
		head, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a file of git's own
		if err == nil && (name != cherryPickHead || !bytes.Equal(head, stoppedAt)) {
			return true
		}
	}
	return false
}

// picks returns the commits that the pick lines of a todo list of a rebase
// name. A merge that is made again has no author to keep.
func picks(todo string) []string {
	var commits []string
	for _, line := range strings.Split(todo, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && (fields[0] == "pick" || fields[0] == "p") {
			commits = append(commits, fields[1])
		}
	}
	return commits
}

// authorsOf is authorIdentities of just the commits, sorted: git lists them by
// the time of the commit, which leaves those of one second in no fixed order.
func authorsOf(ctx context.Context, repoPath string, commits []string) ([]string, error) {
	if len(commits) == 0 {
		// Git would take no commit at all for HEAD.
		return nil, nil
	}
	authors, err := authorIdentities(ctx, repoPath, append([]string{"--no-walk"}, commits...)...)
	slices.Sort(authors)
	return authors, err
}

// unmergedFiles lists the files that are in conflict.
func unmergedFiles(ctx context.Context, repoPath string) ([]string, error) {
	out, err := answer(ctx, repoPath, "diff", "--name-only", flagNul, "--diff-filter=U", flagShowSubmodules, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("listing the files in conflict: %w: %s", err, out)
	}
	return sortedOnce(nulSeparated(out)), nil
}

func setRef(ctx context.Context, repoPath, ref, commit string) error {
	out, err := run(ctx, repoPath, gitSubcmdUpdateRef, ref, commit)
	if err != nil {
		return fmt.Errorf("writing %s: %w: %s", ref, err, out)
	}
	return nil
}

// deleteRef deletes a ref of Arcanum's own, if it is there. One that stays is
// harmless or is looked at again.
func deleteRef(ctx context.Context, repoPath, ref string) {
	_, _ = run(context.WithoutCancel(ctx), repoPath, gitSubcmdUpdateRef, "-d", ref)
}

// awaitingCheck returns the result of a sync that must leave the branch alone,
// because it holds what a resolver made of a kept rebase and nothing accepted,
// and nil when it does not. It drops a mark that no longer says so: the branch
// was put back or pushed by someone else.
func awaitingCheck(ctx context.Context, repoPath, branch string) (*SyncResult, error) {
	if branch == detachedHead {
		return nil, nil
	}
	onto, err := commitOf(ctx, repoPath, uncheckedRef(branch))
	if onto == "" || err != nil {
		return nil, err
	}
	holds, err := holdsRebased(ctx, repoPath, branch, onto)
	if err != nil {
		return nil, err
	}
	if !holds {
		deleteRef(ctx, repoPath, uncheckedRef(branch))
		return nil, nil
	}
	return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(detailUnchecked, branch, preRebaseRef(branch))}, nil
}

// holdsRebased reports whether the branch has a result of the rebase onto the
// commit that is neither the tip to go back to nor on origin.
func holdsRebased(ctx context.Context, repoPath, branch, onto string) (bool, error) {
	var at [3]string
	for i, ref := range []string{localRef(branch), preRebaseRef(branch), remoteRef(branch)} {
		commit, err := commitOf(ctx, repoPath, ref)
		if err != nil {
			return false, err
		}
		at[i] = commit
	}
	tip, back, pushed := at[0], at[1], at[2]
	if tip == "" || tip == back {
		return false, nil
	}
	if pushed != "" {
		onOrigin, err := descendsFrom(ctx, repoPath, pushed, tip)
		if onOrigin || err != nil {
			return false, err
		}
	}
	return descendsFrom(ctx, repoPath, tip, onto)
}

// published reports whether the branch at tip has been pushed since the sync:
// origin/<Branch> has moved and holds the tip, or this clone pushed something
// that has all of Onto, as a result of the rebase has, also one that was amended
// or squashed afterwards. Going back from there would leave the pushed commits
// on origin only, where the next sync, which takes a push of this clone for its
// own history, would push over them.
func (k *KeptRebase) published(ctx context.Context, tip string) (bool, error) {
	pushed, err := commitOf(ctx, k.RepoPath, remoteRef(k.Branch))
	if pushed == "" || pushed == k.RemoteSHA || err != nil {
		return false, err
	}
	onOrigin, err := descendsFrom(ctx, k.RepoPath, pushed, tip)
	if onOrigin || err != nil {
		return onOrigin, err
	}
	if !remotePushedByThisClone(ctx, k.RepoPath, k.Branch, pushed) {
		return false, nil
	}
	return descendsFrom(ctx, k.RepoPath, pushed, k.Onto)
}

// descendsFrom reports whether commit has all of ancestor.
func descendsFrom(ctx context.Context, repoPath, commit, ancestor string) (bool, error) {
	_, err := run(ctx, repoPath, gitSubcmdMergeBase, flagIsAncestor, ancestor, commit)
	switch {
	case err == nil:
		return true, nil
	case answeredNo(err) && !boundedexec.Interrupted(err):
		return false, nil
	}
	return false, fmt.Errorf("comparing %s with %s: %w", commit, ancestor, err)
}

// rollBackInterrupted rolls back the rebase that a sync kept although ctx ended,
// since its caller gets an error and not the handle.
func rollBackInterrupted(ctx context.Context, result *SyncResult) error {
	if result == nil || result.Kept == nil {
		return nil
	}
	if _, err := result.Kept.RollBack(ctx); err != nil {
		return errors.Join(errors.New("rolling back the kept rebase"), err)
	}
	return nil
}
