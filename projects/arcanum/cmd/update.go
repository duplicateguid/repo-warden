package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/ui"
	"udit.ca/arcanum/internal/updater"
)

func updateCmd() *cobra.Command {
	var targetVersion string

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update arcanum to the latest version",
		Long: `Check for a newer release of arcanum on GitHub and download it.

If a newer version is found, the binary is replaced and the command
is re-executed with the updated binary. Use --version to install a
specific release (e.g. for rollback).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpdate(targetVersion)
		},
	}

	cmd.Flags().StringVar(&targetVersion, "version", "",
		"Install a specific version (e.g. 0.23.0)")

	return cmd
}

func runUpdate(targetVersion string) error {
	var tag string
	var err error

	if targetVersion != "" {
		tag, err = updater.ForceUpdateToVersion(Version, targetVersion)
	} else {
		tag, err = updater.ForceUpdate(Version)
	}

	if err != nil && !errors.Is(err, updater.ErrUpdateApplied) {
		return fmt.Errorf("update failed: %w", err)
	}

	if errors.Is(err, updater.ErrUpdateApplied) {
		fmt.Printf("%s Updated to %s\n", ui.Success.Render("✓"), tag)
		reExecSelf()
		return nil
	}

	fmt.Printf("%s Already up to date (%s)\n", ui.Success.Render("✓"), Version)
	return nil
}

// reExecSelf replaces the current process with the updated binary,
// preserving all arguments.
func reExecSelf() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = syscall.Exec(exe, os.Args, os.Environ())

	// Fallback: if Exec fails (e.g. on Windows), use exec.Command.
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	_ = cmd.Run()
}
