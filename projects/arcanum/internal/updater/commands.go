package updater

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	apiTimeout      = 30 * time.Second
	downloadTimeout = 10 * time.Minute
	// sudoStopGrace is longer than boundedexec takes to end a command that can be
	// ended.
	sudoStopGrace = 4 * boundedexec.DefaultWaitDelay
)

// sudoTimeout is for copying or renaming one file. It is a variable only for
// tests.
var sudoTimeout = time.Minute

func ghReleaseField(ctx context.Context, path, jq string) (string, error) {
	output, err := runCommand(ctx, apiTimeout, ghBinary, apiArgs(path, jq)...)
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed == "" {
			return "", err
		}
		return "", fmt.Errorf("%w: %s", err, trimmed)
	}

	return strings.TrimSpace(string(output)), nil
}

func apiArgs(path, jq string) []string {
	return []string{ghAPICommand, path, ghJQFlag, jq}
}

func runSudo(ctx context.Context, args ...string) error {
	return runCommandPassthrough(ctx, sudoBinary, append([]string{sudoNonInteractive}, args...)...)
}

// defaultRunCommand runs a command that never asks anything, for up to timeout,
// and returns its output.
func defaultRunCommand(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := boundedexec.Command(limited, name, args...).KillGroup().CombinedOutput()
	return out, boundedexec.StoppedAfter(ctx, timeout, err)
}

// defaultRunCommandPassthrough runs sudo with this process's output. It shares
// the session, because sudo looks up there whether the user has authenticated.
func defaultRunCommandPassthrough(ctx context.Context, name string, args ...string) error {
	limited, cancel := context.WithTimeout(ctx, sudoTimeout)
	defer cancel()
	cmd := boundedexec.Command(limited, name, args...).TerminateFirst()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return boundedexec.StoppedAfter(ctx, sudoTimeout, abandonAfter(limited, sudoStopGrace, cmd.Run))
}

// abandonAfter returns what run does, or the error of ctx if run has not
// returned within grace of its end. Then run is left behind: sudo runs as root,
// so this process is not allowed to kill it and may never see it end.
func abandonAfter(ctx context.Context, grace time.Duration, run func() error) error {
	ended := make(chan error, 1)
	go func() { ended <- run() }()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-ended:
		return err
	case <-time.After(grace):
		return ctx.Err()
	}
}
