package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	SyncStatusSynced  = "synced"
	SyncStatusSkipped = "skipped"
	SyncStatusFailed  = "failed"
	SyncStatusCleaned = "cleaned"
)

// SyncResult holds the outcome of a sync operation on a single repo.
type SyncResult struct {
	Status string `json:"status"` // synced | skipped | failed | cleaned
	Detail string `json:"detail"`
}

// GetDefaultBranch returns the default branch name (e.g. "main", "master",
// or "release/1.0") by inspecting the remote HEAD reference.
func GetDefaultBranch(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		// Fallback: try to detect from common names.
		for _, branch := range []string{"main", "master"} {
			_, e := runner.Run(repoPath, gitSubcmdRevParse, "--verify", remoteOriginPrefix+branch)
			if e == nil {
				return branch, nil
			}
		}
		return "", fmt.Errorf("cannot determine default branch: %w", err)
	}
	// Output looks like "refs/remotes/origin/main" or "refs/remotes/origin/release/1.0".
	// Strip the prefix to handle branch names that contain slashes.
	ref := strings.TrimSpace(out)
	prefix := remoteRefsOriginPrefix
	if !strings.HasPrefix(ref, prefix) {
		return "", fmt.Errorf("unexpected symbolic-ref output: %s", ref)
	}
	return strings.TrimPrefix(ref, prefix), nil
}

// Rebase runs git rebase onto the given branch (e.g. "origin/main").
func Rebase(repoPath, onto string) error {
	out, err := runner.Run(repoPath, "rebase", onto)
	if err != nil {
		return fmt.Errorf("rebase onto %s: %s: %s", onto, err, out)
	}
	return nil
}

// AbortRebase aborts an in-progress rebase.
func AbortRebase(repoPath string) error {
	out, err := runner.Run(repoPath, "rebase", "--abort")
	if err != nil {
		return fmt.Errorf("rebase abort: %s: %s", err, out)
	}
	return nil
}

// HasUncommittedChanges returns true if the working tree has uncommitted changes.
func HasUncommittedChanges(repoPath string) bool {
	out, err := runner.Run(repoPath, "status", "--porcelain")
	if err != nil {
		return true // Assume dirty on error.
	}
	return strings.TrimSpace(out) != ""
}

// isMergeInProgress checks if a merge is in progress.
func isMergeInProgress(repoPath string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--git-dir")
	if err != nil {
		return false
	}
	gitDir := strings.TrimSpace(out)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(repoPath, gitDir)
	}
	_, err = os.Stat(filepath.Join(gitDir, "MERGE_HEAD"))
	return err == nil
}

// remoteRefExists returns true if the given remote-tracking ref exists.
func remoteRefExists(repoPath, remoteBranch string) bool {
	_, err := runner.Run(repoPath, gitSubcmdRevParse, "--verify", remoteRefsOriginPrefix+remoteBranch)
	return err == nil
}

// checkoutBranch switches to the given branch.
func checkoutBranch(repoPath, branch string) error {
	out, err := runner.Run(repoPath, "checkout", branch)
	if err != nil {
		return fmt.Errorf("checkout %s: %s: %s", branch, err, out)
	}
	return nil
}

// deleteLocalBranch force-deletes a local branch.
// Uses -D because squash-merged branches aren't recognized as merged by -d.
func deleteLocalBranch(repoPath, branch string) error {
	out, err := runner.Run(repoPath, "branch", "-D", branch)
	if err != nil {
		return fmt.Errorf("delete branch %s: %s: %s", branch, err, out)
	}
	return nil
}

// fetchWithPrune fetches all remotes and removes stale remote-tracking refs.
func fetchWithPrune(repoPath string) error {
	out, err := runner.Run(repoPath, "fetch", "--all", "--prune")
	if err != nil {
		return fmt.Errorf("fetch --prune: %s: %s", err, out)
	}
	return nil
}

// getCurrentHead returns the current HEAD commit SHA.
func getCurrentHead(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "HEAD")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// GetCurrentBranch returns the checked-out branch, or "HEAD" when detached.
func GetCurrentBranch(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting current branch: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// hardReset resets HEAD, index, and working tree to the given commit.
func hardReset(repoPath, commit string) error {
	out, err := runner.Run(repoPath, "reset", "--hard", commit)
	if err != nil {
		return fmt.Errorf("hard reset to %s: %s: %s", commit, err, out)
	}
	return nil
}

// safeAbortRebase attempts rebase --abort, then falls back to hard reset.
func safeAbortRebase(repoPath, savedHead string) {
	_ = AbortRebase(repoPath)
	if IsRebaseInProgress(repoPath) {
		hardReset(repoPath, savedHead)
	}
}

// stashMessage is the sentinel message used by auto-stash so we only pop our own stashes.
const gitRevList = "rev-list"

const restoreHeadFailedFmt = "; could not restore original head: %s"

const stashMessage = "arcanum-auto-stash"

const detailNoUpstream = "no upstream branch"

// stashChanges runs `git stash push -u` to stash all uncommitted changes (including untracked files).
// Returns true if a stash was actually created.
func stashChanges(repoPath string) (bool, error) {
	out, err := runner.Run(repoPath, "stash", "push", "-u", "-m", stashMessage)
	if err != nil {
		return false, fmt.Errorf("git stash push: %s: %s", err, out)
	}
	// "No local changes to save" means nothing was stashed.
	return !strings.Contains(out, "No local changes"), nil
}

// popStash restores the most recent stash entry. Should only be called when
// stashChanges returned true.
func popStash(repoPath string) error {
	out, err := runner.Run(repoPath, "stash", "pop")
	if err != nil {
		return fmt.Errorf("git stash pop: %s: %s", err, out)
	}
	return nil
}

// hasUpstreamConfigured returns true if the branch has an upstream configured
// in git config, regardless of whether the remote-tracking ref still exists.
func hasUpstreamConfigured(repoPath, branch string) bool {
	_, err := runner.Run(repoPath, "config", "--get", "branch."+branch+".remote")
	return err == nil
}

// syncDefaultBranch handles Phase 1: fast-forward pull on default branch.
func syncDefaultBranch(repoPath, defaultBranch string) (*SyncResult, error) {
	out, pullErr := runner.Run(repoPath, "pull", "--ff-only")
	if pullErr != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf("ff-only pull failed: %s", out)}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: "fast-forwarded " + defaultBranch}, nil
}

// syncMergedBranch handles Phase 2: cleanup of a branch whose remote was pruned.
// The caller has established that the branch was pushed at some point.
func syncMergedBranch(repoPath, currentBranch, defaultBranch string) (*SyncResult, error) {
	if err := checkoutBranch(repoPath, defaultBranch); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: fmt.Sprintf("checkout %s: %s", defaultBranch, err)}, nil
	}
	_ = deleteLocalBranch(repoPath, currentBranch)
	if _, pullErr := runner.Run(repoPath, "pull", "--ff-only"); pullErr != nil {
		if detail := realignDefaultBranch(repoPath, defaultBranch); detail != "" {
			return &SyncResult{Status: SyncStatusCleaned, Detail: detail}, nil
		}
	}
	return &SyncResult{Status: SyncStatusCleaned, Detail: fmt.Sprintf("merged branch %s removed, now on %s", currentBranch, defaultBranch)}, nil
}

// realignDefaultBranch resets the default branch to its remote after a failed
// fast-forward, and returns a detail message when it leaves the branch alone.
// It never resets a default branch that holds commits the remote does not have:
// those exist nowhere else, so discarding them would lose work.
func realignDefaultBranch(repoPath, defaultBranch string) string {
	remote := remoteOriginPrefix + defaultBranch
	out, err := runner.Run(repoPath, gitRevList, "--count", remote+".."+defaultBranch)
	unpushed, convErr := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || convErr != nil || unpushed > 0 {
		return fmt.Sprintf("checked out %s, not updated: it has commits that are not on %s", defaultBranch, remote)
	}
	if err := hardReset(repoPath, remote); err != nil {
		return fmt.Sprintf("checked out %s, could not update: %s", defaultBranch, err)
	}
	return ""
}

// remoteBranchSHA returns the SHA of origin/<branch> as last fetched.
func remoteBranchSHA(repoPath, branch string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, remoteOriginPrefix+branch)
	if err != nil {
		return "", fmt.Errorf("rev-parse %s%s: %w", remoteOriginPrefix, branch, err)
	}
	return strings.TrimSpace(out), nil
}

// containsRemoteCommits reports whether HEAD already contains every commit of
// origin/<branch>. A non-zero exit from merge-base --is-ancestor means HEAD is
// behind or diverged from the remote branch.
func containsRemoteCommits(repoPath, branch string) bool {
	_, err := runner.Run(repoPath, "merge-base", "--is-ancestor", remoteOriginPrefix+branch, "HEAD")
	return err == nil
}

// pushReflogSubject is the reflog subject git records on a remote-tracking ref
// when this clone updates it by pushing.
const pushReflogSubject = "update by push"

// remotePushedByThisClone reports whether this clone itself pushed exactly
// remoteSHA to origin/<branch>: the newest reflog entry of the remote-tracking
// ref must carry that SHA with the push subject. Such a remote tip means the
// divergence is a local history rewrite (amend, squash, interactive rebase),
// not a collaborator push, so the remote must not be rebased onto. Branch
// reflogs are deliberately not used: a reverted sync leaves collaborator
// commits in them.
func remotePushedByThisClone(repoPath, branch, remoteSHA string) bool {
	out, err := runner.Run(repoPath, "reflog", "show", "--format=%H %gs", "-n", "1", remoteRefsOriginPrefix+branch)
	if err != nil {
		return false
	}
	sha, subject, found := strings.Cut(strings.TrimSpace(out), " ")
	return found && sha == remoteSHA && subject == pushReflogSubject
}

// pushTargetIsOrigin reports whether git would push the branch to
// refs/heads/<branch> on origin, the only destination the sync integrates with
// and leases against. @{push} honors branch.<name>.pushRemote, remote.pushDefault
// and remote.<name>.push, so a fork or renamed destination is detected before
// the branch is modified. An unresolvable target counts as unsupported.
func pushTargetIsOrigin(repoPath, branch string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--symbolic-full-name", branch+"@{push}")
	return err == nil && strings.TrimSpace(out) == remoteRefsOriginPrefix+branch
}

func unsupportedPushTargetDetail(branch string) string {
	return fmt.Sprintf("push target of %s is not %s%s; skipped", branch, remoteOriginPrefix, branch)
}

// commitCount returns the number of commits in the given revision range.
func commitCount(repoPath, revRange string) (int, error) {
	out, err := runner.Run(repoPath, gitRevList, "--count", flagNoMerges, revRange)
	if err != nil {
		return 0, fmt.Errorf("rev-list --count %s: %w", revRange, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("parsing commit count %q: %w", out, err)
	}
	return n, nil
}

// localCommitsSurvived verifies that integrating the remote branch kept every
// local commit. A commit dropped as "already applied" means the remote holds an
// earlier version of it (an amend the push heuristic missed), and carrying on
// would silently discard the local rewrite.
func localCommitsSurvived(repoPath, branch, remoteSHA, savedHead string) bool {
	base, err := runner.Run(repoPath, "merge-base", remoteOriginPrefix+branch, savedHead)
	if err != nil {
		return false
	}
	before, err := commitCount(repoPath, strings.TrimSpace(base)+".."+savedHead)
	if err != nil {
		return false
	}
	after, err := commitCount(repoPath, remoteSHA+"..HEAD")
	return err == nil && after >= before
}

// authorIdentities lists "name|email|date" for the non-merge commits in a range.
func authorIdentities(repoPath, revRange string) ([]string, error) {
	out, err := runner.Run(repoPath, "log", flagNoMerges, "--date=raw", "--format=%an|%ae|%ad", revRange)
	if err != nil {
		return nil, fmt.Errorf("log %s: %w", revRange, err)
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(out), " ", "_")), nil
}

// commitsSeenLocally reports whether any commit in the remote-only range appears in
// this clone's HEAD reflog, i.e. was once part of the local history.
func commitsSeenLocally(repoPath, remoteOnlyRange string) (bool, error) {
	out, err := runner.Run(repoPath, gitRevList, flagNoMerges, remoteOnlyRange)
	if err != nil {
		return false, fmt.Errorf("rev-list %s: %w", remoteOnlyRange, err)
	}
	remoteOnly := strings.Fields(out)
	if len(remoteOnly) == 0 {
		return false, nil
	}
	reflog, err := runner.Run(repoPath, "reflog", "show", "--format=%H", "HEAD")
	if err != nil {
		return false, fmt.Errorf("reflog show HEAD: %w", err)
	}
	local := make(map[string]bool)
	for _, sha := range strings.Fields(reflog) {
		local[sha] = true
	}
	for _, sha := range remoteOnly {
		if local[sha] {
			return true, nil
		}
	}
	return false, nil
}

// remoteHoldsRewrittenCommit reports whether integrating origin/<branch> could
// resurrect content a local rewrite removed. Collaborator commits are proven
// independent only when no remote-only commit was ever in this clone's HEAD
// history (a pulled commit later amended or rebased away) and none shares
// author name, email and author date with a local-only commit. Author metadata
// alone is not proof: an amend with --reset-author or a changed date defeats
// it, so the history check is the primary guard and any failure to run either
// check is treated as a rewrite.
func remoteHoldsRewrittenCommit(repoPath, branch, savedHead string) bool {
	seen, err := commitsSeenLocally(repoPath, savedHead+".."+remoteOriginPrefix+branch)
	if err != nil || seen {
		return true
	}
	remoteOnly, err := authorIdentities(repoPath, savedHead+".."+remoteOriginPrefix+branch)
	if err != nil {
		return true
	}
	localOnly, err := authorIdentities(repoPath, remoteOriginPrefix+branch+".."+savedHead)
	if err != nil {
		return true
	}
	seenIDs := make(map[string]bool, len(localOnly))
	for _, id := range localOnly {
		seenIDs[id] = true
	}
	for _, id := range remoteOnly {
		if seenIDs[id] {
			return true
		}
	}
	return false
}

// hasLocalMergeCommits reports whether the commits that exist only locally
// include a merge whose content a plain rebase would not reproduce.
func hasLocalMergeCommits(repoPath, branch, savedHead string) bool {
	return hasUnsafeMerges(repoPath, remoteOriginPrefix+branch+".."+savedHead)
}

// hasUnsafeMerges reports whether the commit range includes a merge whose content a plain rebase would not reproduce. A rebase
// drops merge commits, so content recorded only in the merge (conflict
// resolution, --no-commit additions) would be lost. A clean two-parent merge
// whose tree equals a fresh merge of its parents is safe to drop. Any failed
// lookup is treated as unsafe.
func hasUnsafeMerges(repoPath, revRange string) bool {
	out, err := runner.Run(repoPath, gitRevList, "--merges", "--parents", revRange)
	if err != nil {
		return true
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "" && !mergeIsReproducible(repoPath, strings.Fields(line)) {
			return true
		}
	}
	return false
}

// mergeIsReproducible takes "<merge> <parent>..." and reports whether
// re-merging the two parents yields exactly the merge's recorded tree.
func mergeIsReproducible(repoPath string, fields []string) bool {
	if len(fields) != 3 {
		return false
	}
	recorded, err := runner.Run(repoPath, gitSubcmdRevParse, fields[0]+"^{tree}")
	if err != nil {
		return false
	}
	fresh, err := runner.Run(repoPath, "merge-tree", "--write-tree", fields[1], fields[2])
	return err == nil && strings.TrimSpace(recorded) == strings.TrimSpace(fresh)
}

func localMergesResult(branch string) *SyncResult {
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("local merge commit has content a rebase would drop; not rebasing onto %s%s; resolve manually", remoteOriginPrefix, branch),
	}
}

func localMergesResultFor(branch string, restoreErr error) *SyncResult {
	res := localMergesResult(branch)
	if restoreErr != nil {
		res.Detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return res
}

func divergedResult(branch string, restoreErr error) *SyncResult {
	detail := fmt.Sprintf("diverged from %s%s; resolve manually", remoteOriginPrefix, branch)
	if restoreErr != nil {
		detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return &SyncResult{Status: SyncStatusSkipped, Detail: detail}
}

// integrateRemoteBranch rebases the local branch onto origin/<branch> (the
// equivalent of pull --rebase) so commits pushed by collaborators are kept.
// A remote tip this clone pushed itself is left alone, since pushing over it is
// the intended outcome of a local amend or squash.
// It returns a non-nil result when the sync must stop (the repo is restored),
// and whether the remote branch was actually integrated.
func integrateRemoteBranch(repoPath, branch, remoteSHA, savedHead string) (*SyncResult, bool) {
	if containsRemoteCommits(repoPath, branch) || remotePushedByThisClone(repoPath, branch, remoteSHA) {
		return nil, false
	}
	if remoteHoldsRewrittenCommit(repoPath, branch, savedHead) {
		return divergedResult(branch, nil), false
	}
	if hasLocalMergeCommits(repoPath, branch, savedHead) {
		return localMergesResult(branch), false
	}
	if Rebase(repoPath, remoteOriginPrefix+branch) != nil {
		return divergedResult(branch, abortAndRestore(repoPath, savedHead)), true
	}
	if !localCommitsSurvived(repoPath, branch, remoteSHA, savedHead) {
		return divergedResult(branch, restoreHead(repoPath, savedHead)), true
	}
	return nil, true
}

// syncTaskBranch handles Phase 3: integrate the remote branch, rebase onto
// default, then push with an explicit lease on the fetched remote SHA.
func syncTaskBranch(repoPath, branch, defaultBranch string) (*SyncResult, error) {
	savedHead, err := getCurrentHead(repoPath)
	if err != nil {
		return nil, err
	}
	remoteSHA, err := remoteBranchSHA(repoPath, branch)
	if err != nil {
		return nil, err
	}
	res, integrated := integrateRemoteBranch(repoPath, branch, remoteSHA, savedHead)
	if res != nil {
		return res, nil
	}
	if hasUnsafeMerges(repoPath, remoteOriginPrefix+defaultBranch+"..HEAD") {
		return localMergesResultFor(defaultBranch, restoreHead(repoPath, savedHead)), nil
	}
	if err := Rebase(repoPath, remoteOriginPrefix+defaultBranch); err != nil {
		detail := fmt.Sprintf("rebase conflicts (auto-aborted): %s", err)
		if rerr := abortAndRestore(repoPath, savedHead); rerr != nil {
			detail += fmt.Sprintf(restoreHeadFailedFmt, rerr)
		}
		return &SyncResult{Status: SyncStatusFailed, Detail: detail}, nil
	}
	newHead, err := getCurrentHead(repoPath)
	if err != nil {
		return nil, err
	}
	if newHead == remoteSHA {
		detail := "up to date"
		if integrated && newHead != savedHead {
			detail = fmt.Sprintf("fast-forwarded to %s%s", remoteOriginPrefix, branch)
		}
		return &SyncResult{Status: SyncStatusSynced, Detail: detail}, nil
	}
	if err := ForcePushWithLease(repoPath, branch, remoteSHA); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: pushFailedDetail(err, hardReset(repoPath, savedHead))}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: fmt.Sprintf("rebased onto origin/%s", defaultBranch)}, nil
}

func pushFailedDetail(pushErr, resetErr error) string {
	if resetErr != nil {
		return fmt.Sprintf("push failed (could not revert): %s; %s", pushErr, resetErr)
	}
	return fmt.Sprintf("push failed (reverted): %s", pushErr)
}

// abortAndRestore aborts a failed rebase and returns HEAD to savedHead,
// reporting every step that did not succeed.
func abortAndRestore(repoPath, savedHead string) error {
	safeAbortRebase(repoPath, savedHead)
	var inProgress error
	if IsRebaseInProgress(repoPath) {
		inProgress = fmt.Errorf("rebase still in progress")
	}
	return errors.Join(inProgress, restoreHead(repoPath, savedHead))
}

// restoreHead hard-resets to savedHead when HEAD has moved away from it, e.g.
// after the remote branch was integrated but the default-branch rebase failed.
func restoreHead(repoPath, savedHead string) error {
	head, err := getCurrentHead(repoPath)
	if err == nil && head == savedHead {
		return nil
	}
	return errors.Join(err, hardReset(repoPath, savedHead))
}

// SyncRepo performs a smart sync pipeline:
//
//  1. If there are uncommitted changes, auto-stash them (restored after sync)
//  2. fetch --all --prune
//  3. If on the default branch → pull --ff-only (refresh behavior)
//  4. If on a task branch whose remote-tracking ref is gone (merged PR)
//     → checkout the default branch, delete the stale local branch, pull --ff-only
//  5. If on a task branch with an active remote:
//     a. if the local branch is behind or diverged from origin/<branch> because a
//     collaborator pushed to a shared branch, rebase onto origin/<branch> first;
//     on conflict the sync is skipped and nothing is pushed
//     b. rebase onto origin/<default>
//     c. if HEAD equals the fetched origin/<branch>, nothing is pushed
//     d. otherwise push with --force-with-lease pinned to the fetched
//     origin/<branch> SHA, so a push by someone else after the fetch is never
//     overwritten
//
// On any rebase or push failure, the repo is restored to its original state.
// Skips repos with an active rebase or merge in progress.
func SyncRepo(repoPath string) (*SyncResult, error) {
	if IsRebaseInProgress(repoPath) || isMergeInProgress(repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: "rebase or merge in progress"}, nil
	}

	// Auto-stash uncommitted changes so they don't block git operations.
	stashed, stashErr := stashChanges(repoPath)
	if stashErr != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf("stash failed: %s", stashErr)}, nil
	}
	defer func() {
		if stashed {
			_ = popStash(repoPath)
		}
	}()

	defaultBranch, err := GetDefaultBranch(repoPath)
	if err != nil {
		return nil, fmt.Errorf("detecting default branch: %w", err)
	}
	currentBranch, err := GetCurrentBranch(repoPath)
	if err != nil {
		return nil, err
	}
	if err := fetchWithPrune(repoPath); err != nil {
		return nil, err
	}
	if currentBranch == defaultBranch {
		return syncDefaultBranch(repoPath, defaultBranch)
	}
	if !remoteRefExists(repoPath, currentBranch) {
		// A missing remote ref means "merged and pruned" only for a branch that
		// was pushed. One that never had an upstream is local work: keep it.
		if !hasUpstreamConfigured(repoPath, currentBranch) {
			return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
		}
		return syncMergedBranch(repoPath, currentBranch, defaultBranch)
	}
	if !HasUpstream(repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
	}
	if !pushTargetIsOrigin(repoPath, currentBranch) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: unsupportedPushTargetDetail(currentBranch)}, nil
	}
	return syncTaskBranch(repoPath, currentBranch, defaultBranch)
}
