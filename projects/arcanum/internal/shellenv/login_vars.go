package shellenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// errNoLoginVars reports a login shell that ran but did not print the variables.
var errNoLoginVars = errors.New("the login shell did not print its variables")

// LoginVars returns the values that the user's login shell gives the named
// environment variables, in order, with "" for one that is not set. A service
// does not inherit what the user's profile exports. names must be constants:
// they become part of a shell command. Give ctx a deadline, since a profile can
// run anything.
func LoginVars(ctx context.Context, names ...string) ([]string, error) {
	// The marks set the values apart from what the profile itself prints.
	var script strings.Builder
	script.WriteString(`printf '\0'`)
	for _, name := range names {
		script.WriteString(`; printf '%s\0' "$` + name + `"`)
	}
	cmd := boundedexec.Command(ctx, loginShell(runtime.GOOS, os.Getenv), Args(script.String())...).EndGroup()
	cmd.Env = CommandEnv(ExpandedPath())
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("asking the login shell: %w", err)
	}
	// What is printed before the first mark, the values, and an empty rest.
	parts := strings.Split(string(out), "\x00")
	if len(parts) < len(names)+2 {
		return nil, errNoLoginVars
	}
	return parts[1 : len(names)+1], nil
}

// loginShell is the shell the user logs in with, or Path where that is unknown.
func loginShell(goos string, getenv func(string) string) string {
	if shell := getenv("SHELL"); shell != "" && goos != "windows" {
		return shell
	}
	return Path()
}
