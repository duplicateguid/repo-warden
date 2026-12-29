package security

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/boundedexec/execguard"
)

const (
	// boundBudget is well above what stopping a command takes and well below
	// the minute the stand-ins sleep, so a call that takes longer hangs.
	boundBudget  = 20 * time.Second
	shortTimeout = 300 * time.Millisecond

	// hang keeps a script going and leaves the output with a child, as a build
	// or an agent's tool can. The child of hangDeaf ignores a request to stop.
	hang     = `sleep 60 & echo $! > "$HANG_PID"; wait`
	hangDeaf = `(trap '' TERM; exec sleep 60) & echo $! > "$HANG_PID"; wait`
	// oneFinding is a scan report as grype prints it.
	oneFinding = `printf 'NAME INSTALLED FIXED-IN TYPE VULNERABILITY SEVERITY\nopenssl 1.0.0 1.0.1 deb CVE-2024-0001 High\n'`

	hungRepo = "hung-repo"
	nextRepo = "next-repo"
)

func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, nil)
}

// within fails instead of hanging when call is not bounded.
func within[T any](t *testing.T, call func() T) T {
	t.Helper()
	done := make(chan T, 1)
	go func() { done <- call() }()
	select {
	case got := <-done:
		return got
	case <-time.After(boundBudget):
		t.Fatalf("still running after %s", boundBudget)
		panic("unreachable")
	}
}

// installBash puts a stand-in for bash first on PATH, which runs body with the
// command line in $cmd, and returns the file that hang writes its child's pid
// to.
func installBash(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a POSIX sh script")
	}
	bin := t.TempDir()
	writeScript(t, filepath.Join(bin, "bash"), "#!/bin/sh\ncmd=\"$3\"\n"+body+"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	pid := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HANG_PID", pid)
	return pid
}

// requireStopped fails when the child that hang left is still running.
func requireStopped(t *testing.T, pidFile string) {
	t.Helper()
	pid, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the command did not get to hang: %v", err)
	}
	if runtime.GOOS != "linux" {
		return // no /proc to look in
	}
	stat, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(string(pid)), "stat"))
	if err == nil && !strings.Contains(string(stat), ") Z ") {
		t.Errorf("the child is still running: %s", stat)
	}
}

// Scans run one after another, so one that hangs must not keep the next from
// running. What it had found by then is not its result.
func TestHungScanDoesNotStopTheNext(t *testing.T) {
	pid := installBash(t, oneFinding+`
case "$PWD" in *`+hungRepo+`) `+hang+` ;; esac`)
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	scanner.scanTimeout = shortTimeout

	for _, repo := range []string{hungRepo, nextRepo} {
		path := filepath.Join(t.TempDir(), repo)
		plainDir(t, "", path)
		scanner.ScanAsync(repo, path, "main", ScanOptions{})
	}
	next := within(t, func() *ScanResult {
		for {
			if result, _ := store.Get(nextRepo); result != nil {
				return result
			}
			time.Sleep(10 * time.Millisecond)
		}
	})

	if next.Status != StatusComplete || len(next.Vulnerabilities) != 1 {
		t.Errorf("next scan = %q with %d findings, want %q with 1", next.Status, len(next.Vulnerabilities), StatusComplete)
	}
	hung, err := store.Get(hungRepo)
	if err != nil || hung == nil {
		t.Fatalf("no result for the scan that hung: %v", err)
	}
	if hung.Status != StatusFailed || len(hung.Vulnerabilities) != 0 {
		t.Errorf("hung scan = %q with %d findings, want %q with none", hung.Status, len(hung.Vulnerabilities), StatusFailed)
	}
	if want := "scan stopped after " + shortTimeout.String(); !strings.Contains(hung.Error, want) {
		t.Errorf("error = %q, want %q", hung.Error, want)
	}
	requireStopped(t, pid)
}

// A build that hangs costs its time and no more: the scan still runs.
func TestHungBuildDoesNotStopTheScan(t *testing.T) {
	pid := installBash(t, `case "$cmd" in *"gol build"*) `+hang+` ;; *) `+oneFinding+` ;; esac`)
	scanner := NewScanner(tempSecurityStore(t), nil)
	scanner.buildTimeout = shortTimeout
	repo := t.TempDir()

	result := within(t, func() *ScanResult {
		result, _ := scanner.Scan(context.Background(), nextRepo, repo, "main", ScanOptions{HasGolem: true, Rebuild: true})
		return result
	})
	if result.Status != StatusComplete || len(result.Vulnerabilities) != 1 {
		t.Errorf("scan = %q with %d findings, want %q with 1", result.Status, len(result.Vulnerabilities), StatusComplete)
	}
	requireStopped(t, pid)
}

func TestRunCommandIsBounded(t *testing.T) {
	if commandWaitDelay != boundedexec.DefaultWaitDelay {
		t.Errorf("commandWaitDelay = %s, want the default", commandWaitDelay)
	}
	// Two of the cases below last as long as this.
	old := commandWaitDelay
	commandWaitDelay = 500 * time.Millisecond
	t.Cleanup(func() { commandWaitDelay = old })

	const said = "said before the end"
	background := func(t *testing.T) context.Context { return t.Context() }
	ending := func(t *testing.T) context.Context {
		ctx, cancel := context.WithTimeout(t.Context(), shortTimeout)
		t.Cleanup(cancel)
		return ctx
	}
	tests := []struct {
		name    string
		script  string
		ctx     func(*testing.T) context.Context
		timeout time.Duration
		wantErr string
	}{
		{name: "its own timeout", script: hangDeaf, ctx: background, timeout: shortTimeout,
			wantErr: "stopped after 300ms: context deadline exceeded"},
		{name: "the caller's context", script: hang, ctx: ending, timeout: time.Minute,
			wantErr: "context deadline exceeded"},
		{name: "a child left behind by a success", script: "sleep 60 &", ctx: background, timeout: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := installBash(t, "echo '"+said+"'; "+tt.script)
			ctx, dir := tt.ctx(t), t.TempDir()
			var out string
			err := within(t, func() (err error) {
				out, err = runCommand(ctx, dir, "anything", tt.timeout)
				return err
			})
			if out != said {
				t.Errorf("output = %q, want %q", out, said)
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("error = %v, want none", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr || !boundedexec.Interrupted(err) {
				t.Errorf("error = %v, want %q", err, tt.wantErr)
			}
			requireStopped(t, pid)
		})
	}
}

func TestStreamAgentIsBounded(t *testing.T) {
	// An agent that leaves something running is waited for this long. A second
	// is ample for the scripts here; TestAgentCommand pins the real value.
	old := agentWaitDelay
	agentWaitDelay = time.Second
	t.Cleanup(func() { agentWaitDelay = old })

	tests := []struct {
		name     string
		script   string
		cancel   bool
		minLines int
		lastLine string
		wantErr  error
	}{
		{name: "an agent that leaves a server running", script: "echo one; echo two; sleep 60 &", minLines: 2, lastLine: "two"},
		{name: "an agent that prints a very long line", minLines: 2, lastLine: "last",
			script: `head -c 300000 /dev/zero | tr '\0' x; echo; echo last`},
		{name: "a cancelled fix", script: "echo one; " + hang, cancel: true, minLines: 1, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := installBash(t, tt.script)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			dir := t.TempDir()
			var lines []string
			err := within(t, func() error {
				return streamAgent(ctx, dir, "prompt", FixAgent{CLI: agentcli.Claude}, func(line string) {
					lines = append(lines, line)
					if tt.cancel {
						awaitFile(pid)
						cancel()
					}
				})
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if len(lines) < tt.minLines || (tt.wantErr == nil && lines[len(lines)-1] != tt.lastLine) {
				t.Errorf("%d lines ending in %.40q, want at least %d ending in %q",
					len(lines), lines[max(0, len(lines)-1):], tt.minLines, tt.lastLine)
			}
			if tt.cancel {
				requireStopped(t, pid)
			}
		})
	}
}

// awaitFile waits until a script has written path, but no longer than the test
// that calls it may take.
func awaitFile(path string) {
	for end := time.Now().Add(boundBudget); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if content, err := os.ReadFile(path); err == nil && strings.HasSuffix(string(content), "\n") {
			return
		}
	}
}

// The findings of a verification scan that was stopped are some of those there
// are, so they do not say how many were fixed.
func TestStoppedVerificationIsInconclusive(t *testing.T) {
	installBash(t, oneFinding+"; "+hang)
	fixer := newTestFixer(t)
	fixer.scanner.scanTimeout = shortTimeout
	job, dir := &FixJob{}, t.TempDir()
	var lines []string

	err := within(t, func() error {
		return fixer.stepVerifyFixes(context.Background(), job, nextRepo, dir, 5, func(line string) {
			lines = append(lines, line)
		})
	})
	if err != nil {
		t.Fatalf("stepVerifyFixes() = %v, want the fix to go on", err)
	}
	if job.verifDelta != nil {
		t.Errorf("delta = %+v, want none", *job.verifDelta)
	}
	if out := strings.Join(lines, "\n"); !strings.Contains(out, "Verification inconclusive") {
		t.Errorf("the output does not say so:\n%s", out)
	}
}

// A git that was stopped did not say that there is nothing to push.
func TestStoppedCommitCheckIsNotNoChanges(t *testing.T) {
	installBash(t, `case "$cmd" in *"git log"*) `+hang+` ;; esac`)
	fixer, dir := newTestFixer(t), t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), shortTimeout)
	defer cancel()

	err := within(t, func() error {
		return fixer.stepCommitAndPush(ctx, &FixJob{}, dir, testFixBranch, nil)
	})
	if !boundedexec.Interrupted(err) || strings.Contains(err.Error(), "no changes") {
		t.Errorf("error = %v, want the interruption", err)
	}
}

// Nor did it say that a worktree is somebody else's, on which the workflow
// would forget it.
func TestStoppedOwnershipCheckIsAnError(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, path)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if owned, err := hasFixCheckout(t.Context(), path, info); err != nil || !owned {
		t.Fatalf("hasFixCheckout() = %v, %v, want true", owned, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := hasFixCheckout(ctx, path, info); !boundedexec.Interrupted(err) {
		t.Errorf("error = %v, want the interruption", err)
	}
}

// A fix can be started again while the cancelled one is still stopping. They
// share a worktree, so the new one waits.
func TestNewRunWaitsForTheCancelledOne(t *testing.T) {
	fixer := newTestFixer(t)
	first, ok := fixer.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}
	stopping, stopped := make(chan struct{}), make(chan struct{})
	fixer.startRun(first, testResumeRepoID, "test", func(ctx context.Context) {
		<-ctx.Done()
		close(stopping)
		<-stopped
		panic("a run that panics has ended too")
	})
	fixer.Cancel(testResumeRepoID)
	<-stopping

	second, ok := fixer.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot after a cancellation")
	}
	started := make(chan struct{})
	fixer.startRun(second, testResumeRepoID, "test", func(context.Context) { close(started) })
	select {
	case <-started:
		t.Fatal("the new run started before the old one had ended")
	case <-time.After(50 * time.Millisecond):
	}
	close(stopped)
	within(t, func() bool { <-started; return true })
	within(t, func() bool { <-second.ended; return true })
}
