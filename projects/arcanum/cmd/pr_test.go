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
