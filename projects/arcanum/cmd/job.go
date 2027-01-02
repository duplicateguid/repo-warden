package cmd

import (
	"fmt"
	"os/signal"
	"slices"
	"syscall"

	"github.com/spf13/cobra"

	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/server"
)

// jobCmd is what the tasks of background jobs run. It is not for the user, who
// has no use for running a job by hand.
func jobCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "job", Short: "Internal: background jobs", Hidden: true}
	cmd.AddCommand(&cobra.Command{
		Use:   "run <id>",
		Short: "Do the work of a queued job in this process",
		Args:  cobra.ExactArgs(1),
		RunE:  runJob,
	})
	return cmd
}

func runJob(cmd *cobra.Command, args []string) error {
	// What is printed is the output of the job, and the runner reports errors.
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	// Held to the end, unlike the handler of Execute: a second signal must not
	// end this process before it has stopped what it started.
	ctx, release := signal.NotifyContext(commandContext(cmd), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer release()

	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if err != nil {
		// The job stays queued in its record; the daemon sees that its task ended.
		err = fmt.Errorf(config.ErrLoadFmt, err)
		_, _ = fmt.Fprintln(out, err)
		return err
	}
	tracked := func(path string) bool { return slices.Contains(cfg.RepoPaths(), path) }
	runner := jobs.NewRunner(jobs.NewStore(), tracked, jobs.NotifyDaemon(cfg), out)
	runner.UseCantrips(func(name string) (config.Cantrip, bool) {
		c, ok := cantrip.MergeWithCore(cfg.Cantrips)[name]
		return c, ok
	})
	runner.UseSessions(server.AgentSessionCommand)
	runner.UseFixer(jobFixer(ctx, cfg, out))
	return runner.Run(ctx, args[0])
}
