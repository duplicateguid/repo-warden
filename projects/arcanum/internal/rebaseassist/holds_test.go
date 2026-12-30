package rebaseassist

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// A working tree is held from the start of its job until the rebase is dealt
// with, also when that is left for the next start.
func TestResolver_Holds(t *testing.T) {
	tests := []struct {
		name    string
		settled bool
	}{
		{name: "settled", settled: true},
		{name: "left for the next start"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agentStandIn(t, hangScript)
			kept, _ := keptRebase(t)
			calls := newRecorder(tt.settled)
			r := newResolver(t, Options{Settle: calls.settle})
			if r.Holds(kept.RepoPath) {
				t.Fatal("Holds() = true without a job")
			}

			if err := r.Start(kept); err != nil {
				t.Fatalf("Start() = %v", err)
			}

			paths := []string{kept.RepoPath, kept.RepoPath + string(filepath.Separator)}
			if runtime.GOOS != "windows" {
				link := filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(kept.RepoPath, link); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, link)
			}
			for _, path := range paths {
				if !r.Holds(path) {
					t.Errorf("Holds(%s) = false while the agent is at work", path)
				}
			}
			if r.Holds(t.TempDir()) {
				t.Error("Holds() = true for another directory")
			}
			linked := filepath.Join(t.TempDir(), "linked")
			output(t, kept.RepoPath, "worktree", "add", "--quiet", "--detach", linked, "HEAD")
			if r.Holds(linked) || !r.HoldsRepository(t.Context(), linked) {
				t.Error("want another worktree not held, and its repository held")
			}
			if r.HoldsRepository(t.Context(), t.TempDir()) {
				t.Error("HoldsRepository() = true for another directory")
			}

			r.Cancel(git.PathToID(kept.RepoPath))
			wait(t, calls.calls)
			wait(t, r.Stop())
			if got := r.Holds(kept.RepoPath); got == tt.settled {
				t.Errorf("Holds() = %v after the job, want %v", got, !tt.settled)
			}
		})
	}
}

func TestJob_Cancelled(t *testing.T) {
	tests := []struct {
		name string
		job  Job
		want bool
	}{
		{name: "cancelled", job: Job{Status: StatusStopped, Error: errCancelled.Error()}, want: true},
		{name: "cut off", job: Job{Status: StatusStopped, Error: errCutOff.Error()}},
		{name: "stopped with the daemon", job: Job{Status: StatusStopped, Error: errShutDown.Error()}},
		{name: "failed with the same words", job: Job{Status: StatusFailed, Error: errCancelled.Error()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.job.Cancelled(); got != tt.want {
				t.Errorf("Cancelled() = %v, want %v", got, tt.want)
			}
		})
	}
}
