package github

import (
	"context"
	"fmt"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// The one way to run gh, so that no call can hang its caller. Package boundedexec
// has the bound, and TestNoFileReachesForExecDirectly in boundedexec/execguard
// fails a file that goes around it.
//
// No default deadline is set here, because a check of one branch and a search
// across an account need different ones. The caller's context must have one:
// internal/server's ghReadContext is an example.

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
