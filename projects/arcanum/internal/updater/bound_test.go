//go:build unix

package updater

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/boundedexec/execguard"
)

const (
	// returnBudget is far above what stopping a command takes and far below the
	// time the scripts sleep, so a call that takes longer was not bounded.
	returnBudget = 20 * time.Second
	shortTimeout = 200 * time.Millisecond
	// hanging leaves a child that holds the output too.
	hanging = "sleep 60 & sleep 60"
)

func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, nil)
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

func TestHangingCommandsAreStopped(t *testing.T) {
	old := sudoTimeout
	sudoTimeout = shortTimeout
	t.Cleanup(func() { sudoTimeout = old })
	calls := map[string]func() error{
		"with its output": func() error {
			_, err := defaultRunCommand(t.Context(), shortTimeout, "sh", "-c", hanging)
			return err
		},
		"passed through": func() error {
			// No child here: it shares the session, so it would be left behind
			// holding the output of the test.
			return defaultRunCommandPassthrough(t.Context(), "sleep", "60")
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := within(t, call)
			if !boundedexec.Interrupted(err) || !strings.Contains(err.Error(), "stopped after "+shortTimeout.String()) {
				t.Errorf("error = %v, want it stopped after %s", err, shortTimeout)
			}
		})
	}
}

func TestAbandonAfter(t *testing.T) {
	failure := errors.New("exit status 1")
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	cases := []struct {
		name  string
		ctx   context.Context
		grace time.Duration
		run   func() error
		want  error
	}{
		{"ends by itself", t.Context(), 0, func() error { return failure }, failure},
		{"ends when stopped", ended, returnBudget, func() error { return failure }, failure},
		{"does not end", ended, shortTimeout, func() error { <-never; return nil }, context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := within(t, func() error { return abandonAfter(tc.ctx, tc.grace, tc.run) })
			if !errors.Is(err, tc.want) {
				t.Errorf("abandonAfter() = %v, want %v", err, tc.want)
			}
		})
	}
}

// Each command gets the time its kind needs.
func TestTimeoutsByKindOfCommand(t *testing.T) {
	configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	got := map[string]time.Duration{}
	runCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
		got[args[0]] = timeout
		if args[0] == ghReleaseCommand {
			return fakeReleaseDownload(ctx, timeout, name, args...)
		}
		return []byte(testLatestVersion), nil
	}
	if _, err := ForceUpdate(t.Context(), testCurrentVersion); !errors.Is(err, ErrUpdateApplied) {
		t.Fatalf("ForceUpdate() error = %v", err)
	}
	if got[ghAPICommand] != apiTimeout || got[ghReleaseCommand] != downloadTimeout {
		t.Errorf("timeouts = %v", got)
	}
}

// The daemon stopping is no answer to whether there is an update, so the next
// start must not take it for a check and wait a day.
func TestInterruptedCheckIsNotRecorded(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		name    string
		stop    bool
		checked bool
	}{
		{"daemon stopped", true, false},
		{"gh took too long", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configureTestUpdater(t, now)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			runCommand = func(context.Context, time.Duration, string, ...string) ([]byte, error) {
				if tc.stop {
					cancel()
				}
				return nil, context.DeadlineExceeded
			}
			if tag, err := CheckAndUpdate(ctx, testCurrentVersion); tag != "" || err != nil {
				t.Fatalf("CheckAndUpdate() = %q, %v", tag, err)
			}
			if got := !lastCheckTime().IsZero(); got != tc.checked {
				t.Errorf("recorded = %v, want %v", got, tc.checked)
			}
		})
	}
}

// Neither message may turn "no answer" into an answer.
func TestStoppedCommandsAreNotMisreported(t *testing.T) {
	stopped := context.DeadlineExceeded

	t.Run("release lookup", func(t *testing.T) {
		configureTestUpdater(t, time.Unix(1_700_000_000, 0))
		runCommand = func(context.Context, time.Duration, string, ...string) ([]byte, error) { return nil, stopped }
		_, err := ForceUpdateToVersion(t.Context(), testCurrentVersion, testTargetVersion)
		if !errors.Is(err, stopped) || strings.Contains(err.Error(), "not found") {
			t.Errorf("ForceUpdateToVersion() error = %v", err)
		}
	})
	t.Run("sudo", func(t *testing.T) {
		configureTestUpdater(t, time.Unix(1_700_000_000, 0))
		runCommandPassthrough = func(context.Context, string, ...string) error { return stopped }
		err := installWithSudo(t.Context(), "new", "/usr/local/bin/arc")
		if !errors.Is(err, stopped) || errors.Is(err, errElevatedPrivileges) {
			t.Errorf("installWithSudo() error = %v", err)
		}
	})
}

// Shutting the daemon down must not cut the replacement of the binary short.
func TestSudoInstallOutlivesTheCaller(t *testing.T) {
	configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	ctx, cancel := context.WithCancel(t.Context())
	executablePath = func() (string, error) { return "/usr/local/bin/arc", nil }
	runCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
		cancel()
		return fakeReleaseDownload(ctx, timeout, name, args...)
	}
	steps := 0
	runCommandPassthrough = func(ctx context.Context, _ string, _ ...string) error {
		steps++
		return ctx.Err()
	}
	if err := downloadRelease(ctx, testTargetVersion); err != nil || steps != 2 {
		t.Errorf("downloadRelease() = %v after %d sudo steps, want 2", err, steps)
	}
}
