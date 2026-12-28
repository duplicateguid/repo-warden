package cmd

import (
	"context"
	"os"
	"path/filepath"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/plugin"
)

// runeExecutionEnv is the context handed to a rune. It is evaluated when the
// rune is run, not when it is registered.
func runeExecutionEnv() plugin.ExecutionEnv {
	return plugin.ExecutionEnv{
		ArcanumVersion: Version,
		ConfigDir:      config.ConfigDir(),
		RepoPath:       runeRepoPath(),
	}
}

// runeRepoPath returns the repository a rune is run for: the one already named
// in the environment (the dashboard sets it), otherwise the root of the git
// repository containing the working directory, or "" outside a repository.
func runeRepoPath() string {
	if inherited := os.Getenv(plugin.EnvRepoPath); inherited != "" {
		return inherited
	}
	root, err := git.DefaultRunner().Run(context.Background(), ".", "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return filepath.FromSlash(root)
}
