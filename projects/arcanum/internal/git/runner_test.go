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
	// stashed is the message of the last auto-stash.
	stashed   string
	responses map[string]struct {
		output string
		err    error
	}
}

func (m *mockRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	args, answer := m.autoStash(args)
	key := strings.Join(append([]string{repoPath}, args...), " ")
	if resp, ok := m.responses[key]; ok {
		return answer(resp.output), resp.err
	}
	return "", fmt.Errorf("unexpected call: %s", key)
}

// autoStash lets the responses name an auto-stash by the part of its message
// that is always the same.
func (m *mockRunner) autoStash(args []string) ([]string, func(string) string) {
	if len(args) > 2 && args[0] == gitSubcmdStash && args[1] == "push" {
		m.stashed = args[len(args)-1]
		args = append(slices.Clone(args[:len(args)-1]), stashMessage)
	}
	return args, func(output string) string {
		if m.stashed == "" {
			return output
		}
		return strings.ReplaceAll(output, stashMessage, m.stashed)
	}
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
