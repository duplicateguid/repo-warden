package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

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

	out, err := output(gitCommand(bounded, kind, repoPath, args), wantsAnswerOnly(ctx))
	return out, explain(ctx, label, kind, err)
}

// output runs cmd and returns what it wrote, trimmed. With answerOnly, a command
// that succeeded returns its standard output alone and as it is: what git warns
// of on standard error is not part of what it was asked.
func output(cmd *boundedexec.Cmd, answerOnly bool) (string, error) {
	if !answerOnly {
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return strings.TrimSpace(stdout.String() + stderr.String()), err
	}
	return stdout.String(), nil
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
//
// It gets a session of its own, which ends as a whole when it is stopped: a
// child that goes on would write to the repository, or hold its lock, while the
// caller repairs it. That also takes the terminal away, and with it Ctrl-C, so
// a command that may ask something there shares the caller's session instead.
func gitCommand(ctx context.Context, kind commandKind, repoPath string, args []string) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, gitBinary, append([]string{"-C", repoPath}, args...)...).TerminateFirst()
	cmd.Env = append(os.Environ(), kind.env()...)
	if !mayPrompt(kind, args) || !hasTerminal() {
		cmd.KillGroup()
	}
	return cmd
}

// hasTerminal reports whether this process has a controlling terminal, on which
// ssh or gpg may ask for a passphrase. The service has none.
var hasTerminal = sync.OnceValue(func() bool {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
})

// runner is the Runner in use, nil for git itself. It is atomic because a test
// can replace it while background work of an earlier one still runs git.
var runner atomic.Pointer[Runner]

const (
	gitSubcmdRemote        = "remote"
	gitSubcmdRemoteGetURL  = "get-url"
	gitSubcmdRevParse      = "rev-parse"
	gitSubcmdWorktree      = "worktree"
	gitSubcmdPull          = "pull"
	gitSubcmdFetch         = "fetch"
	gitSubcmdCatFile       = "cat-file"
	gitSubcmdRebase        = "rebase"
	currentUpstream        = "@{upstream}"
	flagFFOnly             = "--ff-only"
	flagAbort              = "--abort"
	gitOutputErrorFormat   = "%w: %s"
	remoteOrigin           = "origin"
	remoteOriginPrefix     = "origin/"
	remoteRefsOriginPrefix = "refs/remotes/origin/"
	flagNoMerges           = "--no-merges"
	endOfOptions           = "--"
	versionFileName        = "version.yaml"
)

// DefaultRunner returns the current git command runner.
func DefaultRunner() Runner {
	if r := runner.Load(); r != nil {
		return *r
	}
	return execRunner{}
}

// SetRunner replaces the git command runner (used in tests). With nil it is git
// itself again.
func SetRunner(r Runner) {
	if r == nil {
		runner.Store(nil)
		return
	}
	runner.Store(&r)
}
