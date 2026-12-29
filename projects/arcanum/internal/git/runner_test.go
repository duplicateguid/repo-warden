package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// mockRunner lets tests supply canned responses keyed by "repoPath arg1 arg2 …".
type mockRunner struct {
	responses map[string]struct {
		output string
		err    error
	}
}

func (m *mockRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	if resp, ok := m.responses[repoPath+" "+strings.Join(args, " ")]; ok {
		return resp.output, resp.err
	}
	args, output, known := noChanges(args)
	key := repoPath + " " + strings.Join(args, " ")
	if resp, ok := m.responses[key]; ok {
		return resp.output, resp.err
	}
	if known {
		return output, nil
	}
	return "", fmt.Errorf("unexpected call: %s", key)
}

// noChanges answers what a sync asks before it moves HEAD, unless the responses
// do, and finds nothing: no uncommitted change, no marked file, and no file that
// the update writes. The branch does have a commit to replay, so that a sync
// rebases. A key leaves out the settings that a command is run with.
func noChanges(args []string) (key []string, output string, known bool) {
	args = withoutConfig(args)
	command := strings.Join(args, " ")
	if strings.HasPrefix(command, "rev-list --max-count=1 ") {
		return args, "c0ffee", true
	}
	return args, "", slices.ContainsFunc([]string{
		"status --porcelain=v2 -z", "ls-files -v", "ls-files --stage", "diff --raw", "diff --cached", "log --format= ",
	}, func(prefix string) bool { return strings.HasPrefix(command, prefix) })
}

type resp struct {
	output string
	err    error
}

func newMock(entries map[string]resp) *mockRunner {
	m := &mockRunner{responses: make(map[string]struct {
		output string
		err    error
	})}
	for k, v := range entries {
		m.responses[k] = struct {
			output string
			err    error
		}{v.output, v.err}
	}
	return m
}

// useMock installs a mock runner and restores the real one on cleanup.
func useMock(t *testing.T, m *mockRunner) {
	t.Helper()
	SetRunner(m)
	t.Cleanup(func() { SetRunner(execRunner{}) })
}

func TestDefaultRunner(t *testing.T) {
	if DefaultRunner() == nil {
		t.Fatal("expected default runner")
	}
}

// runIsolatedGit runs a git command in dir with global/system config disabled
// so a developer's machine-wide git config cannot influence the test.
func runIsolatedGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// errStopped is what the runner returns for a command it stopped.
var errStopped = fmt.Errorf("git rev-parse: stopped after 30s: %w", context.DeadlineExceeded)
