package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/security"
)

// Fix is what there is to know about the vulnerability fix of a KindFix job.
type Fix struct {
	// Step is the number of the step the fix is at, or ended in, as the security
	// page counts them. It is 0 before the first.
	Step int `json:"step"`
	// PRURL is the address of the pull request, absent until there is one.
	PRURL string `json:"prUrl,omitempty"`
}

// fixJobs is the kind of KindFix. The input is a security.FixRequest. What the
// fix has come to is in the state that package security saves, which the job's
// process writes and which has the job's id.
var fixJobs = kind{
	group:    pueue.GroupAgents,
	parallel: MaxAgents,
	perRepo:  1, // they share a worktree
	check:    checkFix,
	run:      runFix,
}

func fixRequest(rec *Record) (security.FixRequest, error) {
	var request security.FixRequest
	if err := json.Unmarshal(rec.Input, &request); err != nil {
		return request, fmt.Errorf("reading the fix: %w", err)
	}
	if err := request.Validate(); err != nil {
		return request, fmt.Errorf("%w: %w", ErrNotAllowed, err)
	}
	return request, nil
}

func checkFix(rec *Record, _ FindCantrip) error {
	_, err := fixRequest(rec)
	return err
}

func runFix(ctx context.Context, run *Run) error {
	request, err := fixRequest(run.rec)
	if err != nil {
		return err
	}
	if run.runner.fixer == nil {
		return fmt.Errorf("%w: there is nothing to run a fix with", ErrNotAllowed)
	}
	prURL, err := run.runner.fixer().RunFix(ctx, run.rec.RepoID, run.rec.RepoPath, request, security.FixHost{
		JobID: run.rec.ID,
		Out:   run.runner.out,
		Commands: security.CommandHost{
			Env:       []string{jobIDVar + "=" + run.rec.ID},
			Started:   run.addGroup,
			StopDelay: stopDelay,
		},
		Step: func(number int, name string, do func() error) error {
			return run.fixStep(ctx, number, name, do)
		},
		Explain: func(err error) error { return run.explainFixEnd(ctx, err) },
	})
	if err != nil {
		err = saidError{err}
	}
	if prURL != "" {
		err = errors.Join(err, run.updateFix(func(fix *Fix) { fix.PRURL = prURL }))
	}
	return err
}

// fixStep does a step of a fix as one of the job.
func (r *Run) fixStep(ctx context.Context, number int, name string, do func() error) error {
	if err := r.updateFix(func(fix *Fix) { fix.Step = number }); err != nil {
		return err
	}
	return r.Step(ctx, name, func(ctx context.Context) error {
		err := do()
		awaitStop(ctx, err)
		return err
	})
}

func (r *Run) updateFix(change func(*Fix)) error {
	return r.update(func(rec *Record) {
		if rec.Fix == nil {
			rec.Fix = &Fix{}
		}
		change(rec.Fix)
	})
}

// explainFixEnd returns why a fix failed with err: that it was cancelled or
// interrupted, if so, as the job will say too.
func (r *Run) explainFixEnd(ctx context.Context, err error) error {
	rec, readErr := r.runner.store.Get(r.rec.ID)
	switch {
	case readErr == nil && !rec.CancelAskedAt.IsZero():
		return security.ErrFixCancelled
	case ctx.Err() != nil:
		return security.ErrFixInterrupted
	}
	return err
}

// addGroup records a program that the job started and that leads a process group,
// so that it can be found if this process is killed.
func (r *Run) addGroup(pid int) error {
	leader := r.runner.processes.identify(pid)
	return r.update(func(rec *Record) { rec.Groups = append(rec.Groups, leader) })
}
