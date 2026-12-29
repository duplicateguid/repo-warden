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

// Execute runs the root command under a context that ends on SIGINT or SIGTERM.
//
// The signal handling is installed here rather than in each command for a reason
// worth stating: every `RunE` receives `cmd.Context()`, and until this it was
// `context.Background()` — a context with nothing to cancel it. Commands that
// dutifully threaded that context down to a subprocess therefore inherited a
// cancellation that could never fire, which is worse than not threading one at
// all, because the code reads as though Ctrl-C reaches the child.
//
// `arc pr` is the case that exposed it: it derives a per-repository deadline
// from this context, so a wedged `gh` was always bounded, but a *healthy but
// slow* sweep over a dozen repositories could not be interrupted. The daemon's
// foreground mode had already reached this conclusion and installed its own
// `signal.NotifyContext`; it is now the general behaviour rather than one
// command's local fix.
//
// # Why the release is not only deferred
//
// `signal.NotifyContext` keeps the handler installed until `stop` is called,
// and while it is installed the process does *not* die on SIGINT — that is the
// whole point, and it is also a trap. A `defer stop()` alone releases the
// handler only once `ExecuteContext` has returned, so during the seconds a
// command spends winding down after the first Ctrl-C, a second Ctrl-C is
// swallowed exactly as the first was. An operator pressing it again — which is
// precisely what someone does when the first press appears not to have worked —
// would find the process still unkillable.
//
// So a goroutine releases the handler the instant the context is done. From
// that point the default disposition is back and a second interrupt terminates
// the process immediately, which is the behaviour a user expects and the reason
// to be graceful about the first one at all. The deferred `stop` remains for the
// ordinary path, where no signal ever arrives; both are idempotent.
func Execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	releaseSignalsOnCancel(ctx, stop)
	return rootCmd.ExecuteContext(ctx)
}

// releaseSignalsOnCancel restores default signal handling the moment ctx is
// done, rather than waiting for the command to finish winding down.
//
// It is a named function rather than an inline goroutine so the wiring can be
// tested. The property it carries cannot be asserted the obvious way — proving
// that a second SIGINT kills the process would require sending one, which would
// kill the test binary — so what is tested is that the release actually happens
// when the context ends, which is the half that was missing and the half a
// refactor could drop without anything else noticing.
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

	// Discover and register rune plugins after built-in commands.
	registerRunes(rootCmd, config.RunesDir())
}
