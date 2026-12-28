package plugin

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/shellenv"
)

// How long each kind of command may take. An install or update holds the lock
// on all plugins of its kind while it runs, so one that hung would keep every
// later one waiting. gitTimeout and hookTimeout are variables only for tests.
var (
	gitTimeout = 5 * time.Minute
	// A hook can build the plugin from source.
	hookTimeout = 20 * time.Minute
)

const (
	apiTimeout      = 30 * time.Second
	downloadTimeout = 10 * time.Minute
)

// hasTerminal is replaceable in tests.
var hasTerminal = boundedexec.HasTerminal

func cloneRepo(ctx context.Context, url, ref, dest string) error {
	if err := validateCloneURL(url); err != nil {
		return err
	}
	if err := validateGitRef(ref); err != nil {
		return err
	}

	args := []string{"clone", "--depth", "1"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	// "--" terminates option parsing so a URL or dest can never be mistaken
	// for a git option (argument-injection hardening).
	args = append(args, "--", url, dest)

	if _, err := runGitFn(ctx, args...); err != nil {
		return fmt.Errorf("cloning %s: %w", url, err)
	}
	return forgetCredentials(ctx, url, dest)
}

// forgetCredentials keeps a URL's credentials out of the clone's configuration,
// which is installed along with a whole-repository plugin.
func forgetCredentials(ctx context.Context, url, dest string) error {
	clean := recordableURL(url)
	if clean == url {
		return nil
	}
	if _, err := runGitFn(ctx, "-C", dest, "remote", "set-url", "origin", clean); err != nil {
		return fmt.Errorf("removing credentials from the clone: %w", err)
	}
	return nil
}

func runHook(ctx context.Context, pluginPath, hook string) error {
	return runShellFn(ctx, pluginPath, hook)
}

// mayAsk stops everything that cmd started along with it, except at a terminal:
// there git or a hook may ask the user something, and taking them out of the
// caller's session would take the terminal away. Ctrl-C reaches all of it there.
func mayAsk(cmd *boundedexec.Cmd) *boundedexec.Cmd {
	cmd.TerminateFirst()
	if !hasTerminal() {
		cmd.KillGroup()
	}
	return cmd
}

func runGit(ctx context.Context, args ...string) (string, error) {
	limited, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	out, err := mayAsk(boundedexec.Command(limited, "git", args...)).CombinedOutput()
	if err = boundedexec.StoppedAfter(ctx, gitTimeout, err); err != nil {
		return string(out), fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(string(out)), err)
	}
	return string(out), nil
}

func runShell(ctx context.Context, dir, command string) error {
	limited, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	cmd := buildShellCmd(limited, dir, command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return boundedexec.StoppedAfter(ctx, hookTimeout, cmd.Run())
}

// buildShellCmd constructs the command used to run plugin hooks. It uses the
// script-shell contract rather than the login-shell helpers so POSIX hosts keep
// the historical plain "sh -c" semantics.
func buildShellCmd(ctx context.Context, dir, command string) *boundedexec.Cmd {
	cmd := mayAsk(boundedexec.Command(ctx, shellenv.ScriptPath(), shellenv.ScriptArgs(command)...))
	cmd.Dir = dir
	return cmd
}

// runCommand runs a command that never asks anything, for up to timeout.
func runCommand(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := boundedexec.Command(limited, name, args...).KillGroup().CombinedOutput()
	return out, boundedexec.StoppedAfter(ctx, timeout, err)
}

func downloadFile(ctx context.Context, url, destPath string) error {
	// -f turns an HTTP error status into a failure instead of saving the error page.
	out, err := runCommandFn(ctx, downloadTimeout, "curl", "-fsSL", "-o", destPath, url)
	if err != nil {
		return fmt.Errorf("downloading %s failed: %s: %w", url, strings.TrimSpace(string(out)), err)
	}
	return nil
}
