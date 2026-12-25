package cmd

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/github"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		_, _ = io.Copy(&b, r)
		done <- b.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = old
	return <-done
}

func TestFormatPRState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state string
		want  string
	}{
		{name: "open", state: "OPEN", want: "Open"},
		{name: "merged", state: "MERGED", want: "Merged"},
		{name: "closed", state: "CLOSED", want: "Closed"},
		{name: "unknown", state: "DRAFT", want: "DRAFT"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := formatPRState(tc.state); !strings.Contains(got, tc.want) {
				t.Fatalf("formatPRState() = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestFormatReviewDecision(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		decision string
		want     string
	}{
		{name: "approved", decision: "APPROVED", want: "Approved"},
		{name: "changes requested", decision: "CHANGES_REQUESTED", want: "Changes Requested"},
		{name: "review required", decision: "REVIEW_REQUIRED", want: "Review Required"},
		{name: "unknown", decision: "COMMENTED", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := formatReviewDecision(tc.decision)
			if tc.want == "" && got != "" {
				t.Fatalf("formatReviewDecision() = %q, want empty", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("formatReviewDecision() = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestFormatCheckStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status string
		want   string
	}{
		{name: "pass", status: "pass", want: "CI ✓"},
		{name: "fail", status: "fail", want: "CI ✗"},
		{name: "pending", status: "pending", want: "CI ⏳"},
		{name: "unknown", status: "skipped", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := formatCheckStatus(tc.status)
			if tc.want == "" && got != "" {
				t.Fatalf("formatCheckStatus() = %q, want empty", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("formatCheckStatus() = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		value  string
		maxLen int
		want   string
	}{
		{name: "shorter than limit", value: "short", maxLen: 10, want: "short"},
		{name: "same as limit", value: "exact", maxLen: 5, want: "exact"},
		{name: "longer than limit", value: "very long title", maxLen: 10, want: "very long…"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := truncate(tc.value, tc.maxLen); got != tc.want {
				t.Fatalf("truncate() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPrintPR(t *testing.T) {
	tests := []struct {
		name string
		pr   *github.PRInfo
		want []string
		skip []string
	}{
		{
			name: "open approved passing",
			pr: &github.PRInfo{
				Number:         202,
				Title:          "Add coverage for pull request command helpers",
				State:          "OPEN",
				ReviewDecision: "APPROVED",
				CheckStatus:    "pass",
			},
			want: []string{"arcanum", "#202", "Open", "Approved", "CI ✓", "Add coverage"},
		},
		{
			name: "merged failing long title",
			pr: &github.PRInfo{
				Number:      203,
				Title:       "This pull request title is intentionally long enough to be truncated in output",
				State:       "MERGED",
				CheckStatus: "fail",
			},
			want: []string{"#203", "Merged", "CI ✗", "This pull request title is intentionally long eno…"},
			skip: []string{"Approved", "Review Required", "Changes Requested"},
		},
		{
			name: "closed pending",
			pr: &github.PRInfo{
				Number:         204,
				Title:          "Closed pending checks",
				State:          "CLOSED",
				ReviewDecision: "REVIEW_REQUIRED",
				CheckStatus:    "pending",
			},
			want: []string{"#204", "Closed", "Review Required", "CI ⏳"},
		},
		{
			name: "unknown without ci",
			pr: &github.PRInfo{
				Number: 205,
				Title:  "Draft without review or checks",
				State:  "DRAFT",
			},
			want: []string{"#205", "DRAFT", "Draft without review or checks"},
			skip: []string{"CI ", "Approved", "Review Required", "Changes Requested"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printPR("arcanum", tc.pr)
			})
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("printPR() output missing %q in %q", want, out)
				}
			}
			for _, skip := range tc.skip {
				if strings.Contains(out, skip) {
					t.Fatalf("printPR() output contains %q in %q", skip, out)
				}
			}
		})
	}
}

func TestShowRepoPRGitHubBranches(t *testing.T) {
	repoPath := initGitHubRepo(t)
	tests := []struct {
		name    string
		ghPath  string
		want    []string
		wantErr string
	}{
		{
			name:   "prints pr",
			ghPath: fakeGH(t, `{"number":301,"title":"GitHub PR branch","state":"OPEN","reviewDecision":"","statusCheckRollup":[]}`+"\n", "", 0),
			want:   []string{"github-repo", "#301", "Open", "GitHub PR branch"},
		},
		{
			name:   "prints no pr",
			ghPath: fakeGH(t, "", "no pull requests found\n", 1),
			want:   []string{"github-repo", "No PR for branch main"},
		},
		{
			name:    "returns gh error",
			ghPath:  fakeGH(t, "", "api unavailable\n", 1),
			wantErr: "getting PR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			out := captureStdout(t, func() {
				err = showRepoPR(context.Background(), repoPath, "github-repo", tc.ghPath)
			})
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("showRepoPR() error = nil, want error")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("showRepoPR() error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("showRepoPR() error = %v", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("showRepoPR() output missing %q in %q", want, out)
				}
			}
		})
	}
}

func TestPrintRepoPRGitHubBranches(t *testing.T) {
	repoPath := initGitHubRepo(t)
	tests := []struct {
		name      string
		ghPath    string
		all       bool
		want      []string
		wantEmpty bool
		wantFound bool
	}{
		{
			name: "prints pr",
			ghPath: fakeGH(t, `{"number":401,"title":"Printed GitHub PR","state":"OPEN","reviewDecision":"CHANGES_REQUESTED","statusCheckRollup":[`+
				`{"status":"COMPLETED","conclusion":"FAILURE"}]}`+"\n", "", 0),
			all:       true,
			want:      []string{"#401", "Printed GitHub PR", "Changes Requested", "CI ✗"},
			wantFound: true,
		},
		{
			name:      "hides no pr when all false",
			ghPath:    fakeGH(t, "", "no pull requests found\n", 1),
			all:       false,
			wantEmpty: true,
		},
		{
			name:   "shows no pr when all true",
			ghPath: fakeGH(t, "", "no pull requests found\n", 1),
			all:    true,
			want:   []string{"No PR"},
		},
		{
			name:   "prints gh error",
			ghPath: fakeGH(t, "", "rate limited\n", 1),
			all:    true,
			want:   []string{"error:", "rate limited"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var found bool
			out := captureStdout(t, func() {
				found = printRepoPR(context.Background(), repoPath, tc.ghPath, tc.all)
			})
			if found != tc.wantFound {
				t.Fatalf("printRepoPR() = %v, want %v", found, tc.wantFound)
			}
			if tc.wantEmpty && out != "" {
				t.Fatalf("printRepoPR() output = %q, want empty", out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("printRepoPR() output missing %q in %q", want, out)
				}
			}
		})
	}
}

func TestShowRepoPRErrorPath(t *testing.T) {
	if showRepoPR(context.Background(), t.TempDir(), "missing", "gh") == nil {
		t.Fatal("showRepoPR() error = nil, want repo-info error")
	}
}

func TestPrintAllRepoPRsEdges(t *testing.T) {
	githubRepo := initGitHubRepo(t)
	localRepo := initLocalGitRepo(t)

	tests := []struct {
		name string
		cfg  *config.Config
		gh   string
		all  bool
		want []string
		skip []string
	}{
		{
			name: "no repos",
			cfg:  &config.Config{},
			gh:   "gh",
			want: []string{"No open pull requests found"},
		},
		{
			name: "multiple repos with pr and status",
			cfg: &config.Config{Repos: []config.RepoEntry{
				{Path: githubRepo},
				{Path: localRepo},
			}},
			gh:   fakeGH(t, `{"number":501,"title":"All repos PR","state":"OPEN","reviewDecision":"","statusCheckRollup":[{"status":"QUEUED","conclusion":""}]}`+"\n", "", 0),
			all:  true,
			want: []string{"#501", "All repos PR", "not a GitHub repo"},
			skip: []string{"No open pull requests found"},
		},
		{
			name: "error pr still no found message",
			cfg:  &config.Config{Repos: []config.RepoEntry{{Path: githubRepo}}},
			gh:   fakeGH(t, "", "bad credentials\n", 1),
			want: []string{"error:", "bad credentials", "No open pull requests found"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printAllRepoPRs(context.Background(), tc.cfg, tc.gh, tc.all)
			})
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("printAllRepoPRs() output missing %q in %q", want, out)
				}
			}
			for _, skip := range tc.skip {
				if strings.Contains(out, skip) {
					t.Fatalf("printAllRepoPRs() output contains %q in %q", skip, out)
				}
			}
		})
	}
}

func TestPrintRepoPRWithCheckStatuses(t *testing.T) {
	repoPath := initGitHubRepo(t)
	tests := []struct {
		name   string
		checks string
		want   string
	}{
		{name: "pass", checks: `[{"status":"COMPLETED","conclusion":"SUCCESS"}]`, want: "CI ✓"},
		{name: "fail", checks: `[{"status":"COMPLETED","conclusion":"FAILURE"}]`, want: "CI ✗"},
		{name: "pending", checks: `[{"status":"IN_PROGRESS","conclusion":""}]`, want: "CI ⏳"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gh := fakeGH(t, `{"number":601,"title":"`+tc.name+` checks","state":"OPEN","reviewDecision":"","statusCheckRollup":`+tc.checks+`}`+"\n", "", 0)
			var got bool
			out := captureStdout(t, func() {
				got = printRepoPR(context.Background(), repoPath, gh, true)
			})
			if !got {
				t.Fatal("printRepoPR() = false, want true")
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("printRepoPR() output = %q, want substring %q", out, tc.want)
			}
		})
	}
}

func TestPrintRepoPRStatus(t *testing.T) {
	tests := []struct {
		name string
		show bool
		want string
	}{
		{name: "hidden", show: false, want: ""},
		{name: "shown", show: true, want: "No PR"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printRepoPRStatus(tc.show, "arcanum", "No PR", func(values ...string) string {
					return strings.Join(values, "")
				})
			})
			if tc.want == "" && out != "" {
				t.Fatalf("printRepoPRStatus() = %q, want empty", out)
			}
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Fatalf("printRepoPRStatus() = %q, want substring %q", out, tc.want)
			}
		})
	}
}

func TestPrintNoRepos(t *testing.T) {
	out := captureStdout(t, printNoRepos)
	for _, want := range []string{"No tracked repositories", "scan"} {
		if !strings.Contains(out, want) {
			t.Fatalf("printNoRepos() output missing %q in %q", want, out)
		}
	}
}

func TestRepoPRGitPaths(t *testing.T) {
	repoPath := initLocalGitRepo(t)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}

	tests := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{
			name: "show repo pr for non github repo",
			run: func() (string, error) {
				var err error
				out := captureStdout(t, func() {
					err = showRepoPR(context.Background(), repoPath, "local-repo", "gh")
				})
				return out, err
			},
			want: "not a GitHub repo",
		},
		{
			name: "show named repo pr for non github repo",
			run: func() (string, error) {
				var err error
				out := captureStdout(t, func() {
					err = showNamedRepoPR(context.Background(), cfg, filepath.Base(repoPath), "gh")
				})
				return out, err
			},
			want: "not a GitHub repo",
		},
		{
			name: "print repo pr for non github repo",
			run: func() (string, error) {
				var got bool
				out := captureStdout(t, func() {
					got = printRepoPR(context.Background(), repoPath, "gh", true)
				})
				if got {
					t.Fatal("printRepoPR() = true, want false for non-GitHub repo without PR")
				}
				return out, nil
			},
			want: "not a GitHub repo",
		},
		{
			name: "print all repo prs without matches",
			run: func() (string, error) {
				out := captureStdout(t, func() {
					printAllRepoPRs(context.Background(), cfg, "gh", false)
				})
				return out, nil
			},
			want: "No open pull requests found",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.run()
			if err != nil {
				t.Fatalf("%s returned error: %v", tc.name, err)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("%s output = %q, want substring %q", tc.name, out, tc.want)
			}
		})
	}
}

func TestRepoPRErrorPaths(t *testing.T) {
	missingPath := t.TempDir()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: missingPath}}}

	var got bool
	if out := captureStdout(t, func() {
		got = printRepoPR(context.Background(), missingPath, "gh", true)
	}); out != "" {
		t.Fatalf("printRepoPR() output = %q, want empty for repo-info error", out)
	}
	if got {
		t.Fatal("printRepoPR() = true, want false for non-git directory")
	}

	if showNamedRepoPR(context.Background(), cfg, "missing", "gh") == nil {
		t.Fatal("showNamedRepoPR() error = nil, want repository-not-tracked error")
	}
}

func initLocalGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main", dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git init: %v: %s", err, string(out))
	}
	readmePath := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readmePath, []byte("# test repo\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	cmd = exec.Command("git", "-C", dir, "add", "README.md")
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git add: %v: %s", err, string(out))
	}
	cmd = exec.Command("git", "-C", dir, "-c", "user.name=Test User", "-c", "user.email=test@example.com", "commit", "-m", "initial")
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git commit: %v: %s", err, string(out))
	}
	return dir
}

func initGitHubRepo(t *testing.T) string {
	t.Helper()
	dir := initLocalGitRepo(t)
	cmd := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/example/repo.git")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git remote add: %v: %s", err, string(out))
	}
	return dir
}

func fakeGH(t *testing.T, stdout, stderr string, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	content := "#!/bin/sh\n" +
		"cat <<'STDOUT'\n" + stdout + "STDOUT\n" +
		"cat >&2 <<'STDERR'\n" + stderr + "STDERR\n" +
		"exit " + strconv.Itoa(exitCode) + "\n"
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write fake gh: %v", err)
	}
	return path
}

// The CLI's own bound on `gh pr view`.
//
// These two production call sites passed context.Background(), so the only thing
// between `arc pr` and a `gh` wedged on a black-holed connection was the user's
// patience. internal/github sets a WaitDelay on every invocation, but that timer
// starts when the context is done *or* when Wait observes the child exited — it
// covers a `gh` that finishes and orphans its pipes, and covers nothing about a
// `gh` that never finishes at all. Only a caller deadline produces the
// cancellation that starts it.
//
// The stubs below are the two shapes that matter, and they are different bugs:
// one process that blocks forever in the foreground, and one that exits cleanly
// while a background child keeps the inherited stdout open. A context-only fix
// handles the first and hangs on the second, which is why both are here.

// wedgedGH writes a `gh` stub matching one of those two shapes. It goes through
// os.WriteFile like the package's other stub helper rather than importing
// internal/github's warm-up harness, which is unexported to that package.
func wedgedGH(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the gh stubs are POSIX shell scripts")
	}
	path := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write wedged gh: %v", err)
	}
	return path
}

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
			// Blocks in the foreground, so there is a live child for the
			// deadline to kill. Remove the deadline — pass context.Background()
			// as these call sites used to — and this one hangs instead.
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

	for _, stub := range stubs {
		for _, tc := range calls {
			t.Run(stub.name+"/"+tc.name, func(t *testing.T) {
				ghPath := wedgedGH(t, stub.script)
				ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
				t.Cleanup(cancel)

				start := time.Now()
				assertPRCallReturns(t, func() { _ = captureStdout(t, func() { tc.call(ctx, ghPath) }) })
				if elapsed := time.Since(start); elapsed > 10*time.Second {
					t.Fatalf("returned only after %s; the deadline did not interrupt it", elapsed)
				}
			})
		}
	}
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

// TestPRCommandRunEThreadsTheCommandContext covers the path the production
// binary actually takes, which the unit tests above bypass by calling the
// helpers directly.
//
// The gap this closes is the one that let `Execute` hand a
// `context.Background()` to every command for as long as it did: `prCmd`'s
// `RunE` is the only place `cmd.Context()` is read, and nothing exercised it. A
// cancelled context must reach `gh` and come back, not be quietly discarded at
// the command boundary.
func TestPRCommandRunEThreadsTheCommandContext(t *testing.T) {
	repo := initGitHubRepo(t)
	writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	// A stub that never exits, so the only way this call returns is the
	// cancelled context reaching it.
	gh := wedgedGH(t, "#!/bin/sh\nsleep 60\n")
	t.Setenv("PATH", filepath.Dir(gh)+string(os.PathListSeparator)+os.Getenv("PATH"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already dead: the RunE must observe it, not replace it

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

	if runErr != nil {
		t.Fatalf("ExecuteContext() error = %v; the command should report the failure per repo, not abort",
			runErr)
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
// context that can actually be cancelled.
//
// It asserts the property rather than delivering a signal, because raising
// SIGINT inside `go test` would take the test binary down with it. What can be
// checked without that is the thing that was wrong: that the context reaching a
// command is not `context.Background()`, which has no Done channel at all.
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

// TestReleaseSignalsOnCancelRestoresDefaultHandling pins the second half of
// Execute's signal handling.
//
// `signal.NotifyContext` keeps SIGINT trapped until `stop` is called, and while
// it is trapped the process does not die on it. A `defer stop()` alone releases
// the trap only once the command has returned — so during the seconds a command
// spends winding down after the first Ctrl-C, a second Ctrl-C is swallowed
// exactly as the first was, and an operator pressing it again (which is what
// someone does when the first press appears not to have worked) finds the
// process unkillable.
//
// The property is asserted through the wiring rather than by sending a signal,
// because sending the second one would terminate the test binary — the very
// behaviour being verified.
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
