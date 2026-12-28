package git

import (
	"os/exec"
	"strings"
)

// Runner abstracts execution of git commands for testability.
type Runner interface {
	Run(repoPath string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(repoPath string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repoPath}, args...)...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

var runner Runner = execRunner{}

const (
	gitSubcmdRemote        = "remote"
	gitSubcmdRemoteGetURL  = "get-url"
	gitSubcmdRevParse      = "rev-parse"
	gitSubcmdWorktree      = "worktree"
	gitOutputErrorFormat   = "%s: %s"
	remoteOrigin           = "origin"
	remoteOriginPrefix     = "origin/"
	remoteRefsOriginPrefix = "refs/remotes/origin/"
	flagNoMerges           = "--no-merges"
	endOfOptions           = "--"
	versionFileName        = "version.yaml"
)

// DefaultRunner returns the current git command runner.
func DefaultRunner() Runner { return runner }

// SetRunner replaces the git command runner (used in tests).
func SetRunner(r Runner) { runner = r }
