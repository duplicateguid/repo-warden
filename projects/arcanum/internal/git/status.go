package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/security"
)

type RepoStatus string

const (
	StatusClean       RepoStatus = "clean"
	StatusUncommitted RepoStatus = "uncommitted"
	StatusAhead       RepoStatus = "ahead"
	StatusBehind      RepoStatus = "behind"
	StatusDiverged    RepoStatus = "diverged"
	StatusConflict    RepoStatus = "conflict"
	StatusMissing     RepoStatus = "missing"
)

type RepoInfo struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Path               string     `json:"path"`
	Branch             string     `json:"branch"`
	Status             RepoStatus `json:"status"`
	LastCommit         string     `json:"lastCommit"`
	LastPull           string     `json:"lastPull"`
	Ahead              int        `json:"ahead"`
	Behind             int        `json:"behind"`
	UncommittedChanges int        `json:"uncommittedChanges"`
	IsGitHub           bool       `json:"isGitHub"`
	HasGolem           bool       `json:"hasGolem"`
	// HasDocs reports a Hugo site under docs/ that the docs server can serve.
	HasDocs         bool                  `json:"hasDocs"`
	HeadCommit      string                `json:"headCommit"`
	SecuritySummary *security.ScanSummary `json:"securitySummary,omitempty"`
	SecurityStatus  string                `json:"securityStatus,omitempty"`
	Ecosystems      []string              `json:"ecosystems,omitempty"`
	EcosystemPaths  map[string][]string   `json:"ecosystemPaths,omitempty"`
	RemoteURL       string                `json:"remoteUrl"`
	RemoteProtocol  RemoteProtocol        `json:"remoteProtocol"`
	IsWorktree      bool                  `json:"isWorktree"`
	MainRepoPath    string                `json:"mainRepoPath,omitempty"`
	Worktrees       []WorktreeInfo        `json:"worktrees,omitempty"`
	Version         string                `json:"version,omitempty"`
}

func countUncommitted(statusOutput string) int {
	if statusOutput == "" {
		return 0
	}
	// Count porcelain lines without allocating a slice via strings.Split. The
	// output has no trailing newline, so line count is newline count + 1.
	return strings.Count(statusOutput, "\n") + 1
}

func detectConflicts(statusOutput string) bool {
	if statusOutput == "" {
		return false
	}
	for _, line := range strings.Split(statusOutput, "\n") {
		if len(line) >= 2 && (line[0] == 'U' || line[1] == 'U' ||
			(line[0] == 'A' && line[1] == 'A') ||
			(line[0] == 'D' && line[1] == 'D')) {
			return true
		}
	}
	return false
}

func determineStatus(uncommitted int, ahead, behind int) RepoStatus {
	switch {
	case uncommitted > 0:
		return StatusUncommitted
	case ahead > 0 && behind > 0:
		return StatusDiverged
	case ahead > 0:
		return StatusAhead
	case behind > 0:
		return StatusBehind
	default:
		return StatusClean
	}
}

func GetRepoInfo(ctx context.Context, repoPath string) (*RepoInfo, error) {
	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}

	info := &RepoInfo{
		ID:   PathToID(absPath),
		Name: filepath.Base(absPath),
		Path: absPath,
	}

	branch, err := parseBranch(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	info.Branch = branch

	statusOut, err := runner.Run(ctx, repoPath, "status", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("getting status: %w", err)
	}

	info.UncommittedChanges = countUncommitted(statusOut)

	if detectConflicts(statusOut) {
		info.Status = StatusConflict
	} else {
		info.Ahead, info.Behind = parseAheadBehind(ctx, repoPath)
		info.Status = determineStatus(info.UncommittedChanges, info.Ahead, info.Behind)
	}

	if commitTime, err := runner.Run(ctx, repoPath, "log", "-1", "--format=%cr"); err == nil {
		info.LastCommit = commitTime
	}
	if headSHA, err := runner.Run(ctx, repoPath, gitSubcmdRevParse, "--short", "HEAD"); err == nil {
		info.HeadCommit = headSHA
	}

	info.LastPull = getLastPullTime(repoPath)

	// Fetch the origin remote URL once and derive both the GitHub flag and the
	// protocol from it, instead of running `git remote get-url origin` for each.
	if remoteURL, err := GetRemoteURL(ctx, repoPath); err == nil {
		info.RemoteURL = remoteURL
		info.IsGitHub = strings.Contains(strings.ToLower(remoteURL), "github.com")
		info.RemoteProtocol = DetectProtocol(remoteURL)
	} else {
		info.RemoteProtocol = ProtocolUnknown
	}

	// Detect golem-managed repos by presence of version.yaml
	_, err = os.Stat(filepath.Join(absPath, versionFileName))
	if err == nil {
		info.HasGolem = true
		info.Version = resolveRepoVersion(ctx, absPath)
	}

	info.HasDocs = docserver.HasDocs(absPath)

	attachWorktreeSummary(ctx, info, repoPath)

	if err := stopped(ctx); err != nil {
		return nil, err
	}
	return info, nil
}

// stopped returns an error once ctx has ended. A read made of several commands
// ends with it, because those that did not run left their part at zero, which
// says "clean" and "nothing to push".
func stopped(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("reading the repository was interrupted: %w", err)
	}
	return nil
}

// attachWorktreeSummary populates worktree fields on info. The main worktree's
// own status is already captured on info, so per-worktree status is computed
// only when more than one worktree exists (the case that drives the UI badge).
func attachWorktreeSummary(ctx context.Context, info *RepoInfo, repoPath string) {
	worktrees, err := listWorktreesRaw(ctx, repoPath)
	if err != nil {
		return
	}
	if len(worktrees) <= 1 {
		return
	}
	defaultBranch, _ := GetDefaultBranch(ctx, repoPath)
	for i := range worktrees {
		enrichWorktreeStatus(ctx, &worktrees[i], defaultBranch)
	}
	info.Worktrees = worktrees
}

func getLastPullTime(repoPath string) string {
	fetchHead := filepath.Join(repoPath, ".git", "FETCH_HEAD")
	info, err := os.Stat(fetchHead)
	if err != nil {
		return "never"
	}
	return timeAgo(info.ModTime())
}

func timeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		m := int(d.Minutes())
		if m == 1 {
			return "1m ago"
		}
		return fmt.Sprintf("%dm ago", m)
	case d < 24*time.Hour:
		h := int(d.Hours())
		if h == 1 {
			return "1h ago"
		}
		return fmt.Sprintf("%dh ago", h)
	case d < 7*24*time.Hour:
		days := int(d.Hours() / 24)
		if days == 1 {
			return "1d ago"
		}
		return fmt.Sprintf("%dd ago", days)
	default:
		weeks := int(d.Hours() / 24 / 7)
		if weeks == 1 {
			return "1w ago"
		}
		return fmt.Sprintf("%dw ago", weeks)
	}
}
