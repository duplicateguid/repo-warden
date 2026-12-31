package shellenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Names no system profile sets.
const (
	setVar   = "ARCANUM_TEST_SET"
	unsetVar = "ARCANUM_TEST_UNSET"
)

func TestLoginVars(t *testing.T) {
	tests := []struct {
		name, shell string
		want        []string
		wantErr     error
	}{
		{name: "from the profile", want: []string{"", "a b $(x)"}},
		{name: "a shell that prints nothing", shell: "#!/bin/sh\nexit 0\n", wantErr: errNoLoginVars},
		{name: "a shell that hangs", shell: "#!/bin/sh\nexec sleep 60\n", wantErr: context.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			writeFile(t, filepath.Join(home, ".bash_profile"), "echo welcome\nexport "+setVar+"='a b $(x)'\n")
			shell, timeout := "bash", 30*time.Second
			if tt.shell != "" {
				shell = filepath.Join(home, "shell")
				writeFile(t, shell, tt.shell)
			}
			if errors.Is(tt.wantErr, context.DeadlineExceeded) {
				timeout = 50 * time.Millisecond
			}
			t.Setenv("SHELL", shell)
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()

			got, err := LoginVars(ctx, unsetVar, setVar)
			if !errors.Is(err, tt.wantErr) || !slices.Equal(got, tt.want) {
				t.Errorf("LoginVars() = %q, %v, want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestLoginShell(t *testing.T) {
	tests := []struct{ name, goos, shell, want string }{
		{"the user's", "linux", "/usr/bin/zsh", "/usr/bin/zsh"},
		{"unknown", "linux", "", Path()},
		{"Windows", "windows", "/usr/bin/bash", Path()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := loginShell(tt.goos, func(string) string { return tt.shell }); got != tt.want {
				t.Errorf("loginShell() = %q, want %q", got, tt.want)
			}
		})
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}
