package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The real commands run against stand-ins that record their arguments, and then
// answer, refuse or hang.
func TestServiceCommandsHaveADeadline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are POSIX sh scripts")
	}
	commands := []struct {
		name     string
		program  string
		wantArgs string
		timeout  *time.Duration
		run      func() error
	}{
		{
			name: "systemctl", program: systemctlName, wantArgs: "--user stop arcanum", timeout: &jobTimeout,
			run: func() error { return systemctlImpl("stop", ServiceName) },
		},
		{
			name: "is-active", program: systemctlName, wantArgs: "--user is-active --quiet arcanum", timeout: &queryTimeout,
			run: func() error {
				if !isActiveImpl() {
					return errStub
				}
				return nil
			},
		},
		{name: "enable-linger", program: "loginctl", wantArgs: "enable-linger", timeout: &jobTimeout, run: enableLingerImpl},
		{
			name: "sudo", program: "sudo", wantArgs: "-n systemctl stop arcanum", timeout: &jobTimeout,
			run: func() error { return runSudoImpl("systemctl", "stop", ServiceName) },
		},
	}
	outcomes := []struct {
		name    string
		then    string
		timeout time.Duration
		wantErr bool
	}{
		{name: "answers", then: "exit 0"},
		{name: "refuses", then: "exit 1", wantErr: true},
		{name: "hangs", then: "exec /bin/sleep 60", timeout: 300 * time.Millisecond, wantErr: true},
	}

	for _, command := range commands {
		for _, outcome := range outcomes {
			t.Run(command.name+" "+outcome.name, func(t *testing.T) {
				dir := t.TempDir()
				calls := filepath.Join(dir, "calls")
				script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\n" + outcome.then + "\n"
				if err := os.WriteFile(filepath.Join(dir, command.program), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
					t.Fatal(err)
				}
				t.Setenv("PATH", dir) // so that no real sudo or systemctl can run
				if outcome.timeout > 0 {
					saved := *command.timeout
					*command.timeout = outcome.timeout
					t.Cleanup(func() { *command.timeout = saved })
				}

				started := time.Now()
				err := command.run()

				if (err != nil) != outcome.wantErr {
					t.Errorf("error = %v, want one: %v", err, outcome.wantErr)
				}
				if took := time.Since(started); took > 20*time.Second {
					t.Errorf("took %s, want it stopped at its deadline", took)
				}
				got, readErr := os.ReadFile(calls)
				if readErr != nil {
					t.Fatal(readErr)
				}
				if strings.TrimSpace(string(got)) != command.wantArgs {
					t.Errorf("%s %s, want %s", command.program, got, command.wantArgs)
				}
			})
		}
	}
}

func TestStoppedCommandSaysSo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sleep is a POSIX command")
	}
	err := runBounded(100*time.Millisecond, nil, nil, "sleep", "60")
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "stopped after 100ms") {
		t.Errorf("runBounded() = %v, want how long it had", err)
	}
}
