// Package shellenv resolves the POSIX shell used to run user-facing commands, and
// builds the search path and environment that child processes run with, which must
// also hold up under systemd.
//
// Linux and macOS use "bash -l -c". On Windows a bare "bash" is WSL's, which does
// not see the paths a command expects, and a login shell rebuilds PATH without the
// Windows one that has gol, grype, docker and gh. There it finds Git Bash itself
// and skips the login shell.
//
// Entry points: Path, Args and CommandEnv.
package shellenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// windowsSearchRoots are the directories, in precedence order, under which a
// Git for Windows installation is looked for. Each is joined with
// gitBashSuffix to form a candidate. The installer commonly adds only "Git\cmd"
// to PATH, so the shell must be located by path rather than resolved by name.
var windowsSearchRoots = []string{`ProgramFiles`, `ProgramFiles(x86)`, `LOCALAPPDATA\Programs`}

// bashExe is the Git for Windows bash executable name.
const bashExe = "bash.exe"

// gitBashSuffix is the path of bash relative to a Git for Windows root.
var gitBashSuffix = filepath.Join("Git", "bin", bashExe)

// maxExecPathAscent bounds the walk from git's exec-path up towards the
// installation root. Git for Windows needs three levels
// (Git\mingw64\libexec\git-core), so five leaves room without scanning the
// whole drive when git lives somewhere unexpected.
const maxExecPathAscent = 5

// Path returns the path of the bash executable to invoke.
func Path() string {
	return resolve(runtime.GOOS, os.Getenv, fileExists, gitFromPath, gitExecPath)
}

// ScriptPath returns the shell used for plugin hooks, which run under a plain
// "sh -c". Git for Windows usually has no "sh" on PATH, so Windows gets the
// resolved Git Bash instead.
func ScriptPath() string {
	if runtime.GOOS != "windows" {
		return "sh"
	}
	return Path()
}

// fileExists reports whether name exists on disk as a regular file.
//
// Directories are rejected deliberately. Resolution takes the first candidate
// that exists, so a directory named "bash.exe" sitting beside git would shadow
// a real Git Bash installation and take every shell-backed feature down with
// it.
func fileExists(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

// gitFromPath returns the absolute path of git as resolved from PATH, or "".
// Symlinks are followed so that a link-based shim resolves to the real
// installation, whose bin directory also holds bash.
func gitFromPath() string {
	path, err := exec.LookPath("git")
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// gitExecPath asks git where its core commands live. Running git resolves any
// shim, so the answer points at the real installation even when the git on
// PATH is a launcher stub that has no bash beside it.
func gitExecPath() string {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// resolve is the testable core of Path. It is parameterised over the platform,
// the environment, the filesystem and git's location so that every Windows
// search strategy and the unresolved case can be exercised deterministically
// from any host.
func resolve(goos string, getenv func(string) string, exists func(string) bool, lookGit, gitExec func() string) string {
	if goos != "windows" {
		return "bash"
	}

	// Prefer the bash that ships beside the git the user actually runs. This
	// covers custom, portable and scoop/winget installations that live outside
	// the well-known roots below.
	if candidate := bashBesideGit(lookGit(), exists, gitExec); candidate != "" {
		return candidate
	}

	for _, root := range windowsSearchRoots {
		base := expandRoot(root, getenv)
		if base == "" {
			continue
		}
		if candidate := filepath.Join(base, gitBashSuffix); exists(candidate) {
			return candidate
		}
	}

	// Nothing was found. The bare name is a last resort: it fails like any other
	// missing command, or runs WSL's bash, which is no worse than no shell.
	return "bash"
}

// bashBesideGit maps a git executable to the bash shipped alongside it. Git for
// Windows exposes git as both Git\cmd\git.exe and Git\bin\git.exe, and bash
// always lives at Git\bin\bash.exe, so both layouts are probed. When git is a
// package-manager shim, neither sibling exists and git is asked directly where
// it lives.
func bashBesideGit(gitPath string, exists func(string) bool, gitExec func() string) string {
	if gitPath != "" {
		gitDir := filepath.Dir(gitPath)
		for _, candidate := range []string{
			filepath.Join(gitDir, bashExe),                      // Git\bin\git.exe
			filepath.Join(filepath.Dir(gitDir), "bin", bashExe), // Git\cmd\git.exe
		} {
			if exists(candidate) {
				return candidate
			}
		}
	}
	return bashFromExecPath(gitExec(), exists)
}

// bashFromExecPath walks up from git's exec-path looking for the bin directory
// that holds bash. Git for Windows reports
// <root>\mingw64\libexec\git-core, so the root is a few levels above.
func bashFromExecPath(execPath string, exists func(string) bool) string {
	if execPath == "" {
		return ""
	}
	dir := filepath.Clean(execPath)
	for i := 0; i < maxExecPathAscent; i++ {
		if candidate := filepath.Join(dir, "bin", bashExe); exists(candidate) {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// expandRoot turns a search root into a directory, resolving the leading
// environment variable and appending any trailing literal segments. It returns
// "" when the variable is unset, so the candidate is skipped rather than
// resolving relative to the working directory.
func expandRoot(root string, getenv func(string) string) string {
	name, rest, hasRest := strings.Cut(root, `\`)
	value := getenv(name)
	if value == "" {
		return ""
	}
	if !hasRest {
		return value
	}
	return filepath.Join(value, rest)
}

// Args builds the argument list for running command in that shell, appending
// any extra arguments that should follow the command string.
func Args(command string, extra ...string) []string {
	return args(runtime.GOOS, command, extra...)
}

// ScriptArgs is Args without the login shell, for callers that need a plain
// "sh -c". Pair it with ScriptPath, which keeps "sh" itself on POSIX hosts.
func ScriptArgs(command string, extra ...string) []string {
	return append([]string{"-c", command}, extra...)
}

// args is the testable core of Args.
func args(goos, command string, extra ...string) []string {
	out := []string{"-l", "-c", command}
	if goos == "windows" {
		out = []string{"-c", command}
	}
	return append(out, extra...)
}
