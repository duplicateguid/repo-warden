package daemon

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

// The real isActiveFn runs against a stand-in systemctl that records its call.
func TestIsActiveRunsSystemctlOnlyWithServiceManagement(t *testing.T) {
	tests := []struct {
		goos string
		want bool
	}{
		{goos: platform.Linux, want: true},
		{goos: platform.Darwin, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "called")
			script := "#!/bin/sh\n: > '" + marker + "'\n"
			if err := os.WriteFile(filepath.Join(dir, "systemctl"), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)

			saved := capabilitiesFn
			t.Cleanup(func() { capabilitiesFn = saved })
			capabilitiesFn = func() platform.Capabilities { return platform.For(tc.goos) }

			if got := IsActive(); got != tc.want {
				t.Errorf("IsActive() = %v, want %v", got, tc.want)
			}
			_, err := os.Stat(marker)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			if called := err == nil; called != tc.want {
				t.Errorf("systemctl called = %v, want %v", called, tc.want)
			}
		})
	}
}
