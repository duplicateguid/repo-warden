package github

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// One bounded way to run gh, so that "this call cannot wedge the caller" is a
// property of the package rather than a thing each site has to remember.
//
// # Why this exists
//
// Every function here shells out to gh, and gh talks to GitHub over the network.
// A stalled TLS handshake or a black-holed connection leaves the subprocess
// blocking with nothing to interrupt it, and several of these run on request
// paths or while a per-Feature guard is held — where a wedge is not a slow
// response but a capability that stays broken until the daemon restarts.
//
// Before this file the package had both failure modes at once. Eight call sites
// used exec.Command with no context at all, so no caller could bound them even
// if it wanted to. The six that did use exec.CommandContext were *also* unsafe,
// for a subtler reason given below. Fixing fourteen sites individually would
// have left the fifteenth to be written wrong, so the construction is
// centralised here.
//
// # The claim this comment used to make, and why it was false
//
// It used to end "and the raw constructors are not used elsewhere in the
// package". That was untrue on the day it was written: fetchIssue,
// fetchFeatureTasks and searchIssueTypeCount all still built their own
// exec.CommandContext with no WaitDelay, so the Feature/Task expansion and the
// repository summary kept exactly the failure this file was introduced to remove.
//
// The correction is recorded rather than quietly applied, because the mistake is
// the interesting part. A chokepoint is not a property of the code; it is a
// property of *every* call site, and prose asserting one is worth nothing the
// moment a site is added or missed. Nothing in a build or a vet catches it.
//
// The first repair was to extend the behavioural deadline table, and that was
// not enough either — the extended table still omitted nine exported functions
// while its own comment claimed to cover them all, which is the same defect one
// layer up. What actually holds this shut is TestNoFileReachesForExecDirectly:
// it parses the package and fails on any file constructing a subprocess outside
// this one. A new call site cannot be forgotten, because it cannot pass the
// suite without either coming through here or being exempted in writing.
//
// # Why a context is not enough on its own
//
// exec.CommandContext kills the direct child when the context ends, but
// CombinedOutput does not return until the output pipes close — and any
// grandchild that inherited those pipes holds them open. gh reliably has
// grandchildren: a credential helper, and a pager. So a deadline alone produces
// a timeout that does not time out, which is worse than no timeout at all
// because the code reads as though it is protected.
//
// # The delay does not depend on the deadline
//
// It is tempting to describe WaitDelay as the thing that makes the *context*
// effective, as though it only mattered once cancellation had fired. That is
// wrong, and worth stating because the two cover different failures rather than
// one enabling the other. From os/exec's own documentation:
//
//	The WaitDelay timer starts when either the associated Context is done or a
//	call to Wait observes that the child process has exited, whichever occurs
//	first.
//
// So the delay handles a gh that exits cleanly and orphans its pipes to a
// grandchild entirely on its own — its timer keys off the observed exit, with no
// cancellation anywhere in sight. TestWaitDelayAfterACleanExitIsNotAFailure
// exercises exactly that, on a context.Background() that is never done; under
// the "delay needs a deadline" model that test could not pass.
//
// What the delay cannot key off is a gh that never exits at all. That is the
// case the caller's deadline covers, by producing the cancellation. Neither is
// sufficient alone: a deadline without the delay ends in a kill that does not
// return, and the delay without a deadline cannot start a shutdown nobody asked
// for.
//
// # The deadline is the caller's to choose, not this file's
//
// There is deliberately no default deadline applied here. It is the obvious next
// step and it would be wrong: a preflight probe and an issue-body read inside a
// held Feature guard have different budgets. A default at this layer would either
// be so long that it bounds nothing a human would wait through, or short enough
// to sever a call that was legitimately still running. Callers with no context
// to inherit derive one explicitly instead; internal/server's ghReadContext is
// that decision written down.
const ghWaitDelay = 2 * time.Second

// ghCommand builds a gh invocation that is bounded by ctx.
//
// Callers that need to customise the command further — stdin, a working
// directory — take it from here rather than reaching for exec directly, so the
// bound is applied before they get a chance to forget it.
func ghCommand(ctx context.Context, ghPath string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, ghPath, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	cmd.WaitDelay = ghWaitDelay
	return cmd
}

// runGH runs one gh invocation and returns its combined output, folding gh's own
// message into any error so it survives to the caller.
//
// This absorbed a near-identical helper that lived in issue_labels.go and was
// used by that file alone. The idea was already right; what it lacked was the
// WaitDelay above, and any reason for the other thirteen sites to find it.
func runGH(ctx context.Context, ghPath string, env []string, args ...string) ([]byte, error) {
	return runGHCommand(ctx, ghCommand(ctx, ghPath, env, args...), strings.Join(args, " "))
}

// runGHCommand runs an already-built gh command, normalising the two error
// shapes that are not really failures of the command itself.
//
// **A forced pipe close after a clean exit is not a failure.** See
// discardWaitDelay, which owns that argument and is shared with the one call
// site that cannot route through this helper.
//
// **A context that ended wins over the process's own error.** A killed
// subprocess reports "signal: killed", which tells the reader nothing about why.
// Wrapping ctx.Err() means errors.Is(err, context.DeadlineExceeded) reaches the
// caller, so a deadline stays distinguishable from a refusal — the distinction
// several callers render differently.
func runGHCommand(ctx context.Context, cmd *exec.Cmd, label string) ([]byte, error) {
	out, err := cmd.CombinedOutput()
	if err == nil {
		return out, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("gh %s: %w", label, ctxErr)
	}
	if discardWaitDelay(err) == nil {
		return out, nil
	}
	return nil, fmt.Errorf("gh %s: %w: %s", label, err, strings.TrimSpace(string(out)))
}

// discardWaitDelay folds a lone exec.ErrWaitDelay away, because it does not
// describe a failure of the work the caller asked for.
//
// When WaitDelay fires, Wait reports exec.ErrWaitDelay — but that says only that
// *something* was still holding a pipe open once the process itself had finished
// successfully. That something is a lingering helper of gh's, not the command,
// and reporting it as an error fails good work because a credential helper took
// an extra breath. The output is already in hand by then, so the correct reading
// of the pair (valid output, ErrWaitDelay) is success.
//
// It is a function of its own rather than a line inside runGHCommand because
// GetPRForBranch deliberately does not route through that helper — "no pull
// request for this branch" arrives as a *non-zero exit* whose explanation is on
// stderr, and it needs both halves to tell that apart from a real failure. That
// exemption was correct and it silently took this normalisation with it, so a
// successful gh with a lingering child handed parsePROutput valid JSON *and* an
// error and a real PR was reported as a lookup failure. Two call sites needed
// the same rule, so the rule is written once.
//
// Only a lone ErrWaitDelay qualifies. A command that exits non-zero reports its
// ExitError instead, delay or no delay, so a genuine failure cannot be swallowed
// here.
func discardWaitDelay(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}
