package security

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"udit.ca/arcanum/internal/shellenv"
)

// shellPath returns the shell used to run build/scan commands. On Windows a
// bare "bash" resolves to WSL's bash (System32 precedes Git on PATH), which
// cannot see the Windows filesystem layout and fails with execvpe(/bin/bash).
// Git Bash is located explicitly instead.
func shellPath() string { return shellenv.Path() }

// shellArgs builds the shell arguments. A login shell is skipped on Windows so
// the inherited PATH (which carries gol, grype and docker) survives instead
// of being rebuilt by a POSIX-oriented .bash_profile.
func shellArgs(command string) []string { return shellenv.Args(command) }

// shellQuote renders s as a single shell word.
func shellQuote(s string) string { return shellenv.Quote(s) }

// runCommand executes a shell command with a timeout. POSIX hosts use a login
// shell so the user's profile is sourced; Windows deliberately does not, so the
// inherited PATH carrying gol, grype and docker survives.
func runCommand(ctx context.Context, dir, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, shellPath(), shellArgs(command)...)
	cmd.Dir = dir
	cmd.Env = os.Environ()

	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
