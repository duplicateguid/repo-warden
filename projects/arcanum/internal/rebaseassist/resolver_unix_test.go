//go:build unix

package rebaseassist

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// TestResolver_StopsTheProcessGroup has what the agent started gone before the
// job is settled.
func TestResolver_StopsTheProcessGroup(t *testing.T) {
	const child = `echo $! > "$AGENT_DIR/child"
: > "$AGENT_DIR/started"
`
	tests := []struct {
		name   string
		script string
		cancel bool
		status Status
	}{
		{name: "cancelled", script: "sleep 60 &\n" + child + "wait\n", cancel: true, status: StatusStopped},
		{name: "the agent exits", script: "sleep 60 >/dev/null 2>&1 &\n" + child, status: StatusEnded},
		{name: "the agent exits and the child holds its output", script: "sleep 60 &\n" + child, status: StatusEnded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := agentStandIn(t, tt.script)
			kept, _ := keptRebase(t)
			gone := make(chan error, 1)
			r := newResolver(t, Options{Settle: func(_ context.Context, job Job) bool {
				if job.Status != tt.status {
					t.Errorf("Status = %s %q, want %s", job.Status, job.Error, tt.status)
				}
				pid, err := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(dir, "child"))))
				if err == nil {
					err = syscall.Kill(pid, 0)
				}
				gone <- err
				return true
			}})
			if err := r.Start(kept); err != nil {
				t.Fatalf("Start() = %v", err)
			}
			if tt.cancel {
				waitFor(t, "the agent", func() bool { return exists(filepath.Join(dir, "started")) })
				r.Cancel(git.PathToID(kept.RepoPath))
			}

			if err := wait(t, gone); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("signal 0 to the child = %v, want no such process", err)
			}
		})
	}
}
