package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/ui"
	"udit.ca/arcanum/internal/updater"
)

// Seams for testing runUpdate without reaching GitHub or replacing the process.
var (
	forceUpdate          = updater.ForceUpdate
	forceUpdateToVersion = updater.ForceUpdateToVersion
	restartCLI           = reExecSelf
)

func updateCmd() *cobra.Command {
	var targetVersion string

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update arcanum to the latest version",
		Long: `Check for a newer release of arcanum on GitHub and download it.

If a newer version is found, the binary is replaced and the command
is re-executed with the updated binary. Use --version to install a
specific release (e.g. for rollback). It installs that release once,
and does nothing if it is already the installed version.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpdate(cmd.Context(), targetVersion)
		},
	}

	cmd.Flags().StringVar(&targetVersion, "version", "",
		"Install a specific version (e.g. 0.23.0)")

	return cmd
}

func runUpdate(ctx context.Context, targetVersion string) error {
	if targetVersion != "" {
		return installVersion(ctx, targetVersion)
	}

	return installLatest(ctx)
}

// installVersion installs one release and does not re-execute: the arguments
// name that release again, and after a rollback the binary that would receive
// them may be one that reinstalls it forever.
func installVersion(ctx context.Context, targetVersion string) error {
	tag, err := forceUpdateToVersion(ctx, Version, targetVersion)
	switch {
	case errors.Is(err, updater.ErrAlreadyInstalled):
		fmt.Printf("%s Version %s is already installed\n", ui.Success.Render("✓"), tag)
	case errors.Is(err, updater.ErrUpdateApplied):
		printUpdated(tag)
	case err != nil:
		return updateFailed(err)
	default:
		printUpToDate()
	}

	return nil
}

func installLatest(ctx context.Context) error {
	tag, err := forceUpdate(ctx, Version)
	switch {
	case errors.Is(err, updater.ErrUpdateApplied):
		printUpdated(tag)
		restartCLI()
	case err != nil:
		return updateFailed(err)
	default:
		printUpToDate()
	}

	return nil
}

func printUpdated(tag string) {
	fmt.Printf("%s Updated to %s\n", ui.Success.Render("✓"), tag)
}

func printUpToDate() {
	fmt.Printf("%s Already up to date (%s)\n", ui.Success.Render("✓"), Version)
}

func updateFailed(err error) error {
	return fmt.Errorf("update failed: %w", err)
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
