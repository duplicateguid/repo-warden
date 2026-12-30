package security

import (
	"context"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

// TestScanPriority records the commands of a scan of each kind on each kind of
// platform. Only a background scan lowers its priority, and only where it can.
func TestScanPriority(t *testing.T) {
	plain := []string{buildCommand, scanCommand}
	low := []string{lowPriorityPrefix + buildCommand, lowPriorityPrefix + scanCommand}
	tests := []struct {
		name       string
		goos       string
		background bool
		want       []string
	}{
		{name: "foreground", goos: platform.Linux, want: plain},
		{name: "background", goos: platform.Linux, background: true, want: low},
		{name: "background without the tools", goos: platform.Darwin, background: true, want: plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := installFakeBash(t)
			s := NewScanner(tempSecurityStore(t), nil)
			s.capabilities = platform.For(tt.goos)

			opts := ScanOptions{HasGolem: true, Rebuild: true, Background: tt.background}
			if _, err := s.Scan(context.Background(), "repo-1", t.TempDir(), "main", opts); err != nil {
				t.Fatalf("Scan returned error: %v", err)
			}

			if got := readFakeBashCommands(t, logPath); !slices.Equal(got, tt.want) {
				t.Errorf("commands = %q, want %q", got, tt.want)
			}
		})
	}
}

// The prefix is tried in a real shell: what a command starts has to inherit the
// priority, and the command's own exit status and output have to stay.
func TestLowPriorityPrefixReachesWhatTheCommandStarts(t *testing.T) {
	if !platform.Current().LowPriority() {
		t.Skip("this platform runs background scans at the usual priority")
	}
	// Without ionice there is no class to read, and none to set.
	const report = `bash -c 'nice; if command -v ionice >/dev/null; then ionice -p $$; else echo idle; fi'; exit 3`

	out, err := runCommand(t.Context(), t.TempDir(), lowPriorityPrefix+report, worktreeCommandTimeout)

	if err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("err = %v, want the exit status of the command", err)
	}
	if got := strings.Fields(out); !slices.Equal(got, []string{"19", "idle"}) {
		t.Errorf("priority of a child = %q, want nice 19 and the idle class", out)
	}
}
