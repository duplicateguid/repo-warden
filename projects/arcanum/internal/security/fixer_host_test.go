//go:build !windows

package security

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/notification"
)

const (
	testJobID  = "job-1"
	hostedPR   = "https://github.com/example/repo/pull/123"
	hostedRepo = "hosted-repo"
)

// hostedSteps is a background job that notes the steps of its fix.
type hostedSteps struct {
	steps []string
	out   bytes.Buffer
	pids  []int
}

func (h *hostedSteps) host() FixHost {
	return FixHost{
		JobID: testJobID,
		Out:   &h.out,
		Commands: CommandHost{
			Started:   func(pid int) error { h.pids = append(h.pids, pid); return nil },
			StopDelay: time.Second,
		},
		Step: func(number int, _ string, do func() error) error {
			err := do()
			h.steps = append(h.steps, fmt.Sprintf("%d %t", number, err == nil))
			return err
		},
		Explain: func(err error) error { return fmt.Errorf("explained: %w", err) },
	}
}

// hostedFixRepo is a repository with a remote, whose agent changes a file and whose
// gh ends with prExit. The git commands are real.
func hostedFixRepo(t *testing.T, prExit string) string {
	t.Helper()
	committer(t)
	repo := newRepo(t, "repo")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitIn(t, repo, "init", "-q", "--bare", remote)
	gitIn(t, repo, "remote", "add", "origin", remote)
	interceptBash(t, `case "$cmd" in
"claude "*) echo fixed >`+agentWork+`; exit 0 ;;
"gh pr create"*) echo `+hostedPR+`; exit `+prExit+` ;;
"gh "*|*"gol "*) exit 0 ;;
esac`)
	return repo
}

func hostedRequest(mode FixMode) FixRequest {
	return FixRequest{Mode: mode, Branch: "main", CVEs: []Vulnerability{{CVE: "CVE-2024-0001", Package: "openssl"}}}
}

func TestFixRequestValidate(t *testing.T) {
	for name, tt := range map[string]struct {
		request FixRequest
		ok      bool
	}{
		"start":     {FixRequest{Mode: FixStart, Branch: "main"}, true},
		"resume":    {FixRequest{Mode: FixResume, Branch: "main"}, true},
		"restart":   {FixRequest{Mode: FixRestart, Branch: "main"}, true},
		"no branch": {FixRequest{Mode: FixStart}, false},
		"no mode":   {FixRequest{Branch: "main"}, false},
		"other":     {FixRequest{Mode: "other", Branch: "main"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if err := tt.request.Validate(); (err == nil) != tt.ok {
				t.Errorf("Validate() = %v", err)
			}
		})
	}
}

func TestRunFix(t *testing.T) {
	for name, tt := range map[string]struct {
		prExit string
		steps  []string
		prURL  string
		fails  bool
	}{
		"works":         {prExit: "0", steps: []string{"1 true", "2 true", "3 true", "4 true", "5 true", "6 true"}, prURL: hostedPR},
		"no pr is made": {prExit: "1", steps: []string{"1 true", "2 true", "3 true", "4 true", "5 true", "6 false"}, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := hostedFixRepo(t, tt.prExit)
			f := newTestFixer(t)
			bus := notification.NewEventBus()
			f.SetEventBus(bus)
			h := &hostedSteps{}
			prURL, err := f.RunFix(t.Context(), hostedRepo, repo, hostedRequest(FixStart), h.host())
			if (err != nil) != tt.fails || prURL != tt.prURL {
				t.Errorf("RunFix() = %q, %v", prURL, err)
			}
			if tt.fails && !strings.HasPrefix(err.Error(), "explained: ") {
				t.Errorf("error = %v, want what the job makes of it", err)
			}
			if !slices.Equal(h.steps, tt.steps) {
				t.Errorf("steps = %q, want %q", h.steps, tt.steps)
			}
			if len(h.pids) == 0 {
				t.Error("the job was told of no program")
			}
			state, readErr := f.store.GetFixState(hostedRepo)
			if readErr != nil || state == nil {
				t.Fatalf("saved fix = %v, %v", state, readErr)
			}
			if state.JobID != testJobID || (state.Status == FixFailed) != tt.fails {
				t.Errorf("saved fix = %s of job %q", state.Status, state.JobID)
			}
			// Each line came as it was printed, and is saved too.
			if printed := strings.TrimSpace(h.out.String()); printed != strings.Join(state.Output, "\n") {
				t.Errorf("printed\n%s\nsaved\n%s", printed, strings.Join(state.Output, "\n"))
			}
		})
	}
}

// What a resume goes on from is saved before it prints anything.
func TestRunFixResumesAtTheStepThatFailed(t *testing.T) {
	committer(t)
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	h := &hostedSteps{}
	host := h.host()
	var atFirst *FixJobState
	host.Out = writerFunc(func(line []byte) {
		if atFirst == nil {
			atFirst, _ = f.store.GetFixState(testResumeRepoID)
		}
		_, _ = h.out.Write(line)
	})
	request := hostedRequest(FixResume)
	request.CVEs = nil // those of the saved fix count
	if _, err := f.RunFix(t.Context(), testResumeRepoID, repo, request, host); err == nil {
		t.Error("RunFix() succeeded without a remote to push to")
	}
	if want := []string{fmt.Sprintf("%d false", failedStep)}; !slices.Equal(h.steps, want) {
		t.Errorf("steps = %q, want %q", h.steps, want)
	}
	if atFirst == nil || atFirst.JobID != testJobID || atFirst.OutputBefore != 1 || atFirst.Status.Ended() {
		t.Errorf("saved at the first line: %+v", atFirst)
	}
	state, err := f.store.GetFixState(testResumeRepoID)
	if err != nil || state.WorktreePath != worktree || len(state.CVEs) != 1 {
		t.Errorf("saved fix = %+v, %v", state, err)
	}
	if strings.Contains(h.out.String(), "previous output") {
		t.Error("the output of the run before is printed again")
	}
	if !strings.Contains(strings.Join(state.Output, "\n"), "previous output") {
		t.Error("the output of the run before is lost")
	}
}

type writerFunc func(line []byte)

func (w writerFunc) Write(line []byte) (int, error) { w(line); return len(line), nil }

func TestRunFixRestartDiscardsTheLastOne(t *testing.T) {
	committer(t)
	f := newTestFixer(t)
	repo, worktree := failedFix(t, f)
	// The agent of the new run finds nothing of the last one.
	interceptBash(t, `case "$cmd" in "claude "*) ls >"`+filepath.Join(repo, "seen")+`"; exit 1 ;; esac`)
	h := &hostedSteps{}
	if _, err := f.RunFix(t.Context(), testResumeRepoID, repo, hostedRequest(FixRestart), h.host()); err == nil {
		t.Error("RunFix() succeeded")
	}
	if want := []string{"1 true", "2 true", "3 false"}; !slices.Equal(h.steps, want) {
		t.Errorf("steps = %q, want %q", h.steps, want)
	}
	seen, err := os.ReadFile(filepath.Join(repo, "seen"))
	if err != nil || strings.Contains(string(seen), agentWork) {
		t.Errorf("the agent saw %q, %v; want a new worktree at %s", seen, err, worktree)
	}
}

func TestRunFixResumeWithNothingToResume(t *testing.T) {
	repo := hostedFixRepo(t, "0")
	f := newTestFixer(t)
	h := &hostedSteps{}
	if _, err := f.RunFix(t.Context(), hostedRepo, repo, hostedRequest(FixResume), h.host()); err != nil {
		t.Fatal(err)
	}
	if len(h.steps) != 6 {
		t.Errorf("steps = %q, want all of them", h.steps)
	}
}

// A program that the job cannot record would not be found if it were killed.
func TestHostedCommandThatCannotBeRecorded(t *testing.T) {
	pid := installBash(t, hang)
	f := newTestFixer(t)
	h := (&hostedSteps{}).host()
	refused := errors.New("the job has ended")
	h.Commands.Started = func(int) error { awaitFile(pid); return refused }
	h.Explain = func(err error) error { return err }
	err := within(t, func() error {
		_, err := runCommand(withCommandHost(t.Context(), h.Commands), t.TempDir(), "git status", time.Minute)
		return err
	})
	if !errors.Is(err, refused) {
		t.Errorf("runCommand() = %v, want that it was refused", err)
	}
	requireStopped(t, pid)
	agentErr := within(t, func() error {
		return streamAgent(withCommandHost(t.Context(), h.Commands), t.TempDir(), "p",
			FixAgent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel}, func(string) {})
	})
	if !errors.Is(agentErr, refused) {
		t.Errorf("streamAgent() = %v, want that it was refused", agentErr)
	}
	if f.Busy(hostedRepo) {
		t.Error("the fixer is busy")
	}
}

func TestEndJobFix(t *testing.T) {
	for name, tt := range map[string]struct {
		status  FixStatus
		jobID   string
		printed []string
		want    FixStatus
		output  []string
	}{
		"killed":                {FixFixing, testJobID, []string{"new"}, FixFailed, []string{"before", "new", "failed"}},
		"killed, output gone":   {FixFixing, testJobID, nil, FixFailed, []string{"before", "saved", "failed"}},
		"said so itself":        {FixDone, testJobID, []string{"new"}, FixDone, []string{"before", "saved"}},
		"is the fix of another": {FixFixing, "job-2", []string{"new"}, FixFixing, []string{"before", "saved"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newTestFixer(t)
			repo := newRepo(t, "repo")
			worktree := repo + "-security-fix"
			addWorktree(testFixBranch)(t, repo, worktree)
			gitIn(t, repo, "worktree", "lock", "--reason", fixLockReason, worktree)
			if err := f.store.SaveFixState(&FixJobState{
				RepoID: hostedRepo, RepoPath: repo, Status: tt.status, Step: 3, JobID: tt.jobID,
				Output: []string{"before", "saved"}, OutputBefore: 1, WorktreePath: worktree, BranchName: testFixBranch,
			}); err != nil {
				t.Fatal(err)
			}
			if err := f.EndJobFix(hostedRepo, testJobID, ErrFixInterrupted, tt.printed); err != nil {
				t.Fatal(err)
			}
			state, err := f.store.GetFixState(hostedRepo)
			if err != nil || state.Status != tt.want || len(state.Output) != len(tt.output) {
				t.Fatalf("saved fix = %+v, %v", state, err)
			}
			ended := tt.want == FixFailed
			for i, line := range tt.output {
				if line == "failed" {
					line = "Failed at step 3: " + ErrFixInterrupted.Error()
				}
				if !strings.Contains(state.Output[i], line) {
					t.Errorf("line %d = %q, want %q", i, state.Output[i], line)
				}
			}
			if (state.Error == ErrFixInterrupted.Error()) != ended {
				t.Errorf("error = %q", state.Error)
			}
			if unlocked := lockLine(t, repo) == ""; unlocked != ended {
				t.Errorf("unlocked = %t, want %t", unlocked, ended)
			}
		})
	}
}

func TestEndJobFixWithoutAFix(t *testing.T) {
	f := newTestFixer(t)
	if err := f.EndJobFix(hostedRepo, testJobID, ErrFixCancelled, nil); err != nil {
		t.Errorf("EndJobFix() = %v", err)
	}
}

// A fix that a job runs is not stale: the daemon that starts is not the one that it
// ended with.
func TestRecoverStaleFixesLeavesThoseOfJobs(t *testing.T) {
	for name, tt := range map[string]struct {
		jobID  string
		hosted func(string) bool
		want   FixStatus
	}{
		"of a job":              {testJobID, func(id string) bool { return id == testJobID }, FixFixing},
		"of a job that is gone": {testJobID, func(string) bool { return false }, FixFailed},
		"of the daemon":         {"", func(string) bool { return true }, FixFailed},
		"without jobs":          {testJobID, nil, FixFailed},
	} {
		t.Run(name, func(t *testing.T) {
			f := newTestFixer(t)
			if err := f.store.SaveFixState(&FixJobState{RepoID: hostedRepo, Status: FixFixing, JobID: tt.jobID}); err != nil {
				t.Fatal(err)
			}
			f.RecoverStaleFixes(tt.hosted)
			if state, err := f.store.GetFixState(hostedRepo); err != nil || state.Status != tt.want {
				t.Errorf("saved fix = %+v, %v; want %s", state, err, tt.want)
			}
		})
	}
}

// Clearing ends the job of the fix first, and discards nothing if that fails.
func TestClearFixStopsTheJob(t *testing.T) {
	for name, refusal := range map[string]error{"stopped": nil, "not stopped": errors.New("pueued does not answer")} {
		t.Run(name, func(t *testing.T) {
			f := newTestFixer(t)
			_, worktree := failedFix(t, f)
			var stopped []string
			f.SetStopJob(func(repoID string) error {
				if _, err := os.Stat(worktree); err != nil {
					t.Error("the worktree was removed first")
				}
				stopped = append(stopped, repoID)
				return refusal
			})
			err := f.ClearFix(t.Context(), testResumeRepoID)
			if (err != nil) != (refusal != nil) || !slices.Equal(stopped, []string{testResumeRepoID}) {
				t.Errorf("ClearFix() = %v, having stopped %q", err, stopped)
			}
			if refusal == nil {
				if _, err := os.Stat(worktree); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("the worktree is left: %v", err)
				}
				return
			}
			if !strings.Contains(err.Error(), refusal.Error()) {
				t.Errorf("ClearFix() = %v, want the reason", err)
			}
			requireResumable(t, f, worktree)
		})
	}
}

func TestBusy(t *testing.T) {
	f := newTestFixer(t)
	if f.Busy(testResumeRepoID) {
		t.Error("busy without a fix")
	}
	end := stoppingRun(t, f)
	if !f.Busy(testResumeRepoID) {
		t.Error("not busy while a fix is stopping")
	}
	end()
	if f.Busy(testResumeRepoID) {
		t.Error("busy once it has ended")
	}
}

func TestFixStatusEnded(t *testing.T) {
	for status, want := range map[FixStatus]bool{
		FixDone: true, FixFailed: true, FixIdle: true, FixCreatingWorktree: false, FixAnalyzing: false, FixFixing: false,
		FixCommitting: false, FixVerifying: false, FixCreatingPR: false, FixClearing: false, "other": false,
	} {
		if got := status.Ended(); got != want {
			t.Errorf("%q.Ended() = %t", status, got)
		}
	}
}

func TestPublishedEndsOfHostedFixes(t *testing.T) {
	f := newTestFixer(t)
	bus := notification.NewEventBus()
	f.SetEventBus(bus)
	heard := make(chan notification.Notification, 3)
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) { heard <- e.Notification })
	defer unsubscribe()
	f.PublishFixComplete(hostedRepo, hostedPR)
	f.PublishFixComplete(hostedRepo, "")
	f.PublishFixFailed(hostedRepo, "why")
	for _, want := range []struct {
		event notification.EventType
		title string
		prURL string
	}{
		{notification.EventSecurityFixComplete, "Security fix PR created for " + hostedRepo, hostedPR},
		{notification.EventSecurityFixComplete, "Security fix changed nothing in " + hostedRepo, ""},
		{notification.EventSecurityFixFailed, "Security fix failed for " + hostedRepo, ""},
	} {
		got := within(t, func() notification.Notification { return <-heard })
		if got.Type != want.event || got.Title != want.title || got.Metadata["prUrl"] != want.prURL {
			t.Errorf("notification = %+v, want %+v", got, want)
		}
	}
}

func TestStepUpdateOfASavedFix(t *testing.T) {
	state := &FixJobState{RepoID: hostedRepo, Status: FixFixing, Step: 3}
	if got := state.StepUpdate(); got.Step != 3 || got.Status != string(FixFixing) {
		t.Errorf("StepUpdate() = %+v", got)
	}
}
