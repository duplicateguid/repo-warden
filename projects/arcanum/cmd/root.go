package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
)

// Injected by release builds via ldflags.
var (
	Version   string = "dev"
	GitCommit string = "unknown"
	BuildDate string = "unknown"
)

var rootCmd = &cobra.Command{
	Use:     "arc",
	Short:   "Arcanum — Git Repository Manager",
	Long:    "A CLI tool to discover, monitor, and manage all your cloned git repositories.",
	Version: fmt.Sprintf("%s (commit: %s, built: %s)", Version, GitCommit, BuildDate),
}

// Execute runs the root command under a context that ends on SIGINT or SIGTERM,
// so that whatever a command derives from cmd.Context() can be interrupted.
//
// While signal.NotifyContext holds the handler, a signal does not end the
// process. The handler is therefore released as soon as the context is done, not
// only when the command returns: a second Ctrl-C then kills a command that is
// still winding down. The deferred stop is for a run without a signal; calling
// both is harmless.
func Execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	releaseSignalsOnCancel(ctx, stop)
	return rootCmd.ExecuteContext(ctx)
}

// releaseSignalsOnCancel restores default signal handling the moment ctx is
// done, rather than once the command has finished winding down. It is a named
// function so that a test can check the wiring
// (TestReleaseSignalsOnCancelRestoresDefaultHandling).
func releaseSignalsOnCancel(ctx context.Context, stop func()) {
	go func() {
		<-ctx.Done()
		stop()
	}()
}

func init() {
	rootCmd.AddCommand(scanCmd())
	rootCmd.AddCommand(statusCmd())
	rootCmd.AddCommand(pullCmd())
	rootCmd.AddCommand(refreshCmd())
	rootCmd.AddCommand(amendCmd())
	rootCmd.AddCommand(prCmd())
	rootCmd.AddCommand(syncCmd())
	rootCmd.AddCommand(sshCmd())
	rootCmd.AddCommand(daemonCmd(platform.Current()))
	rootCmd.AddCommand(newRuneCmd())
	rootCmd.AddCommand(newCantripCmd())
	rootCmd.AddCommand(newAspectCmd())
	rootCmd.AddCommand(newCodexCmd())
	rootCmd.AddCommand(tlsCmd(platform.Current()))
	rootCmd.AddCommand(updateCmd())
	rootCmd.AddCommand(jobCmd())

	// Discover and register rune plugins after built-in commands.
	registerRunes(rootCmd, config.RunesDir())
}
