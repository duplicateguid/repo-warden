package cmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"udit.ca/arcanum/internal/config"
)

func TestCommandContext(t *testing.T) {
	cmd := &cobra.Command{}
	if commandContext(cmd) == nil {
		t.Error("a command run by hand has no context")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cmd.SetContext(ctx)
	cancel()
	if err := commandContext(cmd).Err(); !errors.Is(err, context.Canceled) {
		t.Errorf("the context of an interrupted command: %v", err)
	}
}

func TestUntilDone(t *testing.T) {
	repos := []string{"/a", "/b", "/c"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if got := slices.Collect(untilDone(ctx, repos)); !slices.Equal(got, repos) {
		t.Errorf("untilDone() = %v, want every repository", got)
	}
	var got []string
	for repoPath := range untilDone(ctx, repos) {
		got = append(got, repoPath)
		if repoPath == "/b" {
			cancel()
		}
	}
	if !slices.Equal(got, repos[:2]) {
		t.Errorf("untilDone() = %v, want none after the interrupt", got)
	}
}

// interruptingRunner answers like the stub until the interrupt, which arrives
// with the first command.
type interruptingRunner struct {
	*gitStubRunner
	cancel context.CancelFunc
}

func (r *interruptingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.cancel()
	_, _ = r.gitStubRunner.Run(ctx, repoPath, args...)
	return "", ctx.Err()
}

// TestInterruptEndsACommandOverAllRepositories checks that an interrupt during
// the first repository leaves the second alone and is what the command reports.
func TestInterruptEndsACommandOverAllRepositories(t *testing.T) {
	tests := []struct {
		name string
		cmd  func() *cobra.Command
		args []string
	}{
		{name: "sync", cmd: syncCmd, args: []string{"--all"}},
		{name: "sync dry run", cmd: syncCmd, args: []string{"--all", "--dry-run"}},
		{name: "pull", cmd: pullCmd, args: []string{"--all"}},
		{name: "amend", cmd: amendCmd, args: []string{"--all"}},
		{name: "ssh", cmd: sshCmd, args: []string{"--all"}},
		{name: "refresh dry run", cmd: refreshCmd, args: []string{"--dry-run"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, second := makeRepoDir(t, "first"), makeRepoDir(t, "second")
			writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: first}, {Path: second}}})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stub := newGitStubRunner()
			useGitRunner(t, &interruptingRunner{gitStubRunner: stub, cancel: cancel})

			cmd := tt.cmd()
			cmd.SetArgs(tt.args)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			var err error
			captureStdout(t, func() { err = cmd.ExecuteContext(ctx) })

			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want the interrupt", err)
			}
			for _, call := range stub.calls {
				if strings.Contains(call, second) {
					t.Errorf("git ran in the second repository: %s", call)
				}
			}
		})
	}
}

// TestInterruptEndsStatusAndRefresh covers the commands that read their
// repositories at the same time: they report the interrupt, not a result.
func TestInterruptEndsStatusAndRefresh(t *testing.T) {
	for name, newCmd := range map[string]func() *cobra.Command{"status": statusCmd, "refresh": refreshCmd} {
		t.Run(name, func(t *testing.T) {
			writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: makeRepoDir(t, "only")}}})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			useGitRunner(t, &interruptingRunner{gitStubRunner: newGitStubRunner(), cancel: cancel})
			cmd := newCmd()
			cmd.SetArgs(nil)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			var err error
			captureStdout(t, func() { err = cmd.ExecuteContext(ctx) })
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want the interrupt", err)
			}
		})
	}
}

func TestInterruptedPRListingDoesNotSayThereAreNone(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: makeRepoDir(t, "only")}}}
	useGitRunner(t, newGitStubRunner())
	if out := captureStdout(t, func() { printAllRepoPRs(ctx, cfg, "gh", false) }); strings.Contains(out, "No open") {
		t.Errorf("output = %q", out)
	}
}

func TestAutoPruneAfterAnInterruptedSync(t *testing.T) {
	repo, tree := prunableRepo(t)
	useRegistry(t, nil)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}, WorktreeAutoPrune: true}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	out := captureStdout(t, func() { autoPruneAfterSync(ctx, cfg, []string{repo}, []string{repo}, false) })
	if out != "" || !listed(t, repo, tree) {
		t.Errorf("output = %q, worktree kept = %v, want nothing done", out, listed(t, repo, tree))
	}
}
