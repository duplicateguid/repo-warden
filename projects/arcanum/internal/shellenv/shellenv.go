// Package shellenv resolves the POSIX shell used to run user-facing commands.
//
// Arcanum shells out with "bash -l -c" throughout. That is correct on Linux and
// macOS but breaks on Windows in two distinct ways:
//
//  1. A bare "bash" resolves to WSL's bash, because System32 precedes Git on
//     PATH. WSL cannot see the Windows filesystem layout the command expects
//     and fails with: execvpe(/bin/bash) failed: No such file or directory.
//  2. A login shell (-l) re-derives PATH from a POSIX .bash_profile, discarding
//     the inherited Windows PATH that carries gol, grype, docker and gh.
//
// This package locates Git Bash explicitly and skips the login shell on
// Windows, while leaving Linux and macOS behaviour untouched.
//
// It also builds what child processes run with: an executable search path and
// environment that hold up when Arcanum itself runs as a systemd service.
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

// ScriptPath returns the shell used for plugin hooks, which historically ran
// under a plain "sh -c". POSIX hosts keep "sh" exactly, so hook semantics are
// genuinely unchanged there; Windows has no "sh" on PATH in a standard Git for
// Windows install, so the resolved Git Bash is used instead.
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

	// Nothing was found. The bare name is a deliberate last resort: on a
	// machine with WSL it resolves to WSL's bash and fails with
	// execvpe(/bin/bash), which is no worse than having no shell at all, and
	// on a machine without WSL it produces a plain "not found". Callers cannot
	// do anything useful with a failure here that they would not also do with
	// a failed command, so the signature stays a plain string.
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

// ScriptArgs is Args without the login shell, for callers that historically ran
// a plain "sh -c" and must keep those semantics. Pair it with ScriptPath, which
// keeps "sh" itself on POSIX hosts.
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
