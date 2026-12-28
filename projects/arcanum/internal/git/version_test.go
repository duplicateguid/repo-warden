package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultResolveRepoVersionReadsFile(t *testing.T) {
	dir := t.TempDir()
	versionPath := filepath.Join(dir, versionFileName)
	data := []byte("major: 1\nminor: 2\npatch: 3\n")
	if err := os.WriteFile(versionPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultResolveRepoVersion(t.Context(), dir); got != "1.2.3" {
		t.Fatalf("defaultResolveRepoVersion() = %q, want 1.2.3", got)
	}
}

func TestVersionFromFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"valid", "major: 1\nminor: 2\npatch: 3\n", "1.2.3"},
		{"zeros", "major: 0\nminor: 0\npatch: 0\n", "0.0.0"},
		{"missing patch", "major: 1\nminor: 2\n", ""},
		{"empty", "", ""},
		{"invalid yaml", "major: : :\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, versionFileName)
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatalf("writing version.yaml: %v", err)
			}
			if got := versionFromFile(path); got != tt.want {
				t.Errorf("versionFromFile() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVersionFromFile_Missing(t *testing.T) {
	if got := versionFromFile(filepath.Join(t.TempDir(), "nope.yaml")); got != "" {
		t.Errorf("versionFromFile(missing) = %q, want empty", got)
	}
}

func TestResolveRepoVersion_CachesByMtime(t *testing.T) {
	versionCacheMu.Lock()
	versionCache = map[string]versionCacheEntry{}
	versionCacheMu.Unlock()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, versionFileName), []byte("major: 1\nminor: 0\npatch: 0\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	calls := 0
	orig := VersionResolverFunc
	VersionResolverFunc = func(context.Context, string) string {
		calls++
		return "resolved"
	}
	t.Cleanup(func() { VersionResolverFunc = orig })

	if got := resolveRepoVersion(t.Context(), dir); got != "resolved" {
		t.Fatalf("resolveRepoVersion() = %q, want resolved", got)
	}
	if got := resolveRepoVersion(t.Context(), dir); got != "resolved" {
		t.Fatalf("cached resolveRepoVersion() = %q, want resolved", got)
	}
	if calls != 1 {
		t.Errorf("resolver called %d times, want 1 (cached)", calls)
	}
}

func TestDefaultResolveRepoVersion_FileFirst(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, versionFileName), []byte("major: 2\nminor: 5\npatch: 1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := defaultResolveRepoVersion(t.Context(), dir); got != "2.5.1" {
		t.Errorf("defaultResolveRepoVersion() = %q, want 2.5.1", got)
	}
}

func TestVersionFromGolem(t *testing.T) {
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name   string
		ctx    context.Context
		script string
		want   string
	}{
		{name: "answers", ctx: t.Context(), script: "echo ' 1.2.3 '", want: "1.2.3"},
		{name: "fails", ctx: t.Context(), script: "echo 1.2.3; exit 1"},
		{name: "stopped", ctx: ended, script: "echo 1.2.3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "gol"), []byte("#!/bin/sh\n"+tt.script+"\n"), 0o755); err != nil { //nolint:gosec // it has to be executable
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			// No version.yaml, so that the fallback is reached.
			if got := defaultResolveRepoVersion(tt.ctx, t.TempDir()); got != tt.want {
				t.Errorf("version = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestResolveRepoVersion_InterruptedIsNotCached checks that a repository whose
// version could not be asked for in time is asked again.
func TestResolveRepoVersion_InterruptedIsNotCached(t *testing.T) {
	repo := t.TempDir()
	old := VersionResolverFunc
	t.Cleanup(func() { VersionResolverFunc = old })
	VersionResolverFunc = func(ctx context.Context, _ string) string {
		if ctx.Err() != nil {
			return ""
		}
		return "1.2.3"
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got := resolveRepoVersion(ended, repo); got != "" {
		t.Errorf("version of an interrupted read = %q", got)
	}
	if got := resolveRepoVersion(t.Context(), repo); got != "1.2.3" {
		t.Errorf("version = %q, want the interrupted read forgotten", got)
	}
}
