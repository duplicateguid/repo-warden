package jobs

import (
	"context"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	// MaxCommands is how many commands run at once.
	MaxCommands = 10
	// MaxCommandsPerRepo is how many of them may be in one repository.
	MaxCommandsPerRepo = 3
)

// allowedCommandPrefixes lists the tools that the dashboard may run.
var allowedCommandPrefixes = []string{
	"arc ",
	"git ",
	"gol ",
	"kubectl ",
	"helm ",
}

// CommandAllowed reports whether the dashboard may have command run: it must
// begin with one of the listed prefixes and contain no NUL, newline, ; | &
// backtick, or opener $( <( >(.
//
// This is not a security boundary, only a check against mistakes: arguments are
// not inspected, and an allowed tool can run any program. The auth token and the
// Host and Origin checks protect the endpoint, as they do the terminal (ADR 007).
func CommandAllowed(command string) bool {
	if strings.ContainsAny(command, "\x00\n\r") {
		return false
	}
	if containsShellControl(command) {
		return false
	}
	trimmed := strings.TrimSpace(command)
	for _, prefix := range allowedCommandPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func containsShellControl(command string) bool {
	if strings.ContainsAny(command, ";|&`") {
		return true
	}
	return strings.Contains(command, "$(") || strings.Contains(command, "<(") || strings.Contains(command, ">(")
}

// ShellCommand is command in dir. The shell and all that it started end with ctx.
// They are asked to stop first, so that git removes its lock files.
//
// POSIX hosts get a login shell, since the environment here lacks what the
// user's profile sets (REGISTRY_USERNAME, DOCKER_HOST, KUBECONFIG). Windows does
// not: see package shellenv.
//
// command is a shell command line by design, so it is not escaped; see
// CommandAllowed.
func ShellCommand(ctx context.Context, dir, command string) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, shellenv.Path(), shellenv.Args(command)...).TerminateFirst().KillGroup()
	cmd.Dir = dir
	cmd.Env = append(shellenv.CommandEnv(shellenv.ExpandedPath()), "ARCANUM_REPO_PATH="+dir)
	return cmd
}
