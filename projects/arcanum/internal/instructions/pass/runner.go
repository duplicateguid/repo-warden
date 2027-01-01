package pass

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/shellenv"
)

// passTimeout is how long an agent has: writing out 256 KB takes minutes.
const passTimeout = 10 * time.Minute

// Options is what a Runner needs of its server.
type Options struct {
	// Go runs work in the background, under a context that ends with the server,
	// and reports whether it does.
	Go func(work func(ctx context.Context)) bool
	// Writable is proposal.Writable for the file: whether a proposal could change
	// it at all.
	Writable func(ctx context.Context, file instructions.File) error
	// Propose stores the draft and returns the id of the proposal.
	Propose func(ctx context.Context, draft proposal.Draft) (string, error)
	// Model is the model that is set for the CLI. It returns at once: a pass does
	// not wait for it under its deadline.
	Model func(cli agentcli.CLI) string
	// SearchPath is the PATH that the CLIs are looked for in and run with. It has
	// only absolute directories.
	SearchPath func() string
	// CopilotDir is the user's own Copilot directory.
	CopilotDir func() string
}

// Runner runs one pass at a time, and keeps the last one.
type Runner struct {
	opts      Options
	timeout   time.Duration
	waitDelay time.Duration
	number    func() string

	mu sync.Mutex
	// last is the pass that runs, or else the one before. Nil when there is none.
	last *job
}

// New returns a Runner with nothing running.
func New(opts Options) *Runner {
	return &Runner{opts: opts, timeout: passTimeout, waitDelay: boundedexec.DefaultWaitDelay, number: randomNumber}
}

// Start starts a pass of the kind on the file, and does not wait for it. ctx is
// only for the checks before it. active is the agent for a file that both tools
// read, or neither by itself. It fails with ErrKind, ErrNotOffered, ErrNoCLI,
// ErrBusy or ErrStopping, with instructions.ErrChanged, or with the error of
// instructions.File.Read or of Options.Writable.
func (r *Runner) Start(ctx context.Context, kind Kind, file instructions.File, active instructions.Tool) (Pass, error) {
	if kind != KindTighten {
		return Pass{}, ErrKind
	}
	src, err := readSource(file)
	if err != nil {
		return Pass{}, err
	}
	// Nothing is sent of a file that no proposal could change.
	if err := r.writable(ctx, file); err != nil {
		return Pass{}, err
	}
	tool, program, err := r.agentFor(file, active)
	if err != nil {
		return Pass{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last != nil && r.last.pass.Status == StatusRunning {
		return Pass{}, ErrBusy
	}
	j := &job{pass: Pass{
		ID: randomNumber(), Kind: kind, FileID: file.ID, RepoID: file.RepoID, Tool: tool,
		Status: StatusRunning, StartedAt: time.Now(), Output: []string{},
	}}
	j.stop, j.cancel = context.WithCancelCause(context.Background())
	started := r.opts.Go(func(ctx context.Context) {
		defer context.AfterFunc(ctx, func() { j.cancel(ErrStopping) })()
		id, err := r.run(j, program, src)
		r.end(j, id, err)
	})
	if !started {
		j.cancel(ErrStopping)
		return Pass{}, ErrStopping
	}
	r.last = j
	return j.snapshot(), nil
}

func (r *Runner) writable(ctx context.Context, file instructions.File) error {
	err := r.opts.Writable(ctx, file)
	switch {
	case errors.Is(err, proposal.ErrRefused):
		return fmt.Errorf("%w: %w", ErrNotOffered, err)
	case errors.Is(err, proposal.ErrStale):
		return fmt.Errorf("%w: %w", instructions.ErrChanged, err)
	}
	return err
}

// agentFor is the tool whose CLI works on the file, with the program: the one that
// reads the file, if its CLI is installed, or else the other.
func (r *Runner) agentFor(file instructions.File, active instructions.Tool) (instructions.Tool, string, error) {
	first := active
	if len(file.Tools) == 1 {
		first = file.Tools[0]
	}
	other := instructions.ToolClaude
	if first == other {
		other = instructions.ToolCopilot
	}
	path := r.opts.SearchPath()
	for _, tool := range []instructions.Tool{first, other} {
		if program, err := shellenv.LookPath(string(tool), path); err == nil {
			return tool, program, nil
		}
	}
	return "", "", ErrNoCLI
}

// run returns the id of the proposal that the agent's answer became.
func (r *Runner) run(j *job, program string, src source) (string, error) {
	marks := newMarks(src.whole, r.number)
	answer, err := r.ask(j, program, marks.promptFor(src.body))
	if err != nil {
		return "", err
	}
	body, err := marks.parse(answer)
	if err != nil {
		return "", err
	}
	text, err := src.with(body)
	if err != nil {
		return "", err
	}
	return r.propose(j, src.draft(j.pass, text))
}

// propose stores the draft, unless the pass has been stopped meanwhile.
func (r *Runner) propose(j *job, draft proposal.Draft) (string, error) {
	if err := j.stop.Err(); err != nil {
		return "", err
	}
	return r.opts.Propose(j.stop, draft)
}

// end records how the pass ended. One that was cancelled too late has succeeded.
func (r *Runner) end(j *job, proposalID string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		j.pass.Status, j.pass.ProposalID = StatusSucceeded, proposalID
	case j.stop.Err() != nil:
		j.pass.Status, j.pass.Error = StatusStopped, context.Cause(j.stop).Error()
	default:
		j.pass.Status, j.pass.Error = StatusFailed, err.Error()
	}
	j.cancel(nil)
}

// Current returns the pass that runs, or else the last one, and whether there is
// one.
func (r *Runner) Current() (Pass, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return Pass{}, false
	}
	return r.last.snapshot(), true
}

// Cancel stops the pass that runs, and returns it as it is before it has ended. It
// reports whether there was one.
func (r *Runner) Cancel() (Pass, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil || r.last.pass.Status != StatusRunning {
		return Pass{}, false
	}
	r.last.cancel(errCancelled)
	return r.last.snapshot(), true
}

// Forget drops the pass with the id, and its output, unless it runs.
func (r *Runner) Forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last != nil && r.last.pass.ID == id && r.last.pass.Status != StatusRunning {
		r.last = nil
	}
}
