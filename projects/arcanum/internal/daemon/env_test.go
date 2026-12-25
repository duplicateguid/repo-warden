package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveEnvDeps() func() {
	savedEnvironFn := environFn
	savedMkdirAllFn := mkdirAllFn
	savedWriteFileFn := writeFileFn
	return func() {
		environFn = savedEnvironFn
		mkdirAllFn = savedMkdirAllFn
		writeFileFn = savedWriteFileFn
	}
}

func TestEnvFilePath(t *testing.T) {
	got := EnvFilePath("/home/alice")
	want := "/home/alice/.config/arcanum/daemon.env"
	if got != want {
		t.Errorf("EnvFilePath() = %q, want %q", got, want)
	}
}

func TestCaptureEnv(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		t.Cleanup(saveEnvDeps())

		environFn = func() []string {
			return []string{
				"HOME=/home/testuser",
				"PATH=/usr/bin:/usr/local/bin",
				"KUBECONFIG=/home/testuser/.kube/config",
				"DOCKER_HOST=unix:///var/run/docker.sock",
				"REGISTRY_USERNAME=testuser",
			}
		}

		tmpDir := t.TempDir()
		var writtenPath string
		var writtenContent string
		mkdirAllFn = func(path string, perm os.FileMode) error { return nil }
		writeFileFn = func(name string, data []byte, perm os.FileMode) error {
			writtenPath = name
			writtenContent = string(data)
			return nil
		}

		path, err := CaptureEnv(tmpDir)
		if err != nil {
			t.Fatalf("CaptureEnv() unexpected error: %v", err)
		}

		wantPath := filepath.Join(tmpDir, ".config", "arcanum", "daemon.env")
		if path != wantPath {
			t.Errorf("CaptureEnv() path = %q, want %q", path, wantPath)
		}
		if writtenPath != wantPath {
			t.Errorf("written path = %q, want %q", writtenPath, wantPath)
		}

		// All provided vars should be in the output
		for _, key := range []string{"HOME", "PATH", "KUBECONFIG", "DOCKER_HOST", "REGISTRY_USERNAME"} {
			if !strings.Contains(writtenContent, key+"=") {
				t.Errorf("env file missing %q", key)
			}
		}

		// Should have the comment header
		if !strings.HasPrefix(writtenContent, "# Captured by") {
			t.Error("env file missing comment header")
		}

		// Values should be quoted
		if !strings.Contains(writtenContent, `HOME="/home/testuser"`) {
			t.Errorf("env file values should be quoted, got:\n%s", writtenContent)
		}
	})

	t.Run("skips_transient_vars", func(t *testing.T) {
		t.Cleanup(saveEnvDeps())

		environFn = func() []string {
			return []string{
				"HOME=/home/testuser",
				"SHLVL=2",
				"PWD=/tmp",
				"OLDPWD=/home",
				"TERM=xterm-256color",
				"SSH_CLIENT=10.0.0.1 55555 22",
				"SSH_CONNECTION=10.0.0.1 55555 10.0.0.2 22",
				"SSH_TTY=/dev/pts/0",
				"INVOCATION_ID=abc123",
				"MANAGERPID=1",
				"JOURNAL_STREAM=8:12345",
				"COLUMNS=120",
				"LINES=40",
				"WINDOWID=12345",
				"_=/usr/bin/env",
				"BASH_FUNC_foo%%=() { echo hi; }",
			}
		}

		mkdirAllFn = func(path string, perm os.FileMode) error { return nil }
		var writtenContent string
		writeFileFn = func(name string, data []byte, perm os.FileMode) error {
			writtenContent = string(data)
			return nil
		}

		_, err := CaptureEnv(t.TempDir())
		if err != nil {
			t.Fatalf("CaptureEnv() unexpected error: %v", err)
		}

		skipped := []string{
			"SHLVL=", "PWD=", "OLDPWD=", "TERM=", "SSH_CLIENT=",
			"SSH_CONNECTION=", "SSH_TTY=", "INVOCATION_ID=",
			"MANAGERPID=", "JOURNAL_STREAM=", "COLUMNS=", "LINES=",
			"WINDOWID=", "_=", "BASH_FUNC_",
		}
		for _, prefix := range skipped {
			if strings.Contains(writtenContent, "\n"+prefix) {
				t.Errorf("env file should not contain %q", prefix)
			}
		}

		// HOME should still be present
		if !strings.Contains(writtenContent, "HOME=") {
			t.Error("env file should contain HOME")
		}
	})

	t.Run("skips_multiline_values", func(t *testing.T) {
		t.Cleanup(saveEnvDeps())

		environFn = func() []string {
			return []string{
				"GOOD=simple",
				"BAD=line1\nline2",
				"ALSO_BAD=has\rcarriage",
			}
		}

		mkdirAllFn = func(path string, perm os.FileMode) error { return nil }
		var writtenContent string
		writeFileFn = func(name string, data []byte, perm os.FileMode) error {
			writtenContent = string(data)
			return nil
		}

		_, err := CaptureEnv(t.TempDir())
		if err != nil {
			t.Fatalf("CaptureEnv() unexpected error: %v", err)
		}

		if !strings.Contains(writtenContent, "GOOD=") {
			t.Error("should contain GOOD")
		}
		if strings.Contains(writtenContent, "BAD=") {
			t.Error("should not contain BAD (multiline)")
		}
		if strings.Contains(writtenContent, "ALSO_BAD=") {
			t.Error("should not contain ALSO_BAD (carriage return)")
		}
	})

	t.Run("mkdir_error", func(t *testing.T) {
		t.Cleanup(saveEnvDeps())
		environFn = func() []string { return []string{"A=1"} }
		mkdirAllFn = func(path string, perm os.FileMode) error {
			return os.ErrPermission
		}

		_, err := CaptureEnv("/tmp/test")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "creating env dir") {
			t.Errorf("error = %q, want containing 'creating env dir'", err)
		}
	})

	t.Run("write_error", func(t *testing.T) {
		t.Cleanup(saveEnvDeps())
		environFn = func() []string { return []string{"A=1"} }
		mkdirAllFn = func(path string, perm os.FileMode) error { return nil }
		writeFileFn = func(name string, data []byte, perm os.FileMode) error {
			return os.ErrPermission
		}

		_, err := CaptureEnv("/tmp/test")
		if err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(err.Error(), "writing env file") {
			t.Errorf("error = %q, want containing 'writing env file'", err)
		}
	})
}

func TestShouldSkipEnvVar(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"HOME", false},
		{"PATH", false},
		{"KUBECONFIG", false},
		{"_", true},
		{"SHLVL", true},
		{"PWD", true},
		{"TERM", true},
		{"SSH_CLIENT", true},
		{"INVOCATION_ID", true},
		{"BASH_FUNC_foo%%", true},
		{"BASH_FUNC_", true},
		{"DOCKER_HOST", false},
		{"REGISTRY_USERNAME", false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := shouldSkipEnvVar(tt.key); got != tt.want {
				t.Errorf("shouldSkipEnvVar(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestQuoteEnvValue(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"simple", "hello", `"hello"`},
		{"spaces", "hello world", `"hello world"`},
		{"quotes", `say "hi"`, `"say \"hi\""`},
		{"backslash", `path\to\file`, `"path\\to\\file"`},
		{"mixed", `a\"b`, `"a\\\"b"`},
		{"empty", "", `""`},
		{"dollar", "$HOME", `"$HOME"`},
		{"equals", "key=value", `"key=value"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteEnvValue(tt.in); got != tt.want {
				t.Errorf("quoteEnvValue(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
