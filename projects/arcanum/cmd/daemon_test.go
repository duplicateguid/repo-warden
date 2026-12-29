package cmd

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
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

func TestDaemonCommandWithoutServiceManagement(t *testing.T) {
	const unknown = "unknown command"

	tests := []struct {
		name    string
		args    []string
		wantErr string
		wantOut string
	}{
		{name: "plain daemon prints help", args: []string{"daemon"}, wantOut: "foreground"},
		{name: "help flag", args: []string{"daemon", "--help"}, wantOut: "foreground"},
		{name: "missing service command", args: []string{"daemon", "restart"}, wantErr: unknown},
		{name: "misspelt command", args: []string{"daemon", "forground"}, wantErr: unknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			root := &cobra.Command{Use: "arc"}
			root.AddCommand(daemonCmd(platform.For(platform.Darwin)))
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(tc.args)

			err := root.Execute()

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Execute(%v) error = %v, want one containing %q", tc.args, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute(%v) error = %v", tc.args, err)
			}
			if !strings.Contains(out.String(), tc.wantOut) {
				t.Errorf("Execute(%v) output = %q, want it to list %q", tc.args, out.String(), tc.wantOut)
			}
		})
	}
}
