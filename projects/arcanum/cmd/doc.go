// Package cmd is the arc command line: one Cobra command per subcommand, and the
// daemon's start-up, which wires the server, scheduler and TLS together.
// It must not hold logic that the dashboard needs too; that goes in internal/.
// Entry points: Execute, called by main; root.go registers the commands.
package cmd
