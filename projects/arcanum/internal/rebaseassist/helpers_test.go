package rebaseassist

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

const (
	topicBranch = "topic"
	mainBranch  = "main"
	conflicted  = "f.txt"
	remoteName  = "origin"

	verbCommit = "commit"
	verbRebase = "rebase"
	verbPush   = "push"
	verbSwitch = "switch"

	// patience bounds what a test waits for.
	patience = 30 * time.Second

	// resolveScript finishes the rebase as an agent is asked to.
	resolveScript = `printf 'resolved\n' > f.txt
git add f.txt
git rebase --continue
echo resolved the conflict
`
	// hangScript says that it started and then runs until it is stopped.
	hangScript = `: > "$AGENT_DIR/started"
sleep 60
`
)

// agentStandIn puts a claude of the test's own ahead on the PATH of a login
// shell, and returns the directory that the script sees as AGENT_DIR. The
// script gets the prompt as $2.
func agentStandIn(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agent is a POSIX sh script")
	}
	dir := t.TempDir()
	body := "#!/bin/sh\nprintf '%s' \"$2\" > \"$AGENT_DIR/prompt\"\n" + script
	writeFile(t, filepath.Join(dir, "claude"), body, 0o755)
	writeFile(t, filepath.Join(dir, ".bash_profile"), "export PATH=\""+dir+":$PATH\"\n", 0o644)
	t.Setenv("HOME", dir)
	t.Setenv("AGENT_DIR", dir)
	return dir
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func output(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	out, err := boundedexec.Command(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// keptRebase is a sync that left the rebase of topic onto main stopped, and the
// commit that topic was at.
func keptRebase(t *testing.T) (*git.KeptRebase, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin, mine := filepath.Join(root, "origin.git"), filepath.Join(root, "mine")
	gitfixture.Git(t, root, "init", "--quiet", "--bare", "--initial-branch="+mainBranch, origin)
	gitfixture.Git(t, root, "clone", "--quiet", origin, mine)
	gitfixture.Git(t, mine, "config", "user.name", "Tester")
	gitfixture.Git(t, mine, "config", "user.email", "tester@example.com")
	commitFile(t, mine, "base\n")
	gitfixture.Git(t, mine, verbPush, "--quiet", remoteName, mainBranch)
	gitfixture.Git(t, mine, "remote", "set-head", remoteName, mainBranch)

	gitfixture.Git(t, mine, verbSwitch, "--quiet", "--create", topicBranch)
	commitFile(t, mine, "mine\n")
	gitfixture.Git(t, mine, verbPush, "--quiet", "--set-upstream", remoteName, topicBranch)

	gitfixture.Git(t, mine, verbSwitch, "--quiet", mainBranch)
	commitFile(t, mine, "upstream\n")
	gitfixture.Git(t, mine, verbPush, "--quiet", remoteName, mainBranch)
	gitfixture.Git(t, mine, verbSwitch, "--quiet", topicBranch)
	before := output(t, mine, "rev-parse", "HEAD")

	result, err := git.SyncRepo(t.Context(), mine, git.KeepConflict())
	if err != nil || result.Kept == nil {
		t.Fatalf("SyncRepo() = %+v, %v, want a kept rebase", result, err)
	}
	return result.Kept, before
}

func commitFile(t *testing.T, repo, content string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, conflicted), content, 0o644)
	gitfixture.Git(t, repo, "add", conflicted)
	gitfixture.Git(t, repo, verbCommit, "--quiet", "--message", "write "+strings.TrimSpace(content))
}

// gitConflicts runs a git that is to stop on a conflict.
func gitConflicts(t *testing.T, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	out, err := boundedexec.Command(ctx, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "CONFLICT") {
		t.Fatalf("git %v = %v, want a conflict\n%s", args, err, out)
	}
}

// settlement is a call of Settle and what came of it.
type settlement struct {
	job    Job
	result *git.SyncResult
	err    error
}

// gitSettle accepts an ended job and rolls every other one back, as the server
// does.
func gitSettle(ch chan<- settlement) Settle {
	return func(ctx context.Context, job Job) bool {
		done := settlement{job: job}
		if job.Status == StatusEnded {
			done.result, done.err = job.Kept.Accept(ctx)
		}
		if job.Status != StatusEnded || done.err != nil {
			done.result, done.err = job.Kept.RollBack(ctx)
		}
		ch <- done
		return true
	}
}

// recorder is a Settle that only notes its calls, and says what it is told to.
type recorder struct {
	calls   chan Job
	settled bool
}

func newRecorder(settled bool) *recorder {
	return &recorder{calls: make(chan Job, 10), settled: settled}
}

func (r *recorder) settle(_ context.Context, job Job) bool {
	r.calls <- job
	return r.settled
}

// newResolver returns a Resolver in a directory of its own, stopped when the
// test ends.
func newResolver(t *testing.T, o Options) *Resolver {
	t.Helper()
	if o.Dir == "" {
		o.Dir = t.TempDir()
	}
	var mu sync.Mutex
	ended := false
	o.Logf = func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		if !ended {
			t.Logf(format, args...)
		}
	}
	r := New(o)
	r.waitDelay = time.Second
	t.Cleanup(func() {
		wait(t, r.Stop())
		mu.Lock()
		defer mu.Unlock()
		ended = true
	})
	return r
}

func wait[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(patience):
		t.Fatal("timed out")
		panic("unreachable")
	}
}

// waitFor returns once cond is true.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(patience); !cond(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// assertRolledBack requires that topic is checked out where it was, with no
// rebase under way.
func assertRolledBack(t *testing.T, repo, before string) {
	t.Helper()
	if branch := output(t, repo, "branch", "--show-current"); branch != topicBranch {
		t.Errorf("on %q, want %s", branch, topicBranch)
	}
	if head := output(t, repo, "rev-parse", "HEAD"); head != before {
		t.Errorf("HEAD = %s, want %s", head, before)
	}
}
