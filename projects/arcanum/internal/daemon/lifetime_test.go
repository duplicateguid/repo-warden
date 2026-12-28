package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestRequestRestartDoesNotWait checks the request itself: the daemon makes it,
// so a systemctl that waited for the restart would wait for its own caller.
func TestRequestRestartDoesNotWait(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a POSIX sh script")
	}
	tests := []struct {
		name    string
		exit    string
		wantErr bool
	}{
		{name: "accepted", exit: "0"},
		{name: "refused", exit: "1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			calls := filepath.Join(dir, "calls")
			script := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\nexit " + tt.exit + "\n"
			if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			if err := RequestRestart(); (err != nil) != tt.wantErr {
				t.Errorf("RequestRestart() = %v, want an error: %v", err, tt.wantErr)
			}
			got, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if want := "--user --no-block restart arcanum"; strings.TrimSpace(string(got)) != want {
				t.Errorf("systemctl %s, want %s", got, want)
			}
		})
	}
}

// TestSystemdWaitsForTheDaemon checks that the unit gives the daemon longer than
// it takes at most, and leaves its git processes to it.
func TestSystemdWaitsForTheDaemon(t *testing.T) {
	if longest := DrainTimeout + StopTimeout + CloseTimeout; stopTimeout <= longest {
		t.Errorf("systemd kills the daemon after %s, which it may need %s for", stopTimeout, longest)
	}
	// A unit written by an older version has systemd's default.
	if systemdDefault := 90 * time.Second; stopTimeout > systemdDefault {
		t.Errorf("the daemon may take %s, more than the %s an installed unit allows", stopTimeout, systemdDefault)
	}
	home := stubDaemonDeps(t)
	systemctlFn = func(...string) error { return nil }
	if err := stageUserService(home); err != nil {
		t.Fatal(err)
	}
	unit, err := os.ReadFile(UnitPath(home))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\nKillMode=mixed\n", fmt.Sprintf("\nTimeoutStopSec=%d\n", int(stopTimeout.Seconds()))} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
}
