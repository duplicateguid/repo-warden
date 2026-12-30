// Package repolock keeps two operations of one process from changing the same
// repository at once. Whatever moves HEAD, rewrites a branch or removes a
// worktree holds the repository first. It does not reach another process, such
// as an arc command run beside the daemon.
//
// Entry points: New, Locks.Acquire and Locks.AcquireWorktree.
package repolock

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"udit.ca/arcanum/internal/git"
)

// ErrBusy says that the checkout is already being changed, or waits to be.
var ErrBusy = errors.New("already syncing")

// ErrClosed says that no repository can be held any more, since the process is
// about to end.
var ErrClosed = errors.New("not started: Arcanum is stopping or restarting")

// Locks holds the repositories of one process. There is one for the daemon.
type Locks struct {
	mu sync.Mutex
	// checkouts are the working trees that are held or waited for.
	checkouts map[string]bool
	// turns has one slot per repository, taken while a worktree of it is held.
	turns map[string]chan struct{}
	// closed is closed by Close, and idle once nothing is held after that.
	closed, idle chan struct{}
}

// New returns a Locks that holds nothing.
func New() *Locks {
	return &Locks{
		checkouts: map[string]bool{}, turns: map[string]chan struct{}{},
		closed: make(chan struct{}), idle: make(chan struct{}),
	}
}

// Close has Acquire refuse with ErrClosed from now on, also for those that wait,
// and returns a channel that is closed once nothing is held. What is held stays
// so until it is released.
func (l *Locks) Close() (idle <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.Closed() {
		close(l.closed)
		l.closeIfIdle()
	}
	return l.idle
}

// Closed reports whether Close was called.
func (l *Locks) Closed() bool {
	select {
	case <-l.closed:
		return true
	default:
		return false
	}
}

func (l *Locks) closeIfIdle() {
	if len(l.checkouts) == 0 {
		close(l.idle)
	}
}

// Acquire holds the checkout at repoPath until release is called.
//
// A checkout that is held already, by this path or an alias of it, is not waited
// for: the error is ErrBusy. Another worktree of the same repository is waited
// for, since the two share refs that a fetch or a rebase writes, and each has
// its own work to do. So no more wait than a repository has checkouts. Ending
// ctx ends the wait, and so does Close. Ending ctx does nothing else: a
// repository that is free is had whether or not ctx has ended.
func (l *Locks) Acquire(ctx context.Context, repoPath string) (release func(), err error) {
	return l.AcquireWorktree(ctx, repoPath, repoPath)
}

// AcquireWorktree is Acquire for a change that the repository at repoPath makes
// to one of its worktrees, such as removing it: the checkout held is
// worktreePath, and it is repoPath that says which repository takes its turn.
// A worktree whose directory is gone cannot say that itself.
//
// Use it instead of holding both paths: a second Acquire of one repository waits
// for the first one forever.
func (l *Locks) AcquireWorktree(ctx context.Context, repoPath, worktreePath string) (release func(), err error) {
	checkout := git.CanonicalPath(worktreePath)
	if err := l.claim(checkout); err != nil {
		return nil, err
	}
	// Outside the mutex, for it runs git. Not ended with ctx: without git's
	// answer the worktrees of a repository would not be known for that.
	turn := l.turn(git.CanonicalRepoKey(context.WithoutCancel(ctx), repoPath))
	if err := l.takeTurn(ctx, turn); err != nil {
		l.unclaim(checkout)
		return nil, err
	}
	return sync.OnceFunc(func() {
		// The turn first: a new claim of this checkout then finds it free.
		<-turn
		l.unclaim(checkout)
	}), nil
}

// takeTurn fills the slot, at once if it is empty, and otherwise when it is or
// not at all if ctx ends or l is closed first.
func (l *Locks) takeTurn(ctx context.Context, turn chan struct{}) error {
	select {
	case turn <- struct{}{}:
		return nil
	default:
	}
	select {
	case turn <- struct{}{}:
		if !l.Closed() {
			return nil
		}
		<-turn // both happened at once
		return ErrClosed
	case <-l.closed:
		return ErrClosed
	case <-ctx.Done():
		return fmt.Errorf("waiting for another worktree of the repository: %w", ctx.Err())
	}
}

// claim marks a checkout as taken, unless it is already.
func (l *Locks) claim(checkout string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Closed() {
		return ErrClosed
	}
	if l.checkouts[checkout] {
		return ErrBusy
	}
	l.checkouts[checkout] = true
	return nil
}

func (l *Locks) unclaim(checkout string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.checkouts, checkout)
	if l.Closed() {
		l.closeIfIdle()
	}
}

func (l *Locks) turn(repository string) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	turn, ok := l.turns[repository]
	if !ok {
		turn = make(chan struct{}, 1)
		l.turns[repository] = turn
	}
	return turn
}
