package cmd

import (
	"slices"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

func TestDaemonCommandTree(t *testing.T) {
	const foreground = "foreground"
	const foregroundHelp = "Run the web dashboard in the foreground"

	tests := []struct {
		goos           string
		wantCommands   []string
		wantShort      string
		wantLong       string
		wantForeground string
	}{
		{
			goos: platform.Linux,
			wantCommands: []string{
				foreground, "install", "logs", "refresh-env", "remove", "restart", "start", "stop",
			},
			wantShort:      "Manage the arcanum background service",
			wantLong:       "Install, remove, start, stop, restart the arcanum systemd service, or view its logs.",
			wantForeground: foregroundHelp + " (manual testing / systemd)",
		},
		{
			goos:         platform.Darwin,
			wantCommands: []string{foreground},
			wantShort:    "Run the arcanum server",
			wantLong: "Run the arcanum server in the foreground. " +
				"The service commands are not available on this platform.",
			wantForeground: foregroundHelp,
		},
	}

	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			cmd := daemonCmd(platform.For(tc.goos))

			var names []string
			for _, sub := range cmd.Commands() {
				names = append(names, sub.Name())
				if sub.Name() == foreground && sub.Short != tc.wantForeground {
					t.Errorf("foreground Short = %q, want %q", sub.Short, tc.wantForeground)
				}
			}
			slices.Sort(names)

			if !slices.Equal(names, tc.wantCommands) {
				t.Errorf("subcommands = %v, want %v", names, tc.wantCommands)
			}
			if cmd.Short != tc.wantShort {
				t.Errorf("Short = %q, want %q", cmd.Short, tc.wantShort)
			}
			if cmd.Long != tc.wantLong {
				t.Errorf("Long = %q, want %q", cmd.Long, tc.wantLong)
			}
		})
	}
}
