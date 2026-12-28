package security

import (
	"testing"
)

func TestRunCommand(t *testing.T) {
	tests := []struct {
		name    string
		cmd     string
		wantErr bool
		wantOut string
	}{
		{
			name:    "simple echo",
			cmd:     "echo hello",
			wantErr: false,
			wantOut: "hello",
		},
		{
			name:    "failing command",
			cmd:     "exit 1",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := runCommand(t.Context(), dir, tc.cmd, 10*1e9)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantOut != "" && out != tc.wantOut {
				t.Fatalf("output: got %q, want %q", out, tc.wantOut)
			}
		})
	}
}
