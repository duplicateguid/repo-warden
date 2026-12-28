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

	"udit.ca/arcanum/internal/plugin/plugintest"
)

func TestExecCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	tests := []struct {
		name    string
		binary  string
		args    []string
		wantErr bool
	}{
		{name: "success", binary: "sh", args: []string{"-c", "exit 0"}},
		{name: "failure", binary: "sh", args: []string{"-c", "exit 7"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := execCommand(tc.binary, tc.args, os.Environ())
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRunCommandAndRunGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	tests := []struct {
		name    string
		run     func() ([]byte, error)
		want    string
		wantErr bool
	}{
		{
			name: "run_command_success",
			run: func() ([]byte, error) {
				return runCommand(t.Context(), time.Minute, "sh", "-c", "printf arcanum")
			},
			want: "arcanum",
		},
		{
			name: "run_command_error",
			run: func() ([]byte, error) {
				return runCommand(t.Context(), time.Minute, "sh", "-c", "printf nope; exit 3")
			},
			want:    "nope",
			wantErr: true,
		},
		{
			name: "run_git_success",
			run: func() ([]byte, error) {
				out, err := runGit(t.Context(), "--version")
				return []byte(out), err
			},
			want: "git version",
		},
		{
			name: "run_git_error",
			run: func() ([]byte, error) {
				out, err := runGit(t.Context(), "--definitely-not-an-arcanum-option")
				return []byte(out), err
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.run()
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want != "" && !strings.Contains(string(out), tc.want) {
				t.Fatalf("output = %q, want substring %q", string(out), tc.want)
			}
		})
	}
}

func TestInstallFromSourceWithInjectedGit(t *testing.T) {
	tests := []struct {
		name       string
		branch     string
		wantBranch string
	}{
		{name: "default_branch", wantBranch: "main"},
		{name: "explicit_branch", branch: "feature", wantBranch: "feature"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setTestTempDir(t)
			pluginDir := t.TempDir()
			origGit := runGitFn
			t.Cleanup(func() { runGitFn = origGit })
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "--branch "+tc.wantBranch) {
					return "", fmt.Errorf("args %q missing branch %q", joined, tc.wantBranch)
				}
				cloneDest := args[len(args)-1]
				projectDir := filepath.Join(cloneDest, "projects", "source-rune")
				if err := os.MkdirAll(projectDir, 0o755); err != nil {
					return "", err
				}
				writeTestManifest(t, projectDir, "source-rune", "1.2.3")
				return "cloned", nil
			}

			got, err := Install(t.Context(), "source-rune", pluginDir, InstallOpts{FromSource: "owner/repo", Branch: tc.branch})
			if err != nil {
				t.Fatalf("Install() error: %v", err)
			}
			if got.Name != "source-rune" {
				t.Fatalf("Name = %q, want source-rune", got.Name)
			}
			if got.Source == nil || got.Source.Type != "git" || got.Source.Ref != tc.wantBranch {
				t.Fatalf("Source = %+v, want git ref %q", got.Source, tc.wantBranch)
			}
		})
	}
}

func TestInstallFromSourceErrorBranches(t *testing.T) {
	tests := []struct {
		name      string
		from      string
		cloneErr  error
		makeClone bool
	}{
		{name: "invalid_source", from: "not a source"},
		{name: "clone_error", from: "owner/repo", cloneErr: fmt.Errorf("clone failed")},
		{name: "missing_project", from: "owner/repo", makeClone: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setTestTempDir(t)
			origGit := runGitFn
			t.Cleanup(func() { runGitFn = origGit })
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				if tc.cloneErr != nil {
					return "", tc.cloneErr
				}
				if tc.makeClone {
					if err := os.MkdirAll(args[len(args)-1], 0o755); err != nil {
						return "", err
					}
				}
				return "cloned", nil
			}
			_, err := Install(t.Context(), "missing-rune", t.TempDir(), InstallOpts{FromSource: tc.from})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestReleaseInstallPathsWithInjectedCommands(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, pluginDir string)
	}{
		{
			name: "download_and_install_release",
			run: func(t *testing.T, pluginDir string) {
				t.Helper()
				stubRunCommandForReleaseTar(t, "release-rune", "1.0.0")
				got, err := Install(t.Context(), "o/r@v1", pluginDir, InstallOpts{})
				if err != nil {
					t.Fatalf("Install() error: %v", err)
				}
				if got.Name != "release-rune" || got.Source == nil || got.Source.Type != sourceTypeRelease {
					t.Fatalf("manifest = %+v", got)
				}
			},
		},
		{
			name: "install_from_release_falls_back_to_git",
			run: func(t *testing.T, pluginDir string) {
				t.Helper()
				origCmd, origGit := runCommandFn, runGitFn
				t.Cleanup(func() {
					runCommandFn = origCmd
					runGitFn = origGit
				})
				runCommandFn = func(context.Context, time.Duration, string, ...string) ([]byte, error) {
					return nil, fmt.Errorf("no release")
				}
				runGitFn = func(_ context.Context, args ...string) (string, error) {
					cloneDest := args[len(args)-1]
					if err := os.MkdirAll(cloneDest, 0o755); err != nil {
						return "", err
					}
					writeTestManifest(t, cloneDest, "legacy-rune", "1.0.0")
					return "cloned", nil
				}

				got, err := Install(t.Context(), "owner/repo@v1", pluginDir, InstallOpts{})
				if err != nil {
					t.Fatalf("Install() error: %v", err)
				}
				if got.Name != "legacy-rune" || got.Source == nil || got.Source.Type != "git" {
					t.Fatalf("manifest = %+v", got)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setTestTempDir(t)
			tc.run(t, t.TempDir())
		})
	}
}

func TestUpdateDispatchBranches(t *testing.T) {
	tests := []struct {
		name       string
		source     *SourceInfo
		setupMocks func(t *testing.T)
		wantSkip   bool
	}{
		{
			name:   "unknown_source_skips",
			source: &SourceInfo{Type: "archive"},
			setupMocks: func(t *testing.T) {
				t.Helper()
			},
			wantSkip: true,
		},
		{
			name:   "release_source_updates",
			source: &SourceInfo{Type: sourceTypeRelease, URL: "https://github.com/o/r.git"},
			setupMocks: func(t *testing.T) {
				t.Helper()
				stubRunCommandForReleaseTar(t, "dispatch-rune", "1.1.0")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setTestTempDir(t)
			pluginDir := t.TempDir()
			installed := filepath.Join(pluginDir, "dispatch-rune")
			if err := os.MkdirAll(installed, 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestManifest(t, installed, "dispatch-rune", "1.0.0")
			manifest, err := ParseManifest(filepath.Join(installed, ManifestFileName))
			if err != nil {
				t.Fatal(err)
			}
			manifest.Source = tc.source
			if err := plugintest.WriteManifest(filepath.Join(installed, ManifestFileName), manifest); err != nil {
				t.Fatal(err)
			}
			tc.setupMocks(t)

			got, err := Update(t.Context(), "dispatch-rune", pluginDir)
			if err != nil {
				t.Fatalf("Update() error: %v", err)
			}
			if got.Skipped != tc.wantSkip {
				t.Fatalf("Skipped = %v, want %v", got.Skipped, tc.wantSkip)
			}
		})
	}
}

func stubRunCommandForReleaseTar(t *testing.T, pluginName, version string) {
	t.Helper()
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	assetName := releaseAssetName(pluginName)
	runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
		switch name {
		case "gh":
			return []byte(assetName + " https://example.test/" + assetName + "\n"), nil
		case "curl":
			dest, err := curlOutputPath(args)
			if err != nil {
				return nil, err
			}
			writeReleaseTar(t, dest, pluginName, version)
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected command %q", name)
		}
	}
}

func writeReleaseTar(t *testing.T, path, pluginName, version string) {
	t.Helper()
	manifest := "apiVersion: arcanum.dev/v1\n" +
		"name: " + pluginName + "\n" +
		"version: " + version + "\n" +
		"shortDescription: Test release\n" +
		"command: " + pluginName + "\n" +
		"examples:\n" +
		"  - \"arc " + pluginName + "\"\n"
	writeTarGz(t, path, []tarEntry{
		{name: ManifestFileName, body: manifest, mode: 0o644},
		{name: pluginName, body: "#!/bin/sh\nexit 0\n", mode: 0o755},
	})
}

func releaseAssetName(pluginName string) string {
	return "arc-rune-" + pluginName + "-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
}

func curlOutputPath(args []string) (string, error) {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "-o" {
			return args[i+1], nil
		}
	}
	return "", fmt.Errorf("curl args missing -o: %v", args)
}

func setTestTempDir(t *testing.T) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tmp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", dir)
}
