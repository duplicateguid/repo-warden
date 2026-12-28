package git

import (
	"fmt"
	"strconv"
	"strings"
)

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

// containsRemoteCommits reports whether HEAD already contains every commit of
// origin/<branch>. A non-zero exit from merge-base --is-ancestor means HEAD is
// behind or diverged from the remote branch.
func containsRemoteCommits(repoPath, branch string) bool {
	_, err := runner.Run(repoPath, "merge-base", "--is-ancestor", remoteOriginPrefix+branch, "HEAD")
	return err == nil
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
