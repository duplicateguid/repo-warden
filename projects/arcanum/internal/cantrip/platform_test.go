package cantrip

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

func TestClipboardCommand_NonEmpty(t *testing.T) {
	cmd := ClipboardCommand()
	if cmd == "" {
		t.Error("ClipboardCommand() returned empty string")
	}
}

func TestOpenCommand_NonEmpty(t *testing.T) {
	cmd := OpenCommand()
	if cmd == "" {
		t.Error("OpenCommand() returned empty string")
	}
}

func TestClipboardCommand_Linux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only test")
	}
	cmd := ClipboardCommand()
	// Must be one of the known Linux clipboard commands
	valid := []string{"wl-copy", "xclip", "xsel"}
	found := false
	for _, v := range valid {
		if strings.Contains(cmd, v) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("ClipboardCommand() = %q, expected one of %v", cmd, valid)
	}
}

func TestClipboardCommand_LinuxPathPriority(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only PATH priority test")
	}
	tests := []struct {
		name string
		bins []string
		want string
	}{
		{name: "wayland first", bins: []string{"wl-copy", "xclip", "xsel"}, want: "wl-copy"},
		{name: "xclip second", bins: []string{"xclip", "xsel"}, want: xclipClipboardCmd},
		{name: "xsel third", bins: []string{"xsel"}, want: "xsel --clipboard --input"},
		{name: "fallback", bins: nil, want: xclipClipboardCmd},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			binDir := t.TempDir()
			for _, bin := range tc.bins {
				path := filepath.Join(binDir, bin)
				if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", binDir)
			if got := ClipboardCommand(); got != tc.want {
				t.Fatalf("ClipboardCommand() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOpenCommand_Linux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only test")
	}
	cmd := OpenCommand()
	if cmd != "xdg-open" {
		t.Errorf("OpenCommand() = %q, want %q", cmd, "xdg-open")
	}
}

func TestCommandExists(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		createFile bool
		want       bool
	}{
		{name: "command is on path", command: "arc-test-command", createFile: true, want: true},
		{name: "command is missing", command: "arc-missing-command", createFile: false, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binDir := t.TempDir()
			if tt.createFile {
				path := filepath.Join(binDir, tt.command)
				if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", binDir)

			if got := commandExists(tt.command); got != tt.want {
				t.Errorf("commandExists(%q) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}

func TestExpand_Clipboard(t *testing.T) {
	got := Expand("echo hi | {clipboard}", TemplateVars{})
	clip := ClipboardCommand()
	want := "echo hi | " + clip
	if got != want {
		t.Errorf("Expand clipboard: got %q, want %q", got, want)
	}
}

func TestExpand_Open(t *testing.T) {
	got := Expand("{open} https://example.com", TemplateVars{})
	open := OpenCommand()
	want := open + " https://example.com"
	if got != want {
		t.Errorf("Expand open: got %q, want %q", got, want)
	}
}

func TestOpenCommandFor(t *testing.T) {
	tests := []struct {
		goos string
		want string
	}{
		{goos: platform.Darwin, want: "open"},
		{goos: platform.Linux, want: "xdg-open"},
		{goos: "freebsd", want: "xdg-open"},
	}

	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			if got := OpenCommandFor(tc.goos); got != tc.want {
				t.Errorf("OpenCommandFor(%q) = %q, want %q", tc.goos, got, tc.want)
			}
		})
	}
}
