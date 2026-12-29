package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCloneRepoUsesInjectedGit(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		runErr  error
		wantArg string
		wantErr bool
	}{
		{name: "without ref", wantArg: "clone --depth 1 -- https://github.com/o/r dest"},
		{name: "with ref", ref: "v1.2.3", wantArg: "clone --depth 1 --branch v1.2.3 -- https://github.com/o/r dest"},
		{name: "git error", runErr: fmt.Errorf("boom"), wantArg: "clone --depth 1 -- https://github.com/o/r dest", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runGitFn
			t.Cleanup(func() { runGitFn = orig })
			var got string
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				got = strings.Join(args, " ")
				return "", tc.runErr
			}
			err := cloneRepo(t.Context(), "https://github.com/o/r", tc.ref, "dest")
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantArg {
				t.Fatalf("args = %q, want %q", got, tc.wantArg)
			}
		})
	}
}

func TestFetchReleaseAssetUsesGitHubCLIOutput(t *testing.T) {
	expectedName := "arc-rune-demo-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	tests := []struct {
		name       string
		tag        string
		pluginName string
		output     string
		runErr     error
		wantURL    string
		wantErr    bool
	}{
		{name: "latest release", output: expectedName + " https://example.test/asset.tgz\n", wantURL: "https://example.test/asset.tgz"},
		{name: "tagged release", tag: "v1.0.0", output: expectedName + " https://example.test/tag.tgz\n", wantURL: "https://example.test/tag.tgz"},
		{name: "plugin scoped release", pluginName: "demo", output: expectedName + " https://example.test/plugin.tgz\n", wantURL: "https://example.test/plugin.tgz"},
		{name: "command error", runErr: fmt.Errorf("gh failed"), wantErr: true},
		{name: "no matching asset", output: "notes.txt https://example.test/notes.txt\n", wantErr: true},
		{name: "malformed line skipped", output: "bad-line\n" + expectedName + " https://example.test/good.tgz\n", wantURL: "https://example.test/good.tgz"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runCommandFn
			t.Cleanup(func() { runCommandFn = orig })
			runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if name != "gh" {
					t.Fatalf("command = %q, want gh", name)
				}
				return []byte(tc.output), tc.runErr
			}
			url, asset, err := fetchReleaseAsset(t.Context(), runeKind, "owner", "repo", tc.tag, tc.pluginName)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantURL != "" && url != tc.wantURL {
				t.Fatalf("url = %q, want %q", url, tc.wantURL)
			}
			if tc.wantURL != "" && asset != expectedName {
				t.Fatalf("asset = %q, want %q", asset, expectedName)
			}
		})
	}
}

func TestDownloadFileUsesCurl(t *testing.T) {
	tests := []struct {
		name    string
		runErr  error
		wantErr bool
	}{
		{name: "success"},
		{name: "error", runErr: fmt.Errorf("curl failed"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runCommandFn
			t.Cleanup(func() { runCommandFn = orig })
			runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if name != "curl" {
					t.Fatalf("command = %q, want curl", name)
				}
				got := strings.Join(args, " ")
				if !strings.Contains(got, "https://example.test/a.tgz") {
					t.Fatalf("args = %q, want URL", got)
				}
				return []byte("curl output"), tc.runErr
			}
			err := downloadFile(t.Context(), "https://example.test/a.tgz", filepath.Join(t.TempDir(), "a.tgz"))
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestIsLocalPath(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"./path", true},
		{"/absolute/path", true},
		{"~/path", true},
		{"org/repo", false},
		{"name", false},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := isLocalPath(tc.input)
			if got != tc.want {
				t.Errorf("isLocalPath(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseSource(t *testing.T) {
	tests := []struct {
		input   string
		wantURL string
		wantRef string
		wantErr bool
	}{
		{"org/repo", "https://github.com/org/repo.git", "", false},
		{"org/repo@v1.0", "https://github.com/org/repo.git", "v1.0", false},
		{"https://github.com/org/repo.git", "https://github.com/org/repo.git", "", false},
		{"https://github.com/org/repo.git@v2.0", "https://github.com/org/repo.git", "v2.0", false},
		{"git@github.com:org/repo.git", "git@github.com:org/repo.git", "", false},
		{"", "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			url, ref, err := parseSource(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if url != tc.wantURL {
				t.Errorf("url = %q, want %q", url, tc.wantURL)
			}
			if ref != tc.wantRef {
				t.Errorf("ref = %q, want %q", ref, tc.wantRef)
			}
		})
	}
}

func TestExpandTilde(t *testing.T) {
	home, _ := os.UserHomeDir()

	tests := []struct {
		input string
		want  string
	}{
		{"~/foo", filepath.Join(home, "foo")},
		{"~", home},
		{"/absolute", "/absolute"},
		{"relative", "relative"},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := expandTilde(tc.input)
			if got != tc.want {
				t.Errorf("expandTilde(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
