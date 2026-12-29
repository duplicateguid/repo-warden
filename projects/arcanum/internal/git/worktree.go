package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Commit is what a worktree list says about the commit at HEAD.
type Commit struct {
	Subject string `json:"subject"`
	// At is the committer time in UTC.
	At time.Time `json:"at"`
}

// WorktreeInfo describes a single git worktree linked to a repository.
type WorktreeInfo struct {
	Path           string `json:"path"`
	Branch         string `json:"branch"`
	Head           string `json:"head"`
	IsMain         bool   `json:"isMain"`
	IsBare         bool   `json:"isBare"`
	Detached       bool   `json:"detached"`
	Locked         bool   `json:"locked"`
	LockReason     string `json:"lockReason,omitempty"`
	Prunable       bool   `json:"prunable"`
	PrunableReason string `json:"prunableReason,omitempty"`
	Merged         bool   `json:"merged"`
	// Fresh reports a clean linked worktree whose branch was created and has
	// not moved since, so that it has no commits of its own although Merged is
	// true of it.
	Fresh              bool       `json:"fresh,omitempty"`
	Status             RepoStatus `json:"status" ts:"Exclude<RepoStatus, 'missing' | 'unreadable'> | ''"`
	UncommittedChanges int        `json:"uncommittedChanges"`
	// Ahead and Behind count commits against the branch's upstream; both are
	// zero when it has none.
	Ahead  int `json:"ahead"`
	Behind int `json:"behind"`
	// LastCommitAt is the committer time of HEAD, zero when unknown.
	LastCommitAt time.Time `json:"lastCommitAt,omitzero"`
	// LastCommit is the commit at HEAD, zero when unknown.
	LastCommit Commit `json:"lastCommit,omitzero"`
	// RemoteGone reports that the upstream branch was deleted on the remote.
	RemoteGone bool `json:"remoteGone"`
	// Unpushed reports that HEAD has commits that are on no remote, which Ahead
	// misses for a branch without an upstream. It is not part of the API.
	Unpushed bool `json:"-"`
	// HasUpstream reports that the branch has an upstream that Ahead and
	// Behind were counted against.
	HasUpstream bool `json:"hasUpstream,omitempty"`
}

const (
	gitRefHead = "HEAD"
	// showUntrackedFiles is the git setting that decides whether untracked
	// files count. A user who sets it to "no" would have a worktree holding
	// only untracked files read as clean, by this package and by git's own
	// check before a removal, so both name the value they need.
	showUntrackedFiles   = "status.showUntrackedFiles"
	untrackedFilesNormal = "normal"
)

// ListWorktrees returns the worktrees linked to the repository at repoPath,
// including per-worktree working-tree status. The first entry is always the
// main worktree.
func ListWorktrees(ctx context.Context, repoPath string) ([]WorktreeInfo, error) {
	ctx, r := startReading(ctx)
	worktrees, err := listWorktreesRaw(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	enrichWorktrees(ctx, repoPath, worktrees)
	if err := r.finish(ctx); err != nil {
		return nil, err
	}
	return worktrees, nil
}

// listWorktreesRaw parses the worktree list without computing per-worktree
// status. The first entry is always the main worktree.
func listWorktreesRaw(ctx context.Context, repoPath string) ([]WorktreeInfo, error) {
	out, err := run(ctx, repoPath, gitSubcmdWorktree, "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("listing worktrees: %w: %s", err, out)
	}

	worktrees := parseWorktreeList(out)
	for i := range worktrees {
		worktrees[i].IsMain = i == 0
	}
	return worktrees, nil
}

// WorktreePaths returns the directories of the worktrees linked to the
// repository at repoPath, the main one included. It asks nothing of the
// worktrees themselves, so one that does not answer does not keep the others
// from being known. There are none where there is no repository.
func WorktreePaths(ctx context.Context, repoPath string) ([]string, error) {
	worktrees, err := listWorktreesRaw(ctx, repoPath)
	if err != nil && !mayBeRepository(repoPath) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(worktrees))
	for i, wt := range worktrees {
		paths[i] = wt.Path
	}
	return paths, nil
}

// mayBeRepository is false only when a directory certainly holds neither a
// checkout nor a bare repository.
func mayBeRepository(dir string) bool {
	for _, name := range []string{".git", gitRefHead} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// parseWorktreeList parses the output of `git worktree list --porcelain`.
func parseWorktreeList(out string) []WorktreeInfo {
	var worktrees []WorktreeInfo
	var current *WorktreeInfo

	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			if current != nil {
				worktrees = append(worktrees, *current)
				current = nil
			}
			continue
		}
		if strings.HasPrefix(line, "worktree ") {
			if current != nil {
				worktrees = append(worktrees, *current)
			}
			current = &WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")}
			continue
		}
		if current != nil {
			applyWorktreeAttr(current, line)
		}
	}
	if current != nil {
		worktrees = append(worktrees, *current)
	}
	return worktrees
}

// applyWorktreeAttr sets a single porcelain attribute on a worktree entry.
func applyWorktreeAttr(wt *WorktreeInfo, line string) {
	attr, rest, _ := strings.Cut(line, " ")
	switch attr {
	case gitRefHead:
		wt.Head = shortSHA(rest)
	case "branch":
		wt.Branch = strings.TrimPrefix(rest, "refs/heads/")
	case "bare":
		wt.IsBare = true
	case "detached":
		wt.Detached = true
	case "locked":
		wt.Locked = true
		wt.LockReason = rest
	case "prunable":
		wt.Prunable = true
		wt.PrunableReason = rest
	}
}

// worktreeForce, given once, lets git remove a dirty worktree; given twice, a
// locked one too.
const worktreeForce = "--force"

// RemoveWorktree removes the worktree at worktreePath from the repository at
// repoPath. When force is true, removal proceeds even if the worktree is dirty
// or locked, which git allows only when --force is given twice; without it git
// refuses both, whatever the caller last saw of the worktree. A worktree whose directory is gone loses its administrative entry.
// The path follows "--" so git can never read it as an option.
//
// Git decides whether the worktree is dirty with its own status call, which
// obeys status.showUntrackedFiles. That setting is overridden for this command,
// so that untracked files always stop a removal that is not forced.
func RemoveWorktree(ctx context.Context, repoPath, worktreePath string, force bool) error {
	args := []string{"-c", showUntrackedFiles + "=" + untrackedFilesNormal, gitSubcmdWorktree, "remove"}
	if force {
		args = append(args, worktreeForce, worktreeForce)
	}
	args = append(args, endOfOptions, worktreePath)
	if out, err := run(ctx, repoPath, args...); err != nil {
		return fmt.Errorf("removing worktree: %w: %s", err, out)
	}
	return nil
}

// shortSHA truncates a full commit SHA to 7 characters.
func shortSHA(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
