package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
)

// TestPRReadsAreBoundedByTheCommandContext pins that both `arc pr` shapes — the
// sweep and the named repository — come back when their context expires.
//
// The parent deadline is deliberately far shorter than ghPRReadTimeout.
// prReadContext derives from the caller's context, so the earlier of the two
// wins and the assertion holds without spending fifteen real seconds per case.
// TestPRReadContextAppliesItsOwnCeiling covers the other direction: that a
// caller with no deadline still gets one.
func TestPRReadsAreBoundedByTheCommandContext(t *testing.T) {
	repoPath := initGitHubRepo(t)

	stubs := []struct {
		name   string
		script string
	}{
		{
			// Exits immediately, leaving a background child on the inherited
			// stdout. This is the shape a context alone cannot fix: the process
			// the kill targets is already gone, so only WaitDelay closes the
			// pipe. Remove cmd.WaitDelay from internal/github/run.go and this
			// case hangs to assertPRCallReturns's budget rather than failing.
			name:   "a lingering grandchild holds the output pipe",
			script: "#!/bin/sh\nsleep 60 &\nexit 0\n",
		},
		{
			// Blocks in the foreground, so there is a live child for the deadline to
			// kill. Without the deadline this one hangs.
			name:   "gh never exits",
			script: "#!/bin/sh\nsleep 60\n",
		},
	}

	calls := []struct {
		name string
		call func(ctx context.Context, ghPath string)
	}{
		{
			name: "printRepoPR, the sweep",
			call: func(ctx context.Context, ghPath string) {
				if printRepoPR(ctx, repoPath, ghPath, true) {
					t.Error("printRepoPR() = true, want false for a call that timed out")
				}
			},
		},
		{
			name: "showRepoPR, the named repository",
			call: func(ctx context.Context, ghPath string) {
				if showRepoPR(ctx, repoPath, "github-repo", ghPath) == nil {
					t.Error("showRepoPR() error = nil, want the deadline")
				}
			},
		},
	}

	// The cases wait side by side. Standard output is redirected once around
	// all of them, because it is the process's: the group returns only when its
	// parallel subtests have.
	_ = captureStdout(t, func() {
		t.Run("cases", func(t *testing.T) {
			for _, stub := range stubs {
				for _, tc := range calls {
					t.Run(stub.name+"/"+tc.name, func(t *testing.T) {
						t.Parallel()
						ghPath := wedgedGH(t, stub.script)
						ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
						t.Cleanup(cancel)

						start := time.Now()
						assertPRCallReturns(t, func() { tc.call(ctx, ghPath) })
						if elapsed := time.Since(start); elapsed > 10*time.Second {
							t.Fatalf("returned only after %s; the deadline did not interrupt it", elapsed)
						}
					})
				}
			}
		})
	})
}

// assertPRCallReturns fails rather than hangs when the bound does not hold. A
// bare call would wedge the whole test binary until `go test`'s own timeout
// killed it, reported as a panic in whichever test happened to be running.
func assertPRCallReturns(t *testing.T, call func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		call()
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("the call did not return — `arc pr` is not bounding its gh subprocess")
	}
}

// TestPRReadContextAppliesItsOwnCeiling pins the half the derivation is for: a
// caller that hands over no deadline still gets one, and a caller that hands
// over an earlier one keeps it.
func TestPRReadContextAppliesItsOwnCeiling(t *testing.T) {
	t.Parallel()

	shorter := 2 * time.Second
	tests := []struct {
		name       string
		parent     func(t *testing.T) context.Context
		wantAtMost time.Duration
	}{
		{
			name:       "no parent deadline takes the ceiling",
			parent:     func(*testing.T) context.Context { return context.Background() },
			wantAtMost: ghPRReadTimeout,
		},
		{
			name: "a nil context is still bounded",
			// cmd.Context() is never nil under Execute, but RunE is reachable
			// from a hand-built command, and a nil there must not become an
			// unbounded call by way of a panic-free fallback to Background.
			parent:     func(*testing.T) context.Context { return nil }, //nolint:nilnil
			wantAtMost: ghPRReadTimeout,
		},
		{
			name: "an earlier parent deadline wins",
			parent: func(t *testing.T) context.Context {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), shorter)
				t.Cleanup(cancel)
				return ctx
			},
			wantAtMost: shorter,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := prReadContext(tc.parent(t))
			defer cancel()

			deadline, ok := ctx.Deadline()
			if !ok {
				t.Fatal("prReadContext() returned a context with no deadline")
			}
			if remaining := time.Until(deadline); remaining <= 0 || remaining > tc.wantAtMost {
				t.Fatalf("deadline was %s away, want (0, %s]", remaining, tc.wantAtMost)
			}
		})
	}
}

// TestPRCommandRunEThreadsTheCommandContext covers the path the binary takes,
// which the tests above bypass by calling the helpers: prCmd's RunE is the only
// place cmd.Context() is read, and a cancelled context must reach gh from there.
func TestPRCommandRunEThreadsTheCommandContext(t *testing.T) {
	repo := initGitHubRepo(t)
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	// A stub that never exits, so the only way this call returns is the
	// cancelled context reaching it.
	started := filepath.Join(t.TempDir(), "started")
	gh := wedgedGH(t, "#!/bin/sh\n: > '"+started+"'\nsleep 60\n")
	t.Setenv("PATH", filepath.Dir(gh)+string(os.PathListSeparator)+os.Getenv("PATH"))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The interrupt arrives while gh runs: before that, the command would end
	// without having started it.
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	command := prCmd()
	// Explicitly empty, not nil: Cobra reads a nil args slice as "use
	// os.Args[1:]", which under `go test` is the test runner's own flags. The
	// command would then fail argument parsing and return before RunE ever ran —
	// a test for the path every other test bypasses, itself bypassing it.
	command.SetArgs([]string{})
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)

	var (
		out    string
		runErr error
	)
	assertPRCallReturns(t, func() {
		out = captureStdout(t, func() { runErr = command.ExecuteContext(ctx) })
	})

	if !errors.Is(runErr, context.Canceled) {
		t.Fatalf("ExecuteContext() error = %v, want the interrupt", runErr)
	}
	// Proof that RunE actually ran and that the context travelled all the way to
	// the subprocess. Without both, this test would pass by returning early —
	// which is the failure mode it exists to rule out, so it must not be able to
	// fall into it silently.
	if !strings.Contains(out, "gh pr view") {
		t.Fatalf("output = %q; RunE never reached the repository sweep", out)
	}
	if !strings.Contains(out, "context canceled") {
		t.Fatalf("output = %q; the command's context did not reach gh — it was replaced somewhere "+
			"between RunE and the subprocess", out)
	}
}

// TestExecuteInstallsSignalAwareness pins that the root command runs under a
// context that can be cancelled. It checks for a Done channel, which
// context.Background() has not, because raising SIGINT inside `go test` would
// end the test binary.
func TestExecuteInstallsSignalAwareness(t *testing.T) {
	var (
		cancellable bool
		liveAtRun   bool
		ran         bool
	)
	probe := &cobra.Command{
		Use: "probe-signal-awareness",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Read inside the run, not after. Execute defers `stop()`, which
			// restores the default signal disposition and ends the context, so
			// by the time Execute returns the context is legitimately done.
			ctx := cmd.Context()
			ran = true
			cancellable = ctx.Done() != nil
			liveAtRun = ctx.Err() == nil
			return nil
		},
	}
	rootCmd.AddCommand(probe)
	t.Cleanup(func() { rootCmd.RemoveCommand(probe) })

	original := os.Args
	os.Args = []string{"arc", "probe-signal-awareness"}
	t.Cleanup(func() { os.Args = original })

	if err := Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !ran {
		t.Fatal("the command never ran")
	}
	if !cancellable {
		t.Fatal("cmd.Context() has no Done channel — Execute is handing commands an uncancellable context")
	}
	if !liveAtRun {
		t.Fatal("cmd.Context() was already done when the command started")
	}
}

// TestReleaseSignalsOnCancelRestoresDefaultHandling pins that the signal handler
// is released as soon as the context ends, so that a second Ctrl-C kills a
// command that is still winding down. The wiring is checked, not a signal, since
// a second one would end the test binary.
func TestReleaseSignalsOnCancelRestoresDefaultHandling(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	released := make(chan struct{})
	releaseSignalsOnCancel(ctx, func() { close(released) })

	select {
	case <-released:
		t.Fatal("the signal trap was released before the context ended")
	case <-time.After(20 * time.Millisecond):
	}

	cancel()

	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("the signal trap was not released when the context ended — a second Ctrl-C " +
			"would still be swallowed while the command winds down")
	}
}
