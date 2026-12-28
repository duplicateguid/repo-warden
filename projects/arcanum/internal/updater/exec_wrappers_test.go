package updater

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDefaultRunCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	out, err := defaultRunCommand(t.Context(), time.Minute, "sh", "-c", "printf arcanum")
	if err != nil {
		t.Fatalf("defaultRunCommand() error = %v", err)
	}
	if string(out) != "arcanum" {
		t.Fatalf("defaultRunCommand() output = %q, want arcanum", string(out))
	}
}

func TestDefaultRunCommandPassthrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "success", args: []string{"-c", "exit 0"}},
		{name: "failure", args: []string{"-c", "printf nope >&2; exit 7"}, wantErr: "exit status 7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := defaultRunCommandPassthrough(t.Context(), "sh", tt.args...)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("defaultRunCommandPassthrough() error = %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("defaultRunCommandPassthrough() error = nil, want %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}
