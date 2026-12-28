package github

import (
	"context"
	"fmt"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// The one way to run gh, so that "this call cannot wedge the caller" is a
// property of the package rather than a thing each site has to remember.
//
// gh talks to GitHub over the network. A stalled TLS handshake or a black-holed
// connection leaves it blocking with nothing to interrupt it, on request paths
// among others. It also has children that outlive it, a credential helper and a
// pager, which hold its output open. Package boundedexec has what bounds both,
// and why a context alone does not.
//
// TestNoFileReachesForExecDirectly holds this shut: it parses the package and
// fails for a file that makes a command with os/exec. This comment once claimed
// as much without a test, and was wrong on the day it was written.
//
// # The deadline is the caller's to choose, not this file's
//
// No default deadline is applied here. It is the obvious next step and it would
// be wrong: a check of one branch and a search across an account have different
// budgets. A default would either be so long that it bounds nothing a human
// would wait through, or short enough to sever a call that was legitimately
// still running. Callers with no context to inherit derive one explicitly
// instead; internal/server's ghReadContext is that decision written down.

// ghCommand builds a gh invocation that is bounded by ctx.
//
// Callers that need to customise the command further — stdin, a working
// directory — take it from here, so the bound is applied before they get a
// chance to forget it.
func ghCommand(ctx context.Context, ghPath string, env []string, args ...string) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, ghPath, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	return cmd
}

// runGH runs one gh invocation and returns its combined output, folding gh's own
// message into any error so it survives to the caller.
//
// When the context ended the call, the error wraps the context's instead, so
// that errors.Is(err, context.DeadlineExceeded) reaches the caller and a
// deadline stays distinguishable from a refusal — the distinction several
// callers render differently.
func runGH(ctx context.Context, ghPath string, env []string, args ...string) ([]byte, error) {
	label := strings.Join(args, " ")
	out, err := ghCommand(ctx, ghPath, env, args...).CombinedOutput()
	if boundedexec.Interrupted(err) {
		return nil, fmt.Errorf("gh %s: %w", label, err)
	}
	if err != nil {
		return nil, fmt.Errorf("gh %s: %w: %s", label, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
