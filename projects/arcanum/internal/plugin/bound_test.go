//go:build unix

package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/boundedexec/execguard"
)

const (
	// returnBudget is far above what stopping a command takes and far below the
	// time the scripts sleep, so a call that takes longer was not bounded.
	returnBudget = 20 * time.Second
	shortTimeout = 300 * time.Millisecond
	// hanging leaves a child that holds the output too, and records its ID.
	hanging = "sleep 60 & echo $! > \"$CHILD\"; sleep 60"
)

func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, map[string]string{
		"executor.go": "a rune is the user's own command, and runs in the foreground until it or the user ends it",
	})
}

func setTimeout(t *testing.T, timeout *time.Duration, d time.Duration) {
	t.Helper()
	old := *timeout
	*timeout = d
	t.Cleanup(func() { *timeout = old })
}

func setTerminal(t *testing.T, terminal bool) {
	t.Helper()
	old := hasTerminal
	hasTerminal = func() bool { return terminal }
	t.Cleanup(func() { hasTerminal = old })
}

// within fails instead of hanging when call is not bounded.
func within(t *testing.T, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(returnBudget):
		t.Fatalf("still running after %s", returnBudget)
		return nil
	}
}

// recordChild makes hanging write its child's ID to a file and returns a check
// that the child has ended.
func recordChild(t *testing.T) func() {
	t.Helper()
	path := filepath.Join(t.TempDir(), "child")
	t.Setenv("CHILD", path)
	return func() {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("the command did not start: %v", err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("child %d was left running", pid)
		}
	}
}

func assertStoppedAfter(t *testing.T, err error, timeout time.Duration) {
	t.Helper()
	if !boundedexec.Interrupted(err) || !strings.Contains(err.Error(), "stopped after "+timeout.String()) {
		t.Errorf("error = %v, want it stopped after %s", err, timeout)
	}
}

func TestHangingHookIsStoppedAndUndone(t *testing.T) {
	setTimeout(t, &hookTimeout, shortTimeout)
	setTerminal(t, false)
	assertChildEnded := recordChild(t)
	root, source := t.TempDir(), t.TempDir()
	dir := installedRune(t, root)
	writeRune(t, source, updName, newVersion, "hooks:\n  install: '"+hanging+"'\n")

	err := within(t, func() error {
		_, err := Install(t.Context(), source, root, InstallOpts{Force: true})
		return err
	})

	assertStoppedAfter(t, err, shortTimeout)
	assertChildEnded()
	assertFile(t, filepath.Join(dir, keepName), keepBody)
	assertEntries(t, root, updName)
}

func TestHangingCloneIsStopped(t *testing.T) {
	setTimeout(t, &gitTimeout, shortTimeout)
	setTerminal(t, false)
	assertChildEnded := recordChild(t)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "git"), "#!/bin/sh\n"+hanging+"\n")
	if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()

	err := within(t, func() error {
		_, err := Install(t.Context(), "https://example.com/o/r.git", root, InstallOpts{})
		return err
	})

	assertStoppedAfter(t, err, shortTimeout)
	assertChildEnded()
	assertEntries(t, root)
}

func TestCancelledInstallChangesNothing(t *testing.T) {
	root, source := t.TempDir(), t.TempDir()
	writeRune(t, source, updName, newVersion, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := Install(ctx, source, root, InstallOpts{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Install() error = %v, want %v", err, context.Canceled)
	}
	assertEntries(t, root)
}

// gh that did not answer in time has not said that there is no release, so the
// repository must not be installed in its place, nor the update skipped.
func TestStoppedReleaseLookupIsAnError(t *testing.T) {
	setTestTempDir(t)
	clones := stubClone(t, func(string) {})
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(context.Context, time.Duration, string, ...string) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}

	t.Run("install", func(t *testing.T) {
		_, err := Install(t.Context(), "o/r", t.TempDir(), InstallOpts{})
		if !boundedexec.Interrupted(err) || len(*clones) != 0 {
			t.Errorf("Install() error = %v, git = %v", err, *clones)
		}
	})
	t.Run("update", func(t *testing.T) {
		root := t.TempDir()
		installedWithSource(t, root, SourceInfo{Type: sourceTypeRelease, URL: testRepoURL}, "")
		result, err := Update(t.Context(), updName, root)
		if !boundedexec.Interrupted(err) {
			t.Errorf("Update() = %+v, %v, want an error", result, err)
		}
	})
}

func TestNetworkCommandsHaveADeadline(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	got := map[string]time.Duration{}
	runCommandFn = func(_ context.Context, timeout time.Duration, name string, _ ...string) ([]byte, error) {
		got[name] = timeout
		return nil, nil
	}
	_, _ = ghAPI(t.Context(), "endpoint", "filter")
	_ = downloadFile(t.Context(), "https://example.com/a", "a")
	if got["gh"] != apiTimeout || got["curl"] != downloadTimeout {
		t.Errorf("timeouts = %v", got)
	}
}

func TestRunCommandIsStopped(t *testing.T) {
	assertChildEnded := recordChild(t)
	err := within(t, func() error {
		_, err := runCommand(t.Context(), shortTimeout, "sh", "-c", hanging)
		return err
	})
	assertStoppedAfter(t, err, shortTimeout)
	assertChildEnded()
}

// Git and hooks may ask for a password, for which they need the terminal that a
// session of their own takes away.
func TestCommandsThatMayAskKeepTheTerminal(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		setTerminal(t, terminal)
		cmd := buildShellCmd(t.Context(), t.TempDir(), "true")
		ownSession := cmd.SysProcAttr != nil && cmd.SysProcAttr.Setsid
		if ownSession == terminal {
			t.Errorf("terminal %v: own session = %v", terminal, ownSession)
		}
		if !slices.Contains(cmd.Args, "true") {
			t.Errorf("Args = %v", cmd.Args)
		}
	}
}
