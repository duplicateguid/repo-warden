package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
	args, output, known := noChanges(args)
	key := strings.Join(append([]string{repoPath}, args...), " ")
	if resp, ok := m.responses[key]; ok {
		return resp.output, resp.err
	}
	if known {
		return output, nil
	}
	return "", fmt.Errorf("unexpected call: %s", key)
}

// noChanges answers the command that stores uncommitted changes, whose message
// is different each time, unless the responses do so by its first two words. It
// also answers what a sync asks before it moves HEAD, and finds nothing: no file
// marked assume-unchanged, and no file that the update adds or that a commit of
// the branch writes. The branch does have a commit to replay, so that a sync
// rebases. A key leaves out that a command follows no directory rename.
func noChanges(args []string) (key []string, output string, known bool) {
	if len(args) > 2 && args[1] == configNoDirectoryRenames {
		args = args[2:]
	}
	if len(args) == 3 && args[0] == gitSubcmdStash && args[1] == "create" {
		return args[:2], "", true
	}
	if len(args) > 1 && args[0] == gitRevList && args[1] == "--max-count=1" {
		return args, "c0ffee", true
	}
	listsHidden := len(args) == 3 && args[0] == gitSubcmdLsFiles && args[1] == "-v"
	listsAdded := len(args) > 3 && args[0] == "diff" && args[3] == "--diff-filter=AT"
	listsWritten := len(args) > 1 && args[0] == "log" && args[1] == "--format="
	return args, "", listsHidden || listsAdded || listsWritten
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
