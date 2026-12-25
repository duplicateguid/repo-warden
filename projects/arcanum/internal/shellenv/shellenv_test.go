package shellenv

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// envFor builds a getenv stub from a map, returning "" for anything unset.
func envFor(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// existsFor builds an exists stub that reports true only for the given paths.
func existsFor(paths ...string) func(string) bool {
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[p] = true
	}
	return func(name string) bool { return set[name] }
}

func gitBash(root string) string { return filepath.Join(root, gitBashSuffix) }

// The full Windows environment, so a case can prove precedence by making an
// earlier root's candidate absent rather than by unsetting the variable.
var fullWindowsEnv = map[string]string{
	"ProgramFiles":      `C:\Program Files`,
	"ProgramFiles(x86)": `C:\Program Files (x86)`,
	"LOCALAPPDATA":      `C:\Users\dev\AppData\Local`,
}

func TestResolve(t *testing.T) {
	localAppDataRoot := filepath.Join(`C:\Users\dev\AppData\Local`, "Programs")

	tests := []struct {
		name     string
		goos     string
		gitPath  string
		execPath string
		env      map[string]string
		exists   []string
		want     string
	}{
		{
			name: "linux always uses the bare name",
			goos: "linux",
			env:  fullWindowsEnv,
			// Even with Git Bash present, a non-Windows host must not pick it.
			exists: []string{gitBash(`C:\Program Files`)},
			want:   "bash",
		},
		{
			name:   "darwin always uses the bare name",
			goos:   "darwin",
			env:    fullWindowsEnv,
			exists: []string{gitBash(`C:\Program Files`)},
			want:   "bash",
		},
		{
			name:   "windows finds Git Bash under ProgramFiles",
			goos:   "windows",
			env:    fullWindowsEnv,
			exists: []string{gitBash(`C:\Program Files`)},
			want:   gitBash(`C:\Program Files`),
		},
		{
			name:   "windows falls through to ProgramFiles(x86)",
			goos:   "windows",
			env:    fullWindowsEnv,
			exists: []string{gitBash(`C:\Program Files (x86)`)},
			want:   gitBash(`C:\Program Files (x86)`),
		},
		{
			name:   "windows falls through to a per-user install under LOCALAPPDATA",
			goos:   "windows",
			env:    fullWindowsEnv,
			exists: []string{gitBash(localAppDataRoot)},
			want:   gitBash(localAppDataRoot),
		},
		{
			name: "windows prefers the earliest matching root",
			goos: "windows",
			env:  fullWindowsEnv,
			exists: []string{
				gitBash(`C:\Program Files`),
				gitBash(`C:\Program Files (x86)`),
				gitBash(localAppDataRoot),
			},
			want: gitBash(`C:\Program Files`),
		},
		{
			name:   "windows with no Git Bash installed falls back to the bare name",
			goos:   "windows",
			env:    fullWindowsEnv,
			exists: nil,
			want:   "bash",
		},
		{
			name:    "windows prefers the bash beside the git on PATH",
			goos:    "windows",
			env:     fullWindowsEnv,
			gitPath: filepath.Join("D:/portable/Git/cmd", "git.exe"),
			// The well-known root also matches, proving PATH wins over it.
			exists: []string{filepath.Join("D:/portable/Git/bin", "bash.exe"), gitBash(`C:\Program Files`)},
			want:   filepath.Join("D:/portable/Git/bin", "bash.exe"),
		},
		{
			name:    "windows finds bash beside a git in the same directory",
			goos:    "windows",
			env:     nil,
			gitPath: filepath.Join("D:/portable/Git/bin", "git.exe"),
			exists:  []string{filepath.Join("D:/portable/Git/bin", "bash.exe")},
			want:    filepath.Join("D:/portable/Git/bin", "bash.exe"),
		},
		{
			name:    "windows ignores a git with no bash beside it",
			goos:    "windows",
			env:     fullWindowsEnv,
			gitPath: filepath.Join("C:/some/other", "git.exe"),
			exists:  []string{gitBash(`C:\Program Files`)},
			want:    gitBash(`C:\Program Files`),
		},
		{
			name:    "posix ignores the git on PATH",
			goos:    "linux",
			gitPath: `/usr/bin/git`,
			exists:  []string{"/usr/bin/bash"},
			want:    "bash",
		},
		{
			name:   "windows skips roots whose environment variable is unset",
			goos:   "windows",
			env:    map[string]string{"LOCALAPPDATA": `C:\Users\dev\AppData\Local`},
			exists: []string{gitBash(localAppDataRoot)},
			want:   gitBash(localAppDataRoot),
		},
		{
			// A shim directory holds no bash, so git itself must be asked
			// where it lives.
			name:     "windows resolves bash through a shim's exec path",
			goos:     "windows",
			env:      fullWindowsEnv,
			gitPath:  filepath.Join("C:/Users/dev/scoop/shims", "git.exe"),
			execPath: "C:/Users/dev/scoop/apps/git/current/mingw64/libexec/git-core",
			exists: []string{
				filepath.Join("C:/Users/dev/scoop/apps/git/current/bin", "bash.exe"),
				gitBash(`C:\Program Files`),
			},
			want: filepath.Join("C:/Users/dev/scoop/apps/git/current/bin", "bash.exe"),
		},
		{
			name:   "windows with an empty environment falls back to the bare name",
			goos:   "windows",
			env:    nil,
			exists: []string{gitBash(`C:\Program Files`)},
			want:   "bash",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolve(tc.goos, envFor(tc.env), existsFor(tc.exists...),
				func() string { return tc.gitPath },
				func() string { return tc.execPath })
			if got != tc.want {
				t.Errorf("resolve(%q) = %q, want %q", tc.goos, got, tc.want)
			}
		})
	}
}

// The exec-path walk must stop rather than climb to the filesystem root.
func TestBashFromExecPath(t *testing.T) {
	tests := []struct {
		name     string
		execPath string
		exists   []string
		want     string
	}{
		{
			name: "no exec path yields nothing",
		},
		{
			name:     "bin beside the exec path wins",
			execPath: "C:/Git/mingw64/libexec/git-core",
			exists: []string{
				filepath.Join("C:/Git/mingw64/libexec/git-core/bin", "bash.exe"),
				filepath.Join("C:/Git/bin", "bash.exe"),
			},
			want: filepath.Join("C:/Git/mingw64/libexec/git-core/bin", "bash.exe"),
		},
		{
			name:     "the walk gives up before the filesystem root",
			execPath: "C:/a/b/c/d/e/f/g/libexec/git-core",
			exists:   []string{filepath.Join("C:/bin", "bash.exe")},
			want:     "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := bashFromExecPath(tc.execPath, existsFor(tc.exists...)); got != tc.want {
				t.Errorf("bashFromExecPath(%q) = %q, want %q", tc.execPath, got, tc.want)
			}
		})
	}
}

// An unset variable must not make the candidate resolve relative to the working
// directory, which would silently probe an attacker-controllable path.
func TestExpandRootDoesNotProduceRelativePaths(t *testing.T) {
	for _, root := range windowsSearchRoots {
		t.Run(root, func(t *testing.T) {
			if got := expandRoot(root, envFor(nil)); got != "" {
				t.Errorf("expandRoot(%q) = %q, want empty string", root, got)
			}
		})
	}
}

func TestArgs(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		command string
		extra   []string
		want    []string
	}{
		{
			name:    "posix uses a login shell",
			goos:    "linux",
			command: "echo hi",
			want:    []string{"-l", "-c", "echo hi"},
		},
		{
			// A login shell on Windows would re-derive PATH from a POSIX
			// .bash_profile and lose golem, grype, docker and gh.
			name:    "windows skips the login shell",
			goos:    "windows",
			command: "echo hi",
			want:    []string{"-c", "echo hi"},
		},
		{
			name:    "posix appends positional arguments after the command",
			goos:    "linux",
			command: `echo "$1"`,
			extra:   []string{"sh", "value"},
			want:    []string{"-l", "-c", `echo "$1"`, "sh", "value"},
		},
		{
			name:    "windows appends positional arguments after the command",
			goos:    "windows",
			command: `echo "$1"`,
			extra:   []string{"sh", "value"},
			want:    []string{"-c", `echo "$1"`, "sh", "value"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := args(tc.goos, tc.command, tc.extra...)
			if len(got) != len(tc.want) {
				t.Fatalf("args() = %q, want %q", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("args() = %q, want %q", got, tc.want)
				}
			}
		})
	}
}

func TestArgsDoesNotAliasExtra(t *testing.T) {
	extra := []string{"sh", "original"}
	got := args(runtime.GOOS, "echo", extra...)
	got[len(got)-1] = "mutated"

	if extra[1] != "original" {
		t.Errorf("args() mutated the caller's slice: %q", extra)
	}
}

// ScriptArgs must never request a login shell, on any platform: plugin hooks
// historically ran under a plain "sh -c" and must keep those semantics.
func TestScriptArgs(t *testing.T) {
	got := ScriptArgs("echo hi", "sh", "value")
	want := []string{"-c", "echo hi", "sh", "value"}

	if len(got) != len(want) {
		t.Fatalf("ScriptArgs() = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ScriptArgs() = %q, want %q", got, want)
		}
	}
}

func TestScriptArgsDoesNotAliasExtra(t *testing.T) {
	extra := []string{"sh", "original"}
	got := ScriptArgs("echo", extra...)
	got[len(got)-1] = "mutated"

	if extra[1] != "original" {
		t.Errorf("ScriptArgs() mutated the caller's slice: %q", extra)
	}
}

// ScriptPath must keep "sh" on POSIX so plugin hook semantics are genuinely
// unchanged there, and must never return a bare "sh" on Windows.
func TestScriptPath(t *testing.T) {
	got := ScriptPath()

	if runtime.GOOS != "windows" {
		if got != "sh" {
			t.Errorf("ScriptPath() = %q, want %q", got, "sh")
		}
		return
	}
	if got == "sh" {
		t.Errorf("ScriptPath() = %q, which does not exist in a standard Git for Windows install", got)
	}
	if got != Path() {
		t.Errorf("ScriptPath() = %q, want the resolved shell %q", got, Path())
	}
}

func TestBashBesideGit(t *testing.T) {
	tests := []struct {
		name    string
		gitPath string
		exists  []string
		want    string
	}{
		{name: "no git on PATH", gitPath: "", want: ""},
		{
			name:    "git in bin",
			gitPath: filepath.Join("C:/Git/bin", "git.exe"),
			exists:  []string{filepath.Join("C:/Git/bin", "bash.exe")},
			want:    filepath.Join("C:/Git/bin", "bash.exe"),
		},
		{
			name:    "git in cmd",
			gitPath: filepath.Join("C:/Git/cmd", "git.exe"),
			exists:  []string{filepath.Join("C:/Git/bin", "bash.exe")},
			want:    filepath.Join("C:/Git/bin", "bash.exe"),
		},
		{
			name:    "git with no bash nearby",
			gitPath: filepath.Join("C:/other", "git.exe"),
			exists:  nil,
			want:    "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			noExecPath := func() string { return "" }
			if got := bashBesideGit(tc.gitPath, existsFor(tc.exists...), noExecPath); got != tc.want {
				t.Errorf("bashBesideGit(%q) = %q, want %q", tc.gitPath, got, tc.want)
			}
		})
	}
}

// gitExecPath shells out to git, so it must degrade to "" rather than panic
// when git is absent, and never return stray whitespace.
func TestGitExecPath(t *testing.T) {
	got := gitExecPath()
	if got != strings.TrimSpace(got) {
		t.Errorf("gitExecPath() = %q, want no surrounding whitespace", got)
	}
}

// gitFromPath must return an absolute path or nothing at all, since the result
// is used to derive a sibling executable path.
func TestGitFromPath(t *testing.T) {
	got := gitFromPath()
	if got != "" && !filepath.IsAbs(got) {
		t.Errorf("gitFromPath() = %q, want an absolute path", got)
	}
}

// The exported wrappers must agree with the core on the current platform.
func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "bash.exe")
	if err := os.WriteFile(present, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !fileExists(present) {
		t.Errorf("fileExists(%q) = false, want true", present)
	}
	if absent := filepath.Join(dir, "missing.exe"); fileExists(absent) {
		t.Errorf("fileExists(%q) = true, want false", absent)
	}
}

func TestExportedWrappersMatchCurrentPlatform(t *testing.T) {
	if got, want := Args("echo hi"), args(runtime.GOOS, "echo hi"); len(got) != len(want) {
		t.Fatalf("Args() = %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" && Path() != "bash" {
		t.Errorf("Path() = %q, want %q", Path(), "bash")
	}
}

// Resolution takes the first candidate that exists, so a directory named like
// the shell must not count as a hit: it would shadow a real Git Bash
// installation and every shell-backed feature would fail.
func TestFileExistsRejectsDirectories(t *testing.T) {
	dir := t.TempDir()
	asDir := filepath.Join(dir, "bash.exe")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if fileExists(asDir) {
		t.Error("fileExists(directory) = true, want false")
	}

	asFile := filepath.Join(dir, "real-bash.exe")
	if err := os.WriteFile(asFile, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !fileExists(asFile) {
		t.Error("fileExists(regular file) = false, want true")
	}
}
