package refresh

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/repolock"
)

// BranchStatus describes the outcome of a branch update attempt.
type BranchStatus int

const (
	StatusUpdated    BranchStatus = iota // Fast-forwarded successfully
	StatusUpToDate                       // Already current with upstream
	StatusSkipped                        // Diverged — not safe to fast-forward
	StatusNoUpstream                     // No upstream tracking branch configured
	StatusError                          // Git operation failed
	StatusBlocked                        // Files in the working tree stop a sync; a refresh never says so
)

// BranchResult holds the outcome for a single branch.
type BranchResult struct {
	Name     string       `json:"name"`
	Upstream string       `json:"upstream"`
	Status   BranchStatus `json:"status"`
	Detail   string       `json:"detail"`
	// Diverged says that a sync left the branch Name alone because it has
	// diverged. A refresh leaves it false.
	Diverged bool `json:"-"`
	// DivergedFrom is what it diverged from. See git.SyncResult.DivergedFrom.
	DivergedFrom string `json:"-"`
}

// RepoResult holds the outcome of refreshing a single repository.
type RepoResult struct {
	Path     string         `json:"path"`
	Branches []BranchResult `json:"branches"`
	Error    string         `json:"error,omitempty"`
	// Busy says that the repository was left to another operation under way.
	Busy bool `json:"-"`
}

// Summary holds the aggregate result of refreshing multiple repositories.
type Summary struct {
	Repos           []RepoResult `json:"repos" ts:"-"`
	TotalRepos      int          `json:"totalRepos"`
	TotalUpdated    int          `json:"totalUpdated"`
	TotalUpToDate   int          `json:"totalUpToDate"`
	TotalSkipped    int          `json:"totalSkipped"`
	TotalNoUpstream int          `json:"totalNoUpstream"`
	TotalErrors     int          `json:"totalErrors"`
	FinishedAt      time.Time    `json:"finishedAt"`
}

type branchInfo struct {
	name     string
	upstream string
	ahead    int
	behind   int
}

var (
	aheadRe  = regexp.MustCompile(`ahead (\d+)`)
	behindRe = regexp.MustCompile(`behind (\d+)`)
)

// RefreshRepo fetches all remotes and fast-forwards every eligible local branch.
func RefreshRepo(ctx context.Context, repoPath string, r git.Runner) *RepoResult {
	result := &RepoResult{Path: repoPath}

	// Fetch all remotes with prune.
	if err := git.FetchAll(ctx, r, repoPath); err != nil {
		result.Error = fmt.Sprintf("fetch failed: %v", err)
		return result
	}

	currentBranch, err := r.Run(ctx, repoPath, "branch", "--show-current")
	if err != nil {
		result.Error = fmt.Sprintf("getting current branch: %v", err)
		return result
	}
	currentBranch = strings.TrimSpace(currentBranch)

	branches, err := listBranches(ctx, repoPath, r)
	if err != nil {
		result.Error = fmt.Sprintf("listing branches: %v", err)
		return result
	}

	for _, b := range branches {
		br := updateBranch(ctx, repoPath, b, currentBranch, r)
		result.Branches = append(result.Branches, br)
	}

	return result
}

// PreviewRepo reports what RefreshRepo would do, judged from the tracking refs
// already on disk. It does not fetch and changes nothing.
func PreviewRepo(ctx context.Context, repoPath string, r git.Runner) *RepoResult {
	result := &RepoResult{Path: repoPath}

	branches, err := listBranches(ctx, repoPath, r)
	if err != nil {
		result.Error = fmt.Sprintf("listing branches: %v", err)
		return result
	}

	for _, b := range branches {
		result.Branches = append(result.Branches, previewBranch(b))
	}
	return result
}

// NotRun is the result of a repository that could not be had from
// repolock.Locks.Acquire, given the error of that. One that is busy counts as
// skipped, not as failed.
func NotRun(repoPath string, err error) RepoResult {
	if !errors.Is(err, repolock.ErrBusy) {
		return RepoResult{Path: repoPath, Error: err.Error()}
	}
	skipped := BranchResult{Name: filepath.Base(repoPath), Status: StatusSkipped, Detail: err.Error()}
	return RepoResult{Path: repoPath, Branches: []BranchResult{skipped}, Busy: true}
}

// RefreshAll refreshes every repo in the list and returns an aggregate summary.
// It holds each in locks while at it.
func RefreshAll(ctx context.Context, repos []string, r git.Runner, locks *repolock.Locks) *Summary {
	// Each RefreshRepo runs a network fetch plus several git subprocesses, so
	// wall time in a serial loop is the sum of every repo. Fan the per-repo work
	// out across a bounded pool; results are index-ordered and aggregated
	// single-threaded below, so counts and ordering stay deterministic.
	results := parallel.Map(repos, func(_ int, repoPath string) *RepoResult {
		release, err := locks.Acquire(ctx, repoPath)
		if err != nil {
			result := NotRun(repoPath, err)
			return &result
		}
		defer release()
		return RefreshRepo(ctx, repoPath, r)
	})

	s := &Summary{}
	for _, rr := range results {
		s.Repos = append(s.Repos, *rr)
		if rr.Error != "" {
			s.TotalErrors++
		}
		for _, br := range rr.Branches {
			switch br.Status {
			case StatusUpdated:
				s.TotalUpdated++
			case StatusUpToDate:
				s.TotalUpToDate++
			case StatusSkipped:
				s.TotalSkipped++
			case StatusNoUpstream:
				s.TotalNoUpstream++
			case StatusError:
				s.TotalErrors++
			case StatusBlocked:
			}
		}
	}
	s.TotalRepos = len(repos)
	s.FinishedAt = time.Now()
	return s
}

func listBranches(ctx context.Context, repoPath string, r git.Runner) ([]branchInfo, error) {
	// Not refname:short, which is heads/<name> when a tag has the same name.
	format := "%(refname:lstrip=2)|%(upstream:short)|%(upstream:track)"
	output, err := r.Run(ctx, repoPath, "for-each-ref", "--format="+format, "refs/heads/")
	if err != nil {
		return nil, err
	}

	branches := make([]branchInfo, 0, strings.Count(output, "\n")+1)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		branches = append(branches, parseBranchLine(line))
	}
	return branches, nil
}

func parseBranchLine(line string) branchInfo {
	parts := strings.SplitN(line, "|", 3)
	b := branchInfo{name: parts[0]}
	if len(parts) > 1 {
		b.upstream = parts[1]
	}
	if len(parts) > 2 {
		b.ahead, b.behind = parseTrackInfo(parts[2])
	}
	return b
}

func parseTrackInfo(track string) (ahead, behind int) {
	if m := aheadRe.FindStringSubmatch(track); len(m) > 1 {
		ahead, _ = strconv.Atoi(m[1])
	}
	if m := behindRe.FindStringSubmatch(track); len(m) > 1 {
		behind, _ = strconv.Atoi(m[1])
	}
	return ahead, behind
}

func updateBranch(ctx context.Context, repoPath string, b branchInfo, currentBranch string, r git.Runner) BranchResult {
	if br, settled := settledBranch(b); settled {
		return br
	}
	return fastForwardBranch(ctx, repoPath, b, currentBranch, r)
}

func previewBranch(b branchInfo) BranchResult {
	if br, settled := settledBranch(b); settled {
		return br
	}
	return BranchResult{
		Name:     b.name,
		Upstream: b.upstream,
		Status:   StatusUpdated,
		Detail:   fmt.Sprintf("would fast-forward (%d behind)", b.behind),
	}
}

// settledBranch reports the outcome for a branch that is not to be moved.
// settled is false when the branch is eligible for a fast-forward.
func settledBranch(b branchInfo) (result BranchResult, settled bool) {
	br := BranchResult{Name: b.name, Upstream: b.upstream}

	if b.upstream == "" {
		br.Status = StatusNoUpstream
		br.Detail = "no upstream tracking branch"
		return br, true
	}

	if b.ahead > 0 && b.behind > 0 {
		br.Status = StatusSkipped
		br.Detail = fmt.Sprintf("diverged (%d ahead, %d behind)", b.ahead, b.behind)
		return br, true
	}

	if b.behind == 0 {
		br.Status = StatusUpToDate
		br.Detail = "already up to date"
		return br, true
	}

	return br, false
}

func fastForwardBranch(ctx context.Context, repoPath string, b branchInfo, currentBranch string, r git.Runner) BranchResult {
	br := BranchResult{
		Name:     b.name,
		Upstream: b.upstream,
	}

	var err error
	if b.name == currentBranch {
		// Not a pull: that would fetch again, and be stopped with ctx while it
		// writes the files.
		submodules := git.ReadSubmodules(ctx, r, repoPath)
		// The helper of a sync: a bare merge overwrites ignored files, and can
		// drop the update by the user's merge options.
		err = git.ForRetry(git.FastForward(ctx, repoPath, b.name, "@{upstream}"))
		if err == nil {
			err = submodules.Update(ctx)
		}
	} else {
		_, err = r.Run(ctx, repoPath, "branch", "-f", b.name, b.upstream)
	}

	if err != nil {
		br.Status = StatusError
		br.Detail = fmt.Sprintf("failed to update: %v", err)
		return br
	}

	br.Status = StatusUpdated
	br.Detail = fmt.Sprintf("fast-forwarded (%d behind)", b.behind)
	return br
}
