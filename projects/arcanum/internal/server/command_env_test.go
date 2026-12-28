package server

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLookPathExpanded(t *testing.T) {
	// Create a temp-like dir in the project for a fake executable.
	dir := filepath.Join(os.TempDir(), "arcanum-test-lookpath")
	os.MkdirAll(dir, 0o755)
	fakeBin := filepath.Join(dir, "fakecmd")
	os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755)
	t.Cleanup(func() { os.RemoveAll(dir) })

	tests := []struct {
		name    string
		cmd     string
		pathEnv string
		wantErr bool
	}{
		{"found", "fakecmd", dir, false},
		{"not_found", "nonexistent-xyz", dir, true},
		{"empty_path", "fakecmd", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := lookPathExpandedImpl(tt.cmd, tt.pathEnv)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error, got nil")
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if p != fakeBin {
					t.Fatalf("want %q, got %q", fakeBin, p)
				}
			}
		})
	}
}

func TestBuildExpandedPath(t *testing.T) {
	p := buildExpandedPath()
	if p == "" {
		t.Fatal("buildExpandedPath returned empty string")
	}
	// Should contain the system PATH.
	sysPath := os.Getenv("PATH")
	if sysPath != "" && !strings.Contains(p, sysPath) {
		t.Fatal("expanded path should contain system PATH")
	}
}

// Entries must be joined with the platform delimiter. Using ":" on Windows
// would both mismatch the OS and collide with the drive letter in every
// absolute path, leaving natively installed tools undiscoverable.
func TestBuildExpandedPathUsesPlatformDelimiter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// A HOME-based extra directory is required for a delimiter to appear.
	extra := filepath.Join(home, "bin")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join("/usr", "bin"))

	got := buildExpandedPath()
	sep := string(os.PathListSeparator)
	parts := strings.Split(got, sep)

	// The home-based directory leads and the inherited PATH trails, whatever
	// system directories happen to exist on the host in between.
	if len(parts) < 2 || parts[0] != extra {
		t.Fatalf("buildExpandedPath() = %q, want it to start with %q", got, extra)
	}
	if parts[len(parts)-1] != filepath.Join("/usr", "bin") {
		t.Fatalf("buildExpandedPath() = %q, want it to end with the inherited PATH", got)
	}
	for _, p := range parts {
		if p == "" {
			t.Fatalf("buildExpandedPath() = %q, want no empty entries", got)
		}
	}
}

// The home-relative directories must be discovered on Windows too, where HOME
// is normally unset and USERPROFILE carries the home directory. The lookup is
// injected so both the success and failure paths run on every host, including
// the Linux CI where os.UserHomeDir ignores USERPROFILE.
func TestBuildExpandedPathHomeLookup(t *testing.T) {
	home := t.TempDir()
	extra := filepath.Join(home, "bin")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		lookup  func() (string, error)
		homeEnv string
		want    bool
	}{
		{
			name:   "lookup succeeds",
			lookup: func() (string, error) { return home, nil },
			want:   true,
		},
		{
			name:    "lookup fails and HOME is set",
			lookup:  func() (string, error) { return "", errors.New("no home") },
			homeEnv: home,
			want:    true,
		},
		{
			name:   "lookup fails and HOME is empty",
			lookup: func() (string, error) { return "", errors.New("no home") },
			want:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", tc.homeEnv)
			original := userHomeDirFn
			userHomeDirFn = tc.lookup
			t.Cleanup(func() { userHomeDirFn = original })

			if got := strings.Contains(buildExpandedPath(), extra); got != tc.want {
				t.Fatalf("buildExpandedPath() contains %q = %v, want %v", extra, got, tc.want)
			}
		})
	}
}

// Windows exposes tools as gh.exe, kubectl.exe and so on. Probing only the
// extensionless name reports every native install as missing.
func TestLookPathExpandedAppliesPathExt(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		pathext string
		files   []string
		want    string
		wantErr bool
	}{
		{
			name:  "windows finds the exe",
			goos:  "windows",
			files: []string{filepath.Join("dir", "gh.exe")},
			want:  filepath.Join("dir", "gh.EXE"),
		},
		{
			name:    "windows honours a custom PATHEXT",
			goos:    "windows",
			pathext: ".PS1;.CMD",
			files:   []string{filepath.Join("dir", "gh.cmd")},
			want:    filepath.Join("dir", "gh.CMD"),
		},
		{
			name:    "windows tolerates extensions without a dot",
			goos:    "windows",
			pathext: "EXE",
			files:   []string{filepath.Join("dir", "gh.exe")},
			want:    filepath.Join("dir", "gh.EXE"),
		},
		{
			name:  "windows still matches an extensionless file",
			goos:  "windows",
			files: []string{filepath.Join("dir", "gh")},
			want:  filepath.Join("dir", "gh"),
		},
		{
			name:    "windows reports a genuinely missing tool",
			goos:    "windows",
			files:   nil,
			wantErr: true,
		},
		{
			name:    "posix ignores PATHEXT",
			goos:    "linux",
			pathext: ".EXE",
			files:   []string{filepath.Join("dir", "gh.exe")},
			wantErr: true,
		},
		{
			name:  "posix finds the bare name",
			goos:  "linux",
			files: []string{filepath.Join("dir", "gh")},
			want:  filepath.Join("dir", "gh"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isFile := func(name string) bool {
				// Windows paths are case-insensitive, and PATHEXT is
				// conventionally uppercase while files on disk are not.
				return slices.ContainsFunc(tc.files, func(f string) bool {
					return strings.EqualFold(f, name)
				})
			}
			got, err := lookPathExpanded("gh", "dir", tc.goos, tc.pathext, isFile)
			if (err != nil) != tc.wantErr {
				t.Fatalf("lookPathExpanded() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("lookPathExpanded() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildCmdEnv(t *testing.T) {
	env := buildCmdEnv("/usr/bin:/usr/local/bin")
	found := false
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=/usr/bin:/usr/local/bin") {
			found = true
		}
	}
	if !found {
		t.Fatal("buildCmdEnv should include the expanded PATH")
	}
}

func TestBuildCmdEnv_EmptyHome(t *testing.T) {
	saved := os.Getenv("HOME")
	os.Setenv("HOME", "")
	t.Cleanup(func() { os.Setenv("HOME", saved) })

	env := buildCmdEnv("/usr/bin")
	if len(env) == 0 {
		t.Fatal("expected non-empty env")
	}
}

const staleZellijSession = "ZELLIJ_SESSION_NAME=long-gone"

func TestWithoutZellijEnv(t *testing.T) {
	got := withoutZellijEnv([]string{"HOME=/home/u", "ZELLIJ=0", staleZellijSession, "ZELLIJ_PANE_ID=3", "SHELL=/bin/sh"})
	if want := "HOME=/home/u,SHELL=/bin/sh"; strings.Join(got, ",") != want {
		t.Errorf("withoutZellijEnv() = %v, want %s", got, want)
	}
}

func TestBuildCmdEnv_DropsInheritedZellijSession(t *testing.T) {
	t.Setenv("ZELLIJ_SESSION_NAME", "long-gone")
	for _, entry := range buildCmdEnv("/usr/bin") {
		if entry == staleZellijSession {
			t.Fatalf("buildCmdEnv kept %q", entry)
		}
	}
}
