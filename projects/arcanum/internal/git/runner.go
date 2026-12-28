package git

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"udit.ca/arcanum/internal/boundedexec"
)

// Runner abstracts execution of git commands for testability.
type Runner interface {
	// Run runs git with args in repoPath and returns its trimmed output, which
	// has what git said on an error too. It always returns: see commandKind for
	// how long each command may take and what ending ctx does to it. When git
	// was stopped or not started for that reason, boundedexec.Interrupted is
	// true of the error, and its failure says nothing about the repository.
	Run(ctx context.Context, repoPath string, args ...string) (string, error)
}

type execRunner struct{}

const (
	gitBinary = "git"
	// A command that waits for a password on a terminal nobody is watching
	// would only end at its deadline.
	envNoPrompt = "GIT_TERMINAL_PROMPT=0"
	// Without this, git status takes index.lock to save what it refreshed, and
	// a git command the user or an agent runs at that moment fails.
	envNoOptionalLocks = "GIT_OPTIONAL_LOCKS=0"
)

func (execRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	kind := kindOf(args)
	label := gitBinary + " " + subcommand(args)
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("%s: not started: %w", label, err)
	}
	bounded, cancel := kind.bound(ctx)
	defer cancel()

	out, err := gitCommand(bounded, kind, repoPath, args).CombinedOutput()
	return strings.TrimSpace(string(out)), explain(ctx, label, kind, err)
}

// explain says which command was stopped and why, and leaves the error of a git
// that answered, if only by failing, as it is.
func explain(ctx context.Context, label string, kind commandKind, err error) error {
	if !boundedexec.Interrupted(err) {
		return err
	}
	if ctx.Err() == nil {
		return fmt.Errorf("%s: stopped after %s: %w", label, kind.timeout(), err)
	}
	return fmt.Errorf("%s: %w", label, err)
}

// gitCommand is the one place this package starts git, which execguard checks.
// Git is asked to stop before it is killed, so that it removes its lock files.
func gitCommand(ctx context.Context, kind commandKind, repoPath string, args []string) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, gitBinary, append([]string{"-C", repoPath}, args...)...).TerminateFirst()
	cmd.Env = append(os.Environ(), kind.env()...)
	if !hasTerminal() {
		cmd.KillGroup()
	}
	return cmd
}

// hasTerminal reports whether this process has a controlling terminal, on which
// ssh or gpg may ask for a passphrase. They cannot when they are in a process
// group of their own. The service has none, and there ending the group matters:
// an ssh left behind by a stopped fetch would wait on its dead connection.
var hasTerminal = sync.OnceValue(func() bool {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
})

var runner Runner = execRunner{}

const (
	gitSubcmdRemote        = "remote"
	gitSubcmdRemoteGetURL  = "get-url"
	gitSubcmdRevParse      = "rev-parse"
	gitSubcmdWorktree      = "worktree"
	gitOutputErrorFormat   = "%w: %s"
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
