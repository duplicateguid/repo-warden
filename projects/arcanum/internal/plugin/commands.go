package plugin

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"udit.ca/arcanum/internal/shellenv"
)

func cloneRepo(url, ref, dest string) error {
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

	if _, err := runGitFn(args...); err != nil {
		return fmt.Errorf("cloning %s: %w", url, err)
	}
	return forgetCredentials(url, dest)
}

// forgetCredentials keeps a URL's credentials out of the clone's configuration,
// which is installed along with a whole-repository plugin.
func forgetCredentials(url, dest string) error {
	clean := recordableURL(url)
	if clean == url {
		return nil
	}
	if _, err := runGitFn("-C", dest, "remote", "set-url", "origin", clean); err != nil {
		return fmt.Errorf("removing credentials from the clone: %w", err)
	}
	return nil
}

func runHook(pluginPath, hook string) error {
	return runShellFn(pluginPath, hook)
}

func runGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(string(out)), err)
	}
	return string(out), nil
}

func runShell(dir, command string) error {
	cmd := buildShellCmd(dir, command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// buildShellCmd constructs the command used to run plugin hooks. It uses the
// script-shell contract rather than the login-shell helpers so POSIX hosts keep
// the historical plain "sh -c" semantics.
func buildShellCmd(dir, command string) *exec.Cmd {
	cmd := exec.Command(shellenv.ScriptPath(), shellenv.ScriptArgs(command)...)
	cmd.Dir = dir
	return cmd
}

func runCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	return cmd.CombinedOutput()
}

func downloadFile(url, destPath string) error {
	// -f turns an HTTP error status into a failure instead of saving the error page.
	out, err := runCommandFn("curl", "-fsSL", "-o", destPath, url)
	if err != nil {
		return fmt.Errorf("downloading %s failed: %s: %w", url, strings.TrimSpace(string(out)), err)
	}
	return nil
}
