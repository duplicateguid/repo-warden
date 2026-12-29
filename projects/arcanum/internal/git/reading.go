package git

import (
	"context"
	"fmt"
	"sync"

	"udit.ca/arcanum/internal/boundedexec"
)

// run starts git through the package's runner. Everything in the package calls
// it rather than the runner, so that a reading sees each command.
func run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r, _ := ctx.Value(readingKey{}).(*reading)
	if err := r.stopped(); err != nil {
		return "", err
	}
	out, err := DefaultRunner().Run(ctx, repoPath, args...)
	r.note(err)
	return out, err
}

type answerOnlyKey struct{}

// answer is run for a command whose output is parsed. When git succeeds, it
// returns only what git wrote to standard output, not trimmed. A warning, such
// as one about settings that cannot be read or a broken ref, is left out, where
// run has it in the middle of the output.
//
// A Runner other than git itself may return more: it is asked through ctx, which
// a Runner that wraps git passes on.
func answer(ctx context.Context, repoPath string, args ...string) (string, error) {
	return run(context.WithValue(ctx, answerOnlyKey{}, true), repoPath, args...)
}

func wantsAnswerOnly(ctx context.Context) bool {
	only, _ := ctx.Value(answerOnlyKey{}).(bool)
	return only
}

// packageRunner is run as a Runner, for what takes one.
type packageRunner struct{}

func (packageRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	return run(ctx, repoPath, args...)
}

// reading is a read made of several commands, most of which may fail: a missing
// upstream or remote is an answer. A command that was stopped is not. It leaves
// its part at zero, which says "clean" and "nothing to push", so the read as a
// whole fails, and starts nothing more.
type reading struct {
	mu  sync.Mutex
	err error
}

type readingKey struct{}

// startReading returns a context that has the commands run under it noted.
func startReading(ctx context.Context) (context.Context, *reading) {
	r := &reading{}
	return context.WithValue(ctx, readingKey{}, r), r
}

// note keeps the first error that means a command was stopped.
func (r *reading) note(err error) {
	if r == nil || !boundedexec.Interrupted(err) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err == nil {
		r.err = err
	}
}

func (r *reading) stopped() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// finish returns the error of the read: that of a command that was stopped, or
// of ctx when it ended.
func (r *reading) finish(ctx context.Context) error {
	r.note(ctx.Err())
	if err := r.stopped(); err != nil {
		return fmt.Errorf("reading the repository was interrupted: %w", err)
	}
	return nil
}
