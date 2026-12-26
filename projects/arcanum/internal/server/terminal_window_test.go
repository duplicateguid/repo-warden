package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

const staleZellijSession = "ZELLIJ_SESSION_NAME=long-gone"

func TestWithoutZellijEnv(t *testing.T) {
	got := withoutZellijEnv([]string{"HOME=/home/u", "ZELLIJ=0", staleZellijSession, "ZELLIJ_PANE_ID=3", "SHELL=/bin/sh"})
	if want := "HOME=/home/u,SHELL=/bin/sh"; strings.Join(got, ",") != want {
		t.Errorf("withoutZellijEnv() = %v, want %s", got, want)
	}
}

func TestBuildCmdEnv_DropsInheritedZellijSession(t *testing.T) {
	t.Setenv("ZELLIJ_SESSION_NAME", "long-gone")
	for _, entry := range buildCmdEnv("/usr/bin") {
		if entry == staleZellijSession {
			t.Fatalf("buildCmdEnv kept %q", entry)
		}
	}
}

// fakeTerminal writes a terminal emulator stand-in that records the directory it
// starts in and its arguments, one per line, and then runs after.
func fakeTerminal(t *testing.T, after string) (terminal, recordFile string) {
	t.Helper()
	dir := t.TempDir()
	recordFile = filepath.Join(dir, recordedArgs)
	terminal = writeScript(t, filepath.Join(dir, defaultTerminalEmulator),
		"{ pwd -P; printf '%s\\n' \"$@\"; } > "+recordFile+"\n"+after)
	return terminal, recordFile
}

func terminalOnlyServer(t *testing.T, emulator string) *Server {
	t.Helper()
	cfg := &config.Config{TerminalEmulator: emulator}
	return NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
}

func TestOpenTerminalWindow(t *testing.T) {
	working, record := fakeTerminal(t, "exit 0")
	slow, _ := fakeTerminal(t, "exec sleep 1")
	failing, _ := fakeTerminal(t, "exit 1")
	const kitty = "kitty"
	tests := []struct {
		name     string
		emulator string
		commands map[string]string
		argv     []string
		want     string
		wantArgs []string
		wantErr  string
	}{
		{name: "the default emulator with a shell", commands: map[string]string{defaultTerminalEmulator: working}, want: defaultTerminalEmulator},
		{name: "the configured emulator", emulator: kitty, commands: map[string]string{kitty: working}, want: kitty},
		{name: "a command", commands: map[string]string{defaultTerminalEmulator: working}, argv: []string{"tool", "a b", "$(x)"},
			want: defaultTerminalEmulator, wantArgs: []string{"-e", "tool", "a b", "$(x)"}},
		{name: "Zellij is never used", commands: map[string]string{defaultTerminalEmulator: working, "zellij": failing}, want: defaultTerminalEmulator},
		{name: "an emulator that keeps running", commands: map[string]string{defaultTerminalEmulator: slow}, want: defaultTerminalEmulator},
		{name: "an emulator that is not installed", emulator: kitty, wantErr: `"kitty" not found in PATH`},
		{name: "an emulator that cannot be run", commands: map[string]string{defaultTerminalEmulator: "/nonexistent/ghostty"}, wantErr: "failed to open terminal"},
		{name: "an emulator that fails at once", commands: map[string]string{defaultTerminalEmulator: failing}, wantErr: "exit status 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Remove(record)
			useCommands(t, tt.commands)
			dir := resolvedTempDir(t)
			got, err := terminalOnlyServer(t, tt.emulator).openTerminalWindow(dir, tt.argv...)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("openTerminalWindow = %q, %v, want %q", got, err, tt.want)
			}
			if tt.commands[tt.want] != working {
				return
			}
			want := append([]string{dir, "--working-directory=" + dir}, tt.wantArgs...)
			if args := recorded(t, record); !slices.Equal(args, want) {
				t.Errorf("started with %q, want %q", args, want)
			}
		})
	}
}

// resolvedTempDir is a temporary directory as pwd -P spells it.
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeScript(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
