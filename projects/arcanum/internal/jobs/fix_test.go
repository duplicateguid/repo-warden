//go:build linux

package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
)

const (
	fixPRURL = "https://github.com/o/r/pull/7"
	// works is an agent that changes a file of its worktree and says which job it is.
	works = `echo "agent of $ARCANUM_JOB_ID"; echo fixed >dep.txt`
)

func fixRequestFor(branch string) security.FixRequest {
	return security.FixRequest{Mode: security.FixStart, Branch: branch, CVEs: []security.Vulnerability{
		{CVE: "CVE-2024-0001", Severity: security.SeverityHigh, Package: "dep", Installed: "1.0.0", FixedIn: "1.0.1"},
	}}
}

// fixWorld is a repository with a remote, on a machine whose agent, gh and scan are
// stand-ins. Everything else of a fix, its git commands above all, is real.
type fixWorld struct {
	repo, remote string
	// calls has the command lines of the agent and of gh.
	calls string
	store *security.Store
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newFixWorld has the agent run the script agent, and gh the script gh after it
// was asked for a pull request.
func newFixWorld(t *testing.T, agent, gh string) *fixWorld {
	t.Helper()
	dir := t.TempDir()
	w := &fixWorld{
		repo: filepath.Join(dir, "repo"), remote: filepath.Join(dir, "remote.git"), calls: filepath.Join(dir, "calls"),
		store: security.NewStoreWithDir(t.TempDir()),
	}
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "t")
		t.Setenv("GIT_"+role+"_EMAIL", "t@example.com")
	}
	gitOut(t, dir, "init", "-q", "--bare", "-b", "main", w.remote)
	gitOut(t, dir, "init", "-q", "-b", "main", w.repo)
	if err := os.WriteFile(filepath.Join(w.repo, "dep.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOut(t, w.repo, "add", "-A")
	gitOut(t, w.repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
	gitOut(t, w.repo, "config", "commit.gpgsign", "false")
	gitOut(t, w.repo, "remote", "add", "origin", w.remote)
	gitOut(t, w.repo, "push", "-q", "origin", "main")
	// The user is in the middle of something.
	if err := os.WriteFile(filepath.Join(w.repo, "mine.txt"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	script := `#!/bin/sh
cmd="$3"
case "$cmd" in
"claude "*|"copilot "*) echo "$cmd" >>"` + w.calls + `"
` + agent + `
;;
"gh pr create"*) echo "$cmd" >>"` + w.calls + `"
` + gh + `
;;
"gh "*|*"gol "*) ;;
*) exec sh -c "$cmd" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "bash"), []byte(script), 0o700); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return w
}

func (w *fixWorld) use(r *Runner) {
	r.UseFixer(func() *security.Fixer {
		return security.NewFixer(security.NewScanner(w.store, nil), w.store, nil)
	})
}

// users is what the user has: the checkout with its branch and changes, the
// branches, and those of the remote. Only the branch of the fix itself is left out.
func (w *fixWorld) users(t *testing.T) string {
	t.Helper()
	var seen []string
	for _, line := range strings.Split(strings.Join([]string{
		gitOut(t, w.repo, "symbolic-ref", "HEAD"),
		gitOut(t, w.repo, "status", "--porcelain"),
		gitOut(t, w.repo, "show-ref", "--heads"),
		gitOut(t, w.repo, "stash", "list"),
		gitOut(t, w.remote, "show-ref"),
	}, "\n"), "\n") {
		if !strings.Contains(line, "security/fix-") {
			seen = append(seen, line)
		}
	}
	return strings.Join(seen, "\n")
}

// remoteFixes are the branches of fixes that the remote has.
func (w *fixWorld) remoteFixes(t *testing.T) int {
	t.Helper()
	return strings.Count(gitOut(t, w.remote, "show-ref"), "security/fix-")
}

func (w *fixWorld) state(t *testing.T) *security.FixJobState {
	t.Helper()
	state, err := w.store.GetFixState(git.PathToID(w.repo))
	if err != nil || state == nil {
		t.Fatalf("saved fix = %v, %v", state, err)
	}
	return state
}

func fixRecord(t *testing.T, store *Store, repo string, request security.FixRequest) string {
	t.Helper()
	input, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return mustCreate(t, store, Record{Job: Job{Kind: KindFix, RepoID: git.PathToID(repo)}, RepoPath: repo, Input: input}).ID
}

func TestJ8_AFixWorksInItsOwnWorktreeAndOpensADraft(t *testing.T) {
	w := newFixWorld(t, works+`; pwd >"$HOME/where"; git symbolic-ref HEAD >"$HOME/branch"`, "echo "+fixPRURL)
	home := t.TempDir()
	t.Setenv("HOME", home)
	before := w.users(t)
	r := newRunner(t, w.repo)
	w.use(r.Runner)
	id := fixRecord(t, r.store, w.repo, fixRequestFor("main"))
	if err := r.Run(t.Context(), id); err != nil {
		t.Fatalf("Run() = %v\n%s", err, r.out)
	}

	rec := wantState(t, r.store, id, StateDone)
	if rec.Fix == nil || rec.Fix.PRURL != fixPRURL || rec.Fix.Step != len(rec.Steps) || len(rec.Steps) != 6 {
		t.Errorf("fix = %+v with %d steps", rec.Fix, len(rec.Steps))
	}
	for _, step := range rec.Steps {
		if step.State != StateDone {
			t.Errorf("step %q is %s", step.Name, step.State)
		}
	}
	if len(rec.Groups) == 0 || !strings.Contains(r.out.String(), "agent of "+id) {
		t.Errorf("groups = %v, output = %q: what it started cannot be told", rec.Groups, r.out)
	}
	if after := w.users(t); after != before {
		t.Errorf("the user's checkout or branches changed from\n%s\nto\n%s", before, after)
	}
	where, _ := os.ReadFile(filepath.Join(home, "where"))
	branch, _ := os.ReadFile(filepath.Join(home, "branch"))
	worktree := strings.TrimSpace(string(where))
	if worktree == "" || worktree == w.repo || !strings.Contains(string(branch), "security/fix-") {
		t.Errorf("the agent ran in %q on %q", worktree, branch)
	}
	if _, err := os.Stat(worktree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the worktree of a fix that is done is left: %v", err)
	}
	if w.remoteFixes(t) != 1 {
		t.Error("the branch of the fix was not pushed")
	}

	calls, err := os.ReadFile(w.calls)
	if err != nil {
		t.Fatal(err)
	}
	agent, pr, _ := strings.Cut(strings.TrimSpace(string(calls)), "\n")
	// Written out: a wider permission has to be put here on purpose.
	if agent != `claude -p "$1" --dangerously-skip-permissions` {
		t.Errorf("agent = %q", agent)
	}
	if !strings.Contains(pr, " --draft") || !strings.Contains(pr, "--base main ") {
		t.Errorf("gh = %q, want a draft for main", pr)
	}
	if state := w.state(t); state.JobID != id || state.Status != security.FixDone {
		t.Errorf("saved fix = %+v", state)
	}
}

// Whatever step fails, what the user has stays as it was. The worktree is kept for
// Resume, and is not locked.
func TestJ8_AFixThatFailsLeavesNothingChanged(t *testing.T) {
	for name, tt := range map[string]struct {
		agent, gh string
		hook      string
		step      int
		pushed    int
	}{
		"the agent":        {agent: works + "; exit 1", step: 3},
		"the push":         {agent: works, hook: "#!/bin/sh\nexit 1\n", step: 4},
		"the pull request": {agent: works, gh: "exit 1", step: 6, pushed: 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := newFixWorld(t, tt.agent, tt.gh)
			if tt.hook != "" {
				hook := filepath.Join(w.remote, "hooks", "pre-receive")
				if err := os.MkdirAll(filepath.Dir(hook), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(hook, []byte(tt.hook), 0o700); err != nil { //nolint:gosec // it has to be executable
					t.Fatal(err)
				}
			}
			before := w.users(t)
			r := newRunner(t, w.repo)
			w.use(r.Runner)
			id := fixRecord(t, r.store, w.repo, fixRequestFor("main"))
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			rec := wantState(t, r.store, id, StateFailed)
			if rec.Fix == nil || rec.Fix.Step != tt.step || rec.Fix.PRURL != "" || rec.Steps[len(rec.Steps)-1].State != StateFailed {
				t.Errorf("fix = %+v, steps %+v; want it to fail at step %d", rec.Fix, rec.Steps, tt.step)
			}
			if after := w.users(t); after != before {
				t.Errorf("the user's checkout or branches changed from\n%s\nto\n%s", before, after)
			}
			if got := w.remoteFixes(t); got != tt.pushed {
				t.Errorf("%d branches were pushed, want %d", got, tt.pushed)
			}
			state := w.state(t)
			if state.Status != security.FixFailed || state.Step != tt.step || state.Error == "" {
				t.Errorf("saved fix = %+v", state)
			}
			if strings.Count(r.out.String(), state.Error) != 1 {
				t.Errorf("output = %q, want the reason once", r.out)
			}
			if kept, err := os.ReadFile(filepath.Join(state.WorktreePath, "dep.txt")); err != nil || string(kept) != "fixed\n" {
				t.Errorf("the agent's work = %q, %v; want it kept for Resume", kept, err)
			}
			if strings.Contains(gitOut(t, w.repo, "worktree", "list", "--porcelain"), "\nlocked") {
				t.Error("the worktree is still locked")
			}
		})
	}
}

func TestFixThatChangesNothingIsDone(t *testing.T) {
	w := newFixWorld(t, "echo nothing to do", "echo "+fixPRURL)
	before := w.users(t)
	r := newRunner(t, w.repo)
	w.use(r.Runner)
	id := fixRecord(t, r.store, w.repo, fixRequestFor("main"))
	if err := r.Run(t.Context(), id); err != nil {
		t.Fatalf("Run() = %v\n%s", err, r.out)
	}
	rec := wantState(t, r.store, id, StateDone)
	if rec.Fix == nil || rec.Fix.PRURL != "" || len(rec.Steps) != 4 || rec.Steps[3].State != StateDone {
		t.Errorf("fix = %+v, steps %+v", rec.Fix, rec.Steps)
	}
	if after := w.users(t); after != before || w.remoteFixes(t) != 0 {
		t.Errorf("changed from\n%s\nto\n%s", before, after)
	}
	if !strings.Contains(r.out.String(), "nothing was changed") {
		t.Errorf("output = %q, want it to say so", r.out)
	}
}

// A fix that is stopped says why, in its own record as in that of the job, and can
// be resumed by another job.
func TestFixThatIsStoppedAndResumed(t *testing.T) {
	for name, tt := range map[string]struct {
		asked bool
		want  State
		cause error
	}{
		"as asked":            {true, StateCancelled, security.ErrFixCancelled},
		"without being asked": {false, StateInterrupted, security.ErrFixInterrupted},
	} {
		t.Run(name, func(t *testing.T) {
			// The first run hangs, and the next finds that it need not.
			w := newFixWorld(t, works+`; if [ ! -f "$FIX_PID" ]; then echo $$ >"$FIX_PID"; sleep 60; fi`, "echo "+fixPRURL)
			pidFile := filepath.Join(t.TempDir(), "pid")
			t.Setenv("FIX_PID", pidFile)
			before := w.users(t)
			r := newRunner(t, w.repo)
			w.use(r.Runner)
			id := fixRecord(t, r.store, w.repo, fixRequestFor("main"))
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			ended := make(chan error, 1)
			go func() { ended <- r.Run(ctx, id) }()
			stat, _ := realProcesses.stat(pidIn(t, pidFile))
			if tt.asked {
				askToCancel(t, r.store, id)
			}
			stop()
			if err := <-ended; err == nil {
				t.Error("Run() succeeded")
			}
			wantState(t, r.store, id, tt.want)
			if state := w.state(t); state.Status != security.FixFailed || state.Error != tt.cause.Error() {
				t.Errorf("saved fix = %s, %q; want %q", state.Status, state.Error, tt.cause)
			}
			if left := realProcesses.members(stat.group); len(left) > 0 {
				t.Errorf("the agent is left: %v", left)
			}
			if after := w.users(t); after != before || w.remoteFixes(t) != 0 {
				t.Errorf("changed from\n%s\nto\n%s", before, after)
			}

			request := fixRequestFor("main")
			request.Mode = security.FixResume
			next := &runnerOf{out: &bytes.Buffer{}}
			next.Runner = NewRunner(r.store, r.tracked, func(context.Context, string) {}, next.out)
			w.use(next.Runner)
			resumed := fixRecord(t, r.store, w.repo, request)
			if err := next.Run(t.Context(), resumed); err != nil {
				t.Fatalf("Run() = %v\n%s", err, next.out)
			}
			rec := wantState(t, r.store, resumed, StateDone)
			if rec.Fix == nil || rec.Fix.PRURL != fixPRURL || len(rec.Steps) != 4 {
				t.Errorf("fix = %+v with %d steps, want it to go on at step 3", rec.Fix, len(rec.Steps))
			}
		})
	}
}

func TestJ3_FixesAreCheckedWhenMadeAndWhenRun(t *testing.T) {
	repo := t.TempDir()
	for name, tt := range map[string]struct {
		input any
		repo  string
	}{
		"no branch":                   {security.FixRequest{Mode: security.FixStart}, repo},
		"no such mode":                {security.FixRequest{Mode: "other", Branch: "main"}, repo},
		"input that is not one":       {7, repo},
		"no repository":               {fixRequestFor("main"), ""},
		"a repository that is not in": {fixRequestFor("main"), os.TempDir()},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t, repo)
			if _, err := m.Start(t.Context(), Spec{Kind: KindFix, RepoPath: tt.repo, Input: tt.input}); err == nil {
				t.Error("Start() succeeded")
			}
			queue.wantCalls(t)

			r := newRunner(t, repo)
			r.UseFixer(func() *security.Fixer {
				t.Error("the fixer was made")
				store := security.NewStoreWithDir(t.TempDir())
				return security.NewFixer(security.NewScanner(store, nil), store, nil)
			})
			input, err := json.Marshal(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			rec := Record{Job: Job{Kind: KindFix}, RepoPath: tt.repo, Input: input}
			if tt.repo != "" {
				rec.RepoID = git.PathToID(tt.repo)
			}
			id := mustCreate(t, r.store, rec).ID
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			wantState(t, r.store, id, StateFailed)
		})
	}
}

func TestFixWithoutAFixer(t *testing.T) {
	repo := t.TempDir()
	r := newRunner(t, repo)
	id := fixRecord(t, r.store, repo, fixRequestFor("main"))
	if err := r.Run(t.Context(), id); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("Run() = %v, want ErrNotAllowed", err)
	}
	wantState(t, r.store, id, StateFailed)
}

// One fix in a repository: they would share the worktree.
func TestFixLimitOfARepository(t *testing.T) {
	repo := t.TempDir()
	m, _ := newManager(t, repo)
	spec := Spec{Kind: KindFix, RepoPath: repo, Input: fixRequestFor("main")}
	if _, err := m.Start(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(t.Context(), spec); !errors.Is(err, ErrTooMany) {
		t.Errorf("Start() = %v, want ErrTooMany", err)
	}
}

// The locks are the daemon's, and would be gone with it: see ADR 035.
func TestJ9_JobsTakeNoRepositoryLock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || !slices.Contains(files, "runner.go") {
		t.Fatalf("the files of this package = %v, %v", files, err)
	}
	more, err := filepath.Glob("../../cmd/job*.go")
	if err != nil || len(more) == 0 {
		t.Fatalf("cmd/job*.go = %v, %v", more, err)
	}
	for _, file := range slices.Concat(files, more) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "internal/repolock") {
			t.Errorf("%s uses the repository locks", file)
		}
	}
}
