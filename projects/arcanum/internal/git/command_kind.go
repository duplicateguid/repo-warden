package git

import (
	"context"
	"slices"
	"time"
)

// commandKind says how a git command is bounded.
//
//	kind          deadline         when the caller's context ends
//	localRead     readTimeout      stopped
//	networkCall   networkTimeout   stopped
//	localWrite    writeTimeout     finishes, if it had started
//
// A local write is left to finish because half of one is worse than a short
// wait: a checkout or a reset that is stopped part of the way leaves files that
// look like the user's changes. A caller that is told to stop therefore stops
// between local writes and in the middle of anything else.
//
// At a terminal, Ctrl-C ends the caller's context and also reaches the commands
// that mayPrompt directly, so a rebase or a commit does not finish there.
type commandKind int

const (
	// localWrite is also what an unknown command is taken for, since that is the
	// safe side: it is not cut short, and it takes the locks it wants.
	localWrite commandKind = iota
	localRead
	networkCall
)

// The deadlines are for a git that is stuck, not for one that is slow. A read
// may have to walk a large tree on a cold disk. A write may run hooks, and a
// network call may move a large history or run a pre-push hook.
//
// They are variables only for tests, which cannot wait that long.
var (
	readTimeout    = 30 * time.Second
	writeTimeout   = 5 * time.Minute
	networkTimeout = 5 * time.Minute
)

// networkSubcommands talk to a remote.
var networkSubcommands = map[string]bool{
	"clone": true, "fetch": true, "ls-remote": true, gitSubcmdPull: true, "push": true,
}

// readSubcommands change nothing, whatever their arguments. A subcommand that
// can do both, such as remote or worktree, is in readActions with the action
// that only reads.
var readSubcommands = map[string]bool{
	gitSubcmdCatFile: true, "diff": true, gitSubcmdForEachRef: true, "log": true, gitSubcmdLsFiles: true, "merge-base": true,
	"merge-tree": true, "rev-list": true, gitSubcmdRevParse: true, "status": true,
}

// readActions are the subcommands that only read when this argument follows.
var readActions = map[string]string{
	"config":           "--get",
	"reflog":           "show",
	gitSubcmdRemote:    gitSubcmdRemoteGetURL,
	gitSubcmdStash:     stashList,
	gitSubcmdSubmodule: submoduleStatus,
	gitSubcmdWorktree:  "list",
}

// kindOf tells the kind of a command from its arguments.
func kindOf(args []string) commandKind {
	args = withoutConfig(args)
	if len(args) == 0 {
		return localWrite
	}
	switch name := args[0]; {
	case name == gitSubcmdPull && slices.Contains(args, thisRepository):
		return localWrite
	case name == gitSubcmdSubmodule && slices.Contains(args, submoduleUpdate) && !slices.Contains(args, flagNoFetch):
		return networkCall
	case networkSubcommands[name]:
		return networkCall
	case readSubcommands[name]:
		return localRead
	case name == gitSubcmdHashObject && !slices.Contains(args, "-w"):
		// With -w it would store the object.
		return localRead
	case name == "symbolic-ref" && len(args) == 2:
		// With a second name it would set the ref.
		return localRead
	case len(args) > 1 && readActions[name] == args[1]:
		return localRead
	default:
		return localWrite
	}
}

// promptless are the local writes that have nothing to ask the user. The others
// can sign a commit, for which gpg or ssh may want a passphrase.
var promptless = map[string]bool{
	"add": true, "branch": true, "checkout": true, gitSubcmdUpdateRef: true, "reset": true,
	gitSubcmdRemote: true, gitSubcmdStash: true, gitSubcmdSubmodule: true, gitSubcmdWorktree: true,
}

// mayPrompt reports whether a command, or what it starts, may ask the user
// something at the terminal. The answer for an unknown one is yes.
func mayPrompt(kind commandKind, args []string) bool {
	if kind != localWrite {
		return kind == networkCall
	}
	args = withoutConfig(args)
	if len(args) > 1 && (args[1] == flagFFOnly || args[1] == flagAbort) {
		return false
	}
	return len(args) == 0 || !promptless[args[0]]
}

// subcommand is the name of the command args run, for messages.
func subcommand(args []string) string {
	if args = withoutConfig(args); len(args) > 0 {
		return args[0]
	}
	return ""
}

// withoutConfig drops the leading "-c name=value" pairs.
func withoutConfig(args []string) []string {
	for len(args) >= 2 && args[0] == "-c" {
		args = args[2:]
	}
	return args
}

func (k commandKind) timeout() time.Duration {
	switch k {
	case localRead:
		return readTimeout
	case networkCall:
		return networkTimeout
	case localWrite:
		return writeTimeout
	}
	return writeTimeout
}

// bound derives the context a command of this kind runs under.
func (k commandKind) bound(ctx context.Context) (context.Context, context.CancelFunc) {
	if k == localWrite {
		ctx = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(ctx, k.timeout())
}

// env is what the command's environment has on top of this process's.
func (k commandKind) env() []string {
	if k == localRead {
		return []string{envNoPrompt, envNoOptionalLocks}
	}
	return []string{envNoPrompt}
}
