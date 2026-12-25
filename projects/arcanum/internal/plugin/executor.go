package plugin

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// execCommandFn is a package-level function variable for testability.
var execCommandFn = execCommand

// PluginExitError indicates a plugin exited with a non-zero status.
type PluginExitError struct {
	PluginName string
	ExitCode   int
}

func (e *PluginExitError) Error() string {
	return fmt.Sprintf("plugin %q exited with code %d", e.PluginName, e.ExitCode)
}

// Execute runs a discovered plugin binary with the given arguments and
// environment context, forwarding stdin/stdout/stderr to the caller.
func Execute(p *DiscoveredPlugin, args []string, env ExecutionEnv) error {
	envVars := buildEnvVars(p, env)
	fullEnv := append(os.Environ(), envVars...)

	err := execCommandFn(p.BinaryPath, args, fullEnv)
	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return &PluginExitError{
			PluginName: p.Manifest.Name,
			ExitCode:   exitErr.ExitCode(),
		}
	}

	return fmt.Errorf("executing plugin %q: %w", p.Manifest.Name, err)
}

// buildEnvVars constructs the ARCANUM_* environment variables passed to a plugin.
func buildEnvVars(p *DiscoveredPlugin, env ExecutionEnv) []string {
	return []string{
		"ARCANUM_VERSION=" + env.ArcanumVersion,
		"ARCANUM_CONFIG_DIR=" + env.ConfigDir,
		EnvRepoPath + "=" + env.RepoPath,
		"ARCANUM_VERBOSE=" + strconv.FormatBool(env.Verbose),
		"ARCANUM_PLUGIN_NAME=" + p.Manifest.Name,
		"ARCANUM_PLUGIN_DIR=" + p.Dir,
	}
}

// execCommand is the default implementation that runs a binary via os/exec.
func execCommand(binaryPath string, args, environ []string) error {
	cmd := exec.Command(binaryPath, args...)
	cmd.Env = environ
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
