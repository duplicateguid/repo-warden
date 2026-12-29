package github

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

// The bound on every gh subprocess this package starts.
//
// Each stub below starts a background child that outlives it and keeps stdout
// open, as gh's credential helper and pager can. A deadline alone does not end
// such a call: without the WaitDelay in boundedexec.Command these tests hang.

// hangingGHStub writes a gh stub that exits immediately but leaves a background
// child holding the inherited stdout pipe open for far longer than any test
// should wait.
//
// The parent shell exiting is deliberate. It means the process the context kills
// is already gone, so nothing the context does can close the pipe — only
// WaitDelay can. `t.TempDir()` keeps the script off the working directory, which
// CI may mount read-only.
func hangingGHStub(t *testing.T) string {
	t.Helper()
	return writeGHStub(t, "#!/bin/sh\nsleep 60 &\nexit 0\n")
}

// sleepingGHStub writes a gh stub that blocks in the foreground, so the context
// has a live child to kill.
func sleepingGHStub(t *testing.T) string {
	t.Helper()
	return writeGHStub(t, "#!/bin/sh\nsleep 60\n")
}

// assertReturnsQuickly fails rather than hangs when the bound does not hold.
//
// A bare call would wedge the whole test binary until `go test`'s own timeout
// killed it ten minutes later, reported as a panic in whatever test happened to
// be running. Racing the call against a timer turns that into a legible failure
// naming the call that did not come back.
func assertReturnsQuickly(t *testing.T, budget time.Duration, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(budget):
		t.Fatalf("the call did not return within %s — the subprocess bound is not holding", budget)
		return nil
	}
}

// TestGHCallsHonourTheDeadline shows that the bound works: each entry point
// below comes back when its context expires. Its list is not complete; that no
// file goes around the bound is what TestNoFileReachesForExecDirectly checks.
//
// The stubs fail in different ways: a gh that never exits is ended by the
// deadline, one that leaves a child on the pipe only by WaitDelay.
func TestGHCallsHonourTheDeadline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		stub func(*testing.T) string
		call func(ctx context.Context, ghPath string) error
	}{
		{
			name: "GetPRForBranch",
			stub: hangingGHStub,
			call: func(ctx context.Context, ghPath string) error {
				_, err := GetPRForBranch(ctx, t.TempDir(), "main", ghPath, nil)
				return err
			},
		},
		{
			name: "SearchAssignedPRs",
			stub: hangingGHStub,
			call: func(ctx context.Context, ghPath string) error {
				_, err := SearchAssignedPRs(ctx, ghPath, nil)
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ghPath := tc.stub(t)
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			t.Cleanup(cancel)

			start := time.Now()
			err := assertReturnsQuickly(t, 15*time.Second, func() error { return tc.call(ctx, ghPath) })
			if elapsed := time.Since(start); elapsed > 10*time.Second {
				t.Fatalf("returned only after %s; the deadline did not interrupt it", elapsed)
			}
			if err == nil {
				t.Fatal("expected a deadline error, got nil")
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("error %v is not errors.Is(context.DeadlineExceeded)", err)
			}
		})
	}
}

// TestBulkPRWritesHonourTheDeadline covers the bulk mutations separately,
// because their contract is a map of per-PR errors rather than one error — a
// shape the table above cannot express without flattening away the thing worth
// asserting, which is that *every* target is accounted for rather than the batch
// stopping at the first wedge.
func TestBulkPRWritesHonourTheDeadline(t *testing.T) {
	t.Parallel()
	targets := []BulkPRTarget{{Repo: "o/r", Number: 1}, {Repo: "o/r", Number: 2}}

	cases := []struct {
		name string
		call func(ctx context.Context, ghPath string) map[string]error
	}{
		{
			name: "BulkApprove",
			call: func(ctx context.Context, ghPath string) map[string]error {
				return BulkApprove(ctx, ghPath, nil, targets)
			},
		},
		{
			name: "BulkAutoMerge",
			call: func(ctx context.Context, ghPath string) map[string]error {
				return BulkAutoMerge(ctx, ghPath, nil, targets)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ghPath := hangingGHStub(t)
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			t.Cleanup(cancel)

			var results map[string]error
			err := assertReturnsQuickly(t, 15*time.Second, func() error {
				results = tc.call(ctx, ghPath)
				return nil
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(results) != len(targets) {
				t.Fatalf("got %d results, want one per target (%d)", len(results), len(targets))
			}
			for key, resultErr := range results {
				if !errors.Is(resultErr, context.DeadlineExceeded) {
					t.Fatalf("%s: error %v is not errors.Is(context.DeadlineExceeded)", key, resultErr)
				}
			}
		})
	}
}

// TestGHCallsHonourCancellation pins the other context arm, so a caller that
// gives up is reported as cancellation rather than as a GitHub refusal — the two
// mean different things to the surfaces that render them.
func TestGHCallsHonourCancellation(t *testing.T) {
	t.Parallel()
	ghPath := hangingGHStub(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()

	err := assertReturnsQuickly(t, 15*time.Second, func() error {
		_, callErr := GetPRForBranch(ctx, t.TempDir(), "main", ghPath, nil)
		return callErr
	})
	if err == nil {
		t.Fatal("expected a cancellation error, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v is not errors.Is(context.Canceled)", err)
	}
}

// TestWaitDelayAfterACleanExitIsNotAFailure is the counterpart guard, and the
// one that keeps the bound from becoming a liability.
//
// When a helper lingers on the pipe past a *successful* run, Wait reports
// exec.ErrWaitDelay. That says only that something was still holding a pipe
// open when the work itself had already finished; treating it as an error would
// fail good work because gh's credential helper took an extra breath. The output
// is already in hand, so it is returned.
func TestWaitDelayAfterACleanExitIsNotAFailure(t *testing.T) {
	t.Parallel()
	// Exits 0 with the real answer already written, but leaves a child holding
	// stdout — exactly the lingering-helper shape, minus any failure.
	ghPath := writeGHStub(t, "#!/bin/sh\nprintf '{\"body\":\"the body\"}'\nsleep 30 &\nexit 0\n")

	// No deadline: the context stays live throughout, so ctx.Err() is nil and
	// ErrWaitDelay is the only thing that could turn this into an error.
	body, err := runGH(context.Background(), ghPath, nil, "api", "user")
	if err != nil {
		t.Fatalf("a clean exit with a lingering helper was reported as an error: %v", err)
	}
	if string(body) != `{"body":"the body"}` {
		t.Fatalf("body = %q, want the stub response", body)
	}
}

// TestRunGHClassification covers the three error shapes at the chokepoint.
func TestRunGHClassification(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		script    string
		ctxFn     func() (context.Context, context.CancelFunc)
		wantErr   bool
		wantIs    error
		wantHas   string
		wantOutIs string
	}{
		{
			name:   "success passes the output through",
			script: "#!/bin/sh\nprintf 'hello'\n",
			ctxFn: func() (context.Context, context.CancelFunc) {
				return context.WithCancel(context.Background())
			},
			wantOutIs: "hello",
		},
		{
			name:   "a non-zero exit keeps gh's own words",
			script: "#!/bin/sh\necho 'gh: not authenticated' >&2\nexit 1\n",
			ctxFn: func() (context.Context, context.CancelFunc) {
				return context.WithCancel(context.Background())
			},
			wantErr: true, wantHas: "not authenticated",
		},
		{
			name:   "an expired deadline wins over the process's own error",
			script: "#!/bin/sh\nsleep 60 &\nexit 0\n",
			ctxFn: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 200*time.Millisecond)
			},
			wantErr: true, wantIs: context.DeadlineExceeded,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ghPath := writeGHStub(t, tc.script)
			ctx, cancel := tc.ctxFn()
			t.Cleanup(cancel)

			var out []byte
			err := assertReturnsQuickly(t, 15*time.Second, func() error {
				var runErr error
				out, runErr = runGH(ctx, ghPath, nil, "api", "user")
				return runErr
			})

			switch {
			case tc.wantErr && err == nil:
				t.Fatalf("expected an error, got nil (out=%q)", out)
			case !tc.wantErr && err != nil:
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantIs != nil && !errors.Is(err, tc.wantIs) {
				t.Fatalf("error %v is not errors.Is(%v)", err, tc.wantIs)
			}
			if tc.wantHas != "" && !strings.Contains(err.Error(), tc.wantHas) {
				t.Fatalf("error %q does not mention %q", err, tc.wantHas)
			}
			if tc.wantOutIs != "" && string(out) != tc.wantOutIs {
				t.Fatalf("out = %q, want %q", out, tc.wantOutIs)
			}
		})
	}
}

// TestGHCommandAlwaysSetsTheBound is the structural guard behind the behavioural
// ones: the point of routing every call through ghCommand is that a new site
// cannot be written without the bound, so the bound has to actually be there.
func TestGHCommandAlwaysSetsTheBound(t *testing.T) {
	cmd := ghCommand(context.Background(), "/fake/gh", []string{"A=B"}, "api", "user")
	if cmd.WaitDelay != boundedexec.DefaultWaitDelay {
		t.Fatalf("WaitDelay = %v, want %v", cmd.WaitDelay, boundedexec.DefaultWaitDelay)
	}
	if len(cmd.Env) != 1 || cmd.Env[0] != "A=B" {
		t.Fatalf("Env = %v, want [A=B]", cmd.Env)
	}
	if got := cmd.Args[len(cmd.Args)-2:]; got[0] != "api" || got[1] != "user" {
		t.Fatalf("Args tail = %v, want [api user]", got)
	}
}

// TestGetPRForBranchSurvivesALingeringHelper covers the one call that does not go
// through runGH: parsePROutput needs the non-zero exit and stderr of "no pull
// requests found".
//
// The stub prints valid PR JSON, exits 0 and leaves a child holding stdout. The
// context never ends, so exec.ErrWaitDelay is all that could turn the result into
// an error.
func TestGetPRForBranchSurvivesALingeringHelper(t *testing.T) {
	t.Parallel()
	const body = `{"number":42,"title":"A real PR","state":"OPEN","reviewDecision":"","statusCheckRollup":[]}`
	ghPath := writeGHStub(t, "#!/bin/sh\nprintf '"+body+"'\nsleep 30 &\nexit 0\n")

	pr, err := assertPRLookup(t, func() (*PRInfo, error) {
		return GetPRForBranch(context.Background(), t.TempDir(), "main", ghPath, nil)
	})
	if err != nil {
		t.Fatalf("a clean exit with a lingering helper was reported as an error: %v", err)
	}
	if pr == nil {
		t.Fatal("GetPRForBranch() = nil; a PR that was found must not be reported as absent")
	}
	if pr.Number != 42 || pr.Title != "A real PR" {
		t.Fatalf("PR = %+v, want #42 \"A real PR\"", pr)
	}
}

// TestGetPRForBranchStillReadsTheNoPRExit is the counterpart: ignoring
// ErrWaitDelay must not also ignore the non-zero exit that means "no PR for this
// branch". Both stubs leave a child on the pipe, so each covers the two together.
func TestGetPRForBranchStillReadsTheNoPRExit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		script  string
		wantErr bool
	}{
		{
			name:   "no pull requests found is absence, not failure",
			script: "#!/bin/sh\necho 'no pull requests found for branch main' >&2\nsleep 30 &\nexit 1\n",
		},
		{
			name:   "a resolve failure is absence too",
			script: "#!/bin/sh\necho 'Could not resolve to a Repository' >&2\nsleep 30 &\nexit 1\n",
		},
		{
			name:    "any other non-zero exit is still an error",
			script:  "#!/bin/sh\necho 'gh: not authenticated' >&2\nsleep 30 &\nexit 1\n",
			wantErr: true,
		},
		{
			// A closed PR is not an error and not a PR to show.
			name:   "a non-open PR is reported as absent",
			script: "#!/bin/sh\nprintf '{\"number\":7,\"state\":\"MERGED\"}'\nsleep 30 &\nexit 0\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ghPath := writeGHStub(t, tc.script)
			pr, err := assertPRLookup(t, func() (*PRInfo, error) {
				return GetPRForBranch(context.Background(), t.TempDir(), "main", ghPath, nil)
			})
			switch {
			case tc.wantErr && err == nil:
				t.Fatalf("expected an error, got pr=%+v", pr)
			case !tc.wantErr && err != nil:
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.wantErr && pr != nil {
				t.Fatalf("PR = %+v, want nil for an absent or non-open PR", pr)
			}
		})
	}
}

// assertPRLookup runs a GetPRForBranch call against a stub that leaves a child
// on the pipe, failing rather than hanging if the bound does not hold.
func assertPRLookup(t *testing.T, call func() (*PRInfo, error)) (*PRInfo, error) {
	t.Helper()
	type outcome struct {
		pr  *PRInfo
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		pr, err := call()
		done <- outcome{pr: pr, err: err}
	}()
	select {
	case got := <-done:
		return got.pr, got.err
	case <-time.After(15 * time.Second):
		t.Fatal("GetPRForBranch did not return — the lingering child is not being bounded")
		return nil, nil
	}
}
