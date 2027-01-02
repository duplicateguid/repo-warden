package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs/pueue"
)

var (
	// ErrNotAllowed says that a job asks for something that jobs may not do.
	ErrNotAllowed = errors.New("not allowed")
	// ErrTooMany says that a repository has as many jobs as it may have.
	ErrTooMany = errors.New("too many jobs in the repository")
	// ErrTooManyInAll says that there are as many jobs of the kind as there may be,
	// whatever their repository.
	ErrTooManyInAll = errors.New("too many jobs of the kind")
	// ErrUnavailable says that there is no pueue that could run a job.
	ErrUnavailable = errors.New("jobs cannot be run")
	// ErrSwitchedOff says that the user does not want work to run in jobs.
	ErrSwitchedOff = errors.New("switched off in Settings")
)

// commandTimeout is how long a command or a cantrip may run. It is there for one
// that hangs, which would keep its slot in the group, so it is far above what a
// build takes.
const commandTimeout = time.Hour

const (
	// MaxSessions and MaxFixes are how many jobs of these kinds there may be that
	// have not ended.
	MaxSessions = 4
	MaxFixes    = 4
	// MaxAgents is how many jobs of pueue.GroupAgents run at once. The kinds in
	// that group share it, so it has room for all that they may have: a session
	// never waits, least of all for a fix.
	MaxAgents = MaxSessions + MaxFixes
)

// maxInAll has the kinds that have a limit for all repositories together.
var maxInAll = map[Kind]int{KindSession: MaxSessions, KindFix: MaxFixes}

// kind is what there is to know about the jobs of one Kind.
type kind struct {
	// group is the queue that the jobs wait in, and parallel how many of it run
	// at once.
	group    pueue.Group
	parallel int
	// perRepo is how many jobs of the kind a repository may have, waiting or
	// running.
	perRepo int
	// withoutRepo says that a job of the kind may have no repository. It then
	// works in the directory that Run.dir fixes.
	withoutRepo bool
	// check fails with ErrNotAllowed for an input that may not run. It is asked
	// when a job is made and again before it runs.
	check func(rec *Record, find FindCantrip) error
	// run does the work, in the process of the runner.
	run func(ctx context.Context, run *Run) error
}

// kinds has every Kind of this build.
var kinds = map[Kind]kind{
	KindCommand: {
		group:       pueue.GroupCommands,
		parallel:    MaxCommands,
		perRepo:     MaxCommandsPerRepo,
		withoutRepo: true,
		check:       checkCommand,
		run:         runCommand,
	},
	KindCantrip: {
		group:    pueue.GroupCommands,
		parallel: MaxCommands,
		perRepo:  MaxCommandsPerRepo,
		check:    checkCantrip,
		run:      runCantrip,
	},
	KindSession: sessionJobs,
	KindFix:     fixJobs,
}

// Tracked returns the paths of the repositories that Arcanum manages.
type Tracked func() []string

// allowedKind returns the kind of a job that may run.
func allowedKind(rec *Record, tracked Tracked, find FindCantrip) (kind, error) {
	k, ok := kinds[rec.Kind]
	if !ok {
		return kind{}, fmt.Errorf("%w: no jobs of kind %q", ErrNotAllowed, rec.Kind)
	}
	if err := k.checkRepo(rec, tracked); err != nil {
		return kind{}, err
	}
	return k, k.check(rec, find)
}

// checkRepo fails unless a job has a repository that Arcanum manages, or has
// none and is of a kind that needs none.
func (k kind) checkRepo(rec *Record, tracked Tracked) error {
	if rec.RepoPath == "" && rec.RepoID == "" {
		if k.withoutRepo {
			return nil
		}
		return fmt.Errorf("%w: a job of kind %q without a repository", ErrNotAllowed, rec.Kind)
	}
	repos := tracked()
	known := slices.Index(repos, rec.RepoPath)
	if known < 0 || rec.RepoID != git.PathToID(rec.RepoPath) {
		return fmt.Errorf("%w: %q is not one of the repositories", ErrNotAllowed, rec.RepoPath)
	}
	// The path of the configuration, so that none that a request names is looked up.
	if info, err := os.Stat(repos[known]); err != nil || !info.IsDir() {
		return fmt.Errorf("%w: there is no directory %q", ErrNotAllowed, rec.RepoPath)
	}
	return nil
}

// checkLimit fails if the repository of rec, or all of them together, have as many
// other jobs of its kind, among those that counts picks, as they may have. The
// jobs without a repository count as those of one.
func (k kind) checkLimit(rec *Record, all []*Record, counts func(State) bool) error {
	inRepo, inAll := 0, 0
	for _, other := range all {
		if other.ID == rec.ID || other.Kind != rec.Kind || !counts(other.State) {
			continue
		}
		inAll++
		if other.RepoID == rec.RepoID {
			inRepo++
		}
	}
	if inRepo >= k.perRepo {
		return fmt.Errorf("%w: %d", ErrTooMany, inRepo)
	}
	if limit, limited := maxInAll[rec.Kind]; limited && inAll >= limit {
		return fmt.Errorf("%w: %d", ErrTooManyInAll, inAll)
	}
	return nil
}

// CommandInput is the input of a KindCommand job.
type CommandInput struct {
	// Command is a shell command line that CommandAllowed accepts.
	Command string `json:"command"`
	// Tab and Source label the command in the saved history. They have no part
	// in running it.
	Tab    string `json:"tab,omitempty"`
	Source string `json:"source,omitempty"`
}

func commandInput(rec *Record) (string, error) {
	var input CommandInput
	if err := json.Unmarshal(rec.Input, &input); err != nil {
		return "", fmt.Errorf("reading the command: %w", err)
	}
	if !CommandAllowed(input.Command) {
		return "", fmt.Errorf("%w: the command", ErrNotAllowed)
	}
	return input.Command, nil
}

func checkCommand(rec *Record, _ FindCantrip) error {
	_, err := commandInput(rec)
	return err
}

func runCommand(ctx context.Context, run *Run) error {
	command, err := commandInput(run.rec)
	if err != nil {
		return err
	}
	limited, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	err = run.Exec(limited, func(ctx context.Context) *boundedexec.Cmd {
		return ShellCommand(ctx, run.dir(), command)
	})
	return boundedexec.StoppedAfter(ctx, commandTimeout, err)
}
