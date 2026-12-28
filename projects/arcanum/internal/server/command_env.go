package server

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

// zellijEnvPrefix marks the variables Zellij sets inside its own panes.
const zellijEnvPrefix = "ZELLIJ"

// withoutZellijEnv drops the variables Zellij sets inside a pane. A server
// started from a pane inherits them, and they make every later zellij call
// treat that pane's session as the current one, even long after it exited.
func withoutZellijEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		if !strings.HasPrefix(entry, zellijEnvPrefix) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// buildExpandedPath returns a PATH that includes common user-local directories
// in addition to the system PATH, so executables can be found when running as a
// systemd service with a minimal environment.
func buildExpandedPath() string {
	// os.UserHomeDir falls back to USERPROFILE on Windows, where HOME is
	// normally unset. Reading HOME directly would silently drop every extra
	// directory, including the ~/bin that commonly holds gol and grype.
	home, err := userHomeDirFn()
	if err != nil {
		home = os.Getenv("HOME")
	}
	return expandedPathFrom(home, os.Getenv("PATH"), isExistingDir)
}

// userHomeDirFn is the home directory lookup. Tests swap it to exercise the
// failure path deterministically on any host.
var userHomeDirFn = os.UserHomeDir

// expandedPathFrom is the testable core of buildExpandedPath.
func expandedPathFrom(home, basePath string, isDir func(string) bool) string {
	var extraDirs []string
	if home != "" {
		extraDirs = []string{
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, "bin"),
		}
	}
	extraDirs = append(extraDirs, "/snap/bin", "/usr/local/bin")

	var dirs []string
	for _, d := range extraDirs {
		if isDir(d) {
			dirs = append(dirs, d)
		}
	}
	if basePath != "" {
		dirs = append(dirs, basePath)
	}
	// PATH entries are separated by ";" on Windows, where ":" would also
	// collide with the drive letter in every absolute path.
	return strings.Join(dirs, string(os.PathListSeparator))
}

// lookPathFn is the function used to find executables. Tests can swap it to
// prevent real binary discovery and side-effects.
var lookPathFn = lookPathExpandedImpl

// defaultPathExt mirrors the Windows default when PATHEXT is unset.
const defaultPathExt = `.COM;.EXE;.BAT;.CMD`

// lookPathExpandedImpl finds an executable by name, searching the given PATH string.
func lookPathExpandedImpl(name, pathEnv string) (string, error) {
	return lookPathExpanded(name, pathEnv, runtime.GOOS, os.Getenv("PATHEXT"), isExecutableFile)
}

// isExecutableFile reports whether name is an existing non-directory file.
func isExecutableFile(name string) bool {
	fi, err := os.Stat(name)
	return err == nil && !fi.IsDir()
}

// pathExtensions returns the suffixes to try for a bare command name. POSIX
// hosts try the name as given; Windows must also apply PATHEXT, since native
// installs expose gh.exe, kubectl.exe and friends rather than extensionless
// files.
func pathExtensions(goos, pathext string) []string {
	if goos != "windows" {
		return []string{""}
	}
	if strings.TrimSpace(pathext) == "" {
		pathext = defaultPathExt
	}
	// The empty suffix comes first so a name that already carries its
	// extension still matches.
	exts := []string{""}
	for _, ext := range strings.Split(pathext, ";") {
		ext = strings.TrimSpace(ext)
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		exts = append(exts, ext)
	}
	return exts
}

// lookPathExpanded is the testable core of lookPathExpandedImpl.
func lookPathExpanded(name, pathEnv, goos, pathext string, isFile func(string) bool) (string, error) {
	exts := pathExtensions(goos, pathext)
	for _, dir := range filepath.SplitList(pathEnv) {
		for _, ext := range exts {
			p := filepath.Join(dir, name+ext)
			if isFile(p) {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("%s not found", name)
}

// buildCmdEnv returns an environment for child processes that includes the
// expanded PATH plus session-critical variables (XDG_RUNTIME_DIR, DISPLAY) that
// systemd services don't inherit but GUI apps and Zellij need.
func buildCmdEnv(expandedPath string) []string {
	env := withoutZellijEnv(os.Environ())
	env = append(env, "PATH="+expandedPath)

	home := os.Getenv("HOME")
	if home == "" {
		return env
	}

	// Detect the owning user's UID for XDG_RUNTIME_DIR.
	uid := ""
	if u, err := user.Lookup(filepath.Base(home)); err == nil {
		uid = u.Uid
	} else if u, err := user.Current(); err == nil {
		uid = u.Uid
	}

	ensure := func(key, fallback string) {
		for _, e := range env {
			if strings.HasPrefix(e, key+"=") {
				return // already set
			}
		}
		if fallback != "" {
			env = append(env, key+"="+fallback)
		}
	}

	if uid != "" {
		ensure("XDG_RUNTIME_DIR", "/run/user/"+uid)
	}
	ensure("DISPLAY", ":0")
	ensure("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/"+uid+"/bus")

	return env
}
