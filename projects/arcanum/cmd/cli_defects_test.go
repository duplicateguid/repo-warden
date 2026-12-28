package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

const defectBaseBranch = "main"

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=Test User", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// behindClone returns a clone that is one commit behind its origin. fetched
// says whether the clone already knows about that commit.
func behindClone(t *testing.T, fetched bool) string {
	t.Helper()
	origin := initLocalGitRepo(t)
	clone := filepath.Join(t.TempDir(), "clone")
	runTestGit(t, origin, "clone", origin, clone)
	runTestGit(t, origin, "commit", "--allow-empty", "-m", "second")
	if fetched {
		runTestGit(t, clone, "fetch")
	}
	return clone
}

func TestRefreshDryRunChangesNothing(t *testing.T) {
	tests := []struct {
		name        string
		fetched     bool
		dryRun      bool
		wantChanged bool
		wantOutput  string
	}{
		{name: "dry run does not fetch", dryRun: true, wantOutput: "already up to date"},
		{name: "dry run does not fast-forward", fetched: true, dryRun: true, wantOutput: "would fast-forward (1 behind)"},
		{name: "real run updates", wantChanged: true, wantOutput: "fast-forwarded (1 behind)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clone := behindClone(t, tc.fetched)
			writeTestConfig(t, &config.Config{Repos: []config.RepoEntry{{Path: clone}}})
			refs := func() string { return runTestGit(t, clone, "for-each-ref", "--format=%(refname) %(objectname)") }
			before := refs()

			out := captureStdout(t, func() {
				if err := runRefreshCommand(t.Context(), nil, tc.dryRun); err != nil {
					t.Fatalf("runRefreshCommand() error: %v", err)
				}
			})

			if changed := refs() != before; changed != tc.wantChanged {
				t.Fatalf("refs changed = %v, want %v", changed, tc.wantChanged)
			}
			if !strings.Contains(out, tc.wantOutput) {
				t.Fatalf("output = %q, want %q", out, tc.wantOutput)
			}
		})
	}
}

func TestCantripRunConfirmation(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		args    []string
		confirm bool
		wantRun bool
		wantErr bool
	}{
		{name: "yes answer runs", input: "y\n", confirm: true, wantRun: true},
		{name: "long yes answer runs", input: "YES\n", confirm: true, wantRun: true},
		{name: "no answer cancels", input: "n\n", confirm: true, wantErr: true},
		{name: "empty answer cancels", input: "\n", confirm: true, wantErr: true},
		{name: "closed stdin cancels", confirm: true, wantErr: true},
		{name: "yes flag skips the prompt", args: []string{"--yes"}, confirm: true, wantRun: true},
		{name: "unmarked cantrip does not prompt", wantRun: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := makeRepoDir(t, "confirm-repo")
			writeTestConfig(t, &config.Config{
				Repos:    []config.RepoEntry{{Path: repo}},
				Cantrips: map[string]config.Cantrip{"wipe": {Run: "touch ran", Scope: "all", Confirm: tc.confirm}},
			})
			cmd := newCantripRunCmd()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			cmd.SetIn(strings.NewReader(tc.input))
			cmd.SetArgs(append([]string{"wipe"}, tc.args...))

			err := cmd.Execute()

			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			_, statErr := os.Stat(filepath.Join(repo, "ran"))
			if ran := statErr == nil; ran != tc.wantRun {
				t.Fatalf("cantrip ran = %v, want %v (output %q)", ran, tc.wantRun, out.String())
			}
		})
	}
}

func TestTargetReposForCantripByRepoFlag(t *testing.T) {
	tracked := makeRepoDir(t, "tracked")
	untracked := makeRepoDir(t, "untracked")
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: tracked}}}

	tests := []struct {
		name    string
		repo    string
		want    string
		wantErr bool
	}{
		{name: "tracked name", repo: "tracked", want: tracked},
		{name: "tracked path", repo: tracked, want: tracked},
		{name: "untracked directory", repo: untracked, want: untracked},
		{name: "unknown name", repo: "nope", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := targetReposForCantrip(cfg, config.Cantrip{}, "demo", tc.repo)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %v, want error", got)
				}
				return
			}
			if err != nil || len(got) != 1 || got[0] != tc.want {
				t.Fatalf("got %v, %v; want [%s]", got, err, tc.want)
			}
		})
	}
}

func TestScanMarksOnlyNewRepos(t *testing.T) {
	tests := []struct {
		name    string
		tracked []string
		wantNew []string
	}{
		{name: "one new among tracked", tracked: []string{"alpha"}, wantNew: []string{"beta"}},
		{name: "all new", wantNew: []string{"alpha", "beta"}},
		{name: "none new", tracked: []string{"alpha", "beta"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"alpha", "beta"} {
				runTestGit(t, root, "init", "-b", defectBaseBranch, filepath.Join(root, name))
			}
			cfg := &config.Config{}
			for _, name := range tc.tracked {
				cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: filepath.Join(root, name)})
			}
			writeTestConfig(t, cfg)

			cmd := scanCmd()
			cmd.SetArgs([]string{root})
			out := captureStdout(t, func() {
				if err := cmd.Execute(); err != nil {
					t.Fatalf("scan error: %v", err)
				}
			})

			var marked []string
			for _, line := range strings.Split(out, "\n") {
				for _, name := range []string{"alpha", "beta"} {
					if strings.Contains(line, filepath.Join(root, name)) && strings.Contains(line, "NEW") {
						marked = append(marked, name)
					}
				}
			}
			if strings.Join(marked, ",") != strings.Join(tc.wantNew, ",") {
				t.Fatalf("NEW on %v, want %v\n%s", marked, tc.wantNew, out)
			}
		})
	}
}

func TestDryRunSyncPreviewByBranch(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		want   string
	}{
		{name: "default branch", branch: defectBaseBranch, want: "would fast-forward main"},
		{name: "task branch", branch: "feat/x", want: "would rebase onto origin/main & push"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clone := behindClone(t, false)
			if tc.branch != defectBaseBranch {
				runTestGit(t, clone, "checkout", "-b", tc.branch)
				runTestGit(t, clone, "push", "-u", "origin", tc.branch)
			}

			out := captureStdout(t, func() {
				if err := dryRunSync(t.Context(), clone, "clone"); err != nil {
					t.Fatalf("dryRunSync() error: %v", err)
				}
			})

			if !strings.Contains(out, tc.want) {
				t.Fatalf("output = %q, want %q", out, tc.want)
			}
		})
	}
}
