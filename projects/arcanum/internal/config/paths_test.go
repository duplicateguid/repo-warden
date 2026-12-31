package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// defaultConfigPath tests
// ---------------------------------------------------------------------------

func TestDefaultConfigPath(t *testing.T) {
	// With XDG_CONFIG_HOME set.
	t.Run("with XDG_CONFIG_HOME", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", dir)
		got := defaultConfigPath()
		want := filepath.Join(dir, "arcanum", "config.yaml")
		if got != want {
			t.Errorf("defaultConfigPath() = %q, want %q", got, want)
		}
	})

	// Without XDG_CONFIG_HOME — falls back to ~/.config.
	t.Run("without XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		got := defaultConfigPath()
		if !strings.HasSuffix(got, filepath.Join(".config", "arcanum", "config.yaml")) {
			t.Errorf("defaultConfigPath() = %q, expected suffix .config/arcanum/config.yaml", got)
		}
	})
}

func TestTLSDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got := TLSDir()
	want := filepath.Join(dir, "arcanum", "tls")
	if got != want {
		t.Errorf("TLSDir() = %q, want %q", got, want)
	}
}

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"~", home},
		{"~/Git", filepath.Join(home, "Git")},
		{"  /abs/path/ ", "/abs/path"},
		{"/abs/~/kept", "/abs/~/kept"},
	}
	for _, tt := range tests {
		if got := ExpandPath(tt.in); got != tt.want {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestJobsDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	want := filepath.Join(dir, "arcanum", "jobs")
	if got := JobsDir(); got != want {
		t.Errorf("JobsDir() = %q, want %q", got, want)
	}
}
