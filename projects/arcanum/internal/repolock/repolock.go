// Package repolock keeps two operations of one process from changing the same
// repository at once. Whatever moves HEAD, stashes or rewrites a branch holds
// the repository first. It does not reach another process, such as an arc
// command run beside the daemon.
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

// Locks holds the repositories of one process. There is one for the daemon.
type Locks struct {
	mu sync.Mutex
	// checkouts are the working trees that are held or waited for.
	checkouts map[string]bool
	// turns has one slot per repository, taken while a worktree of it is held.
	turns map[string]chan struct{}
}

// New returns a Locks that holds nothing.
func New() *Locks {
	return &Locks{checkouts: map[string]bool{}, turns: map[string]chan struct{}{}}
}

// Acquire holds the checkout at repoPath until release is called.
//
// A checkout that is held already, by this path or an alias of it, is not waited
// for: the error is ErrBusy. Another worktree of the same repository is waited
// for, since the two share refs that a fetch or a rebase writes, and each has
// its own work to do. So no more wait than a repository has checkouts. Ending
// ctx ends the wait.
func (l *Locks) Acquire(ctx context.Context, repoPath string) (release func(), err error) {
	checkout := git.CanonicalPath(repoPath)
	if !l.claim(checkout) {
		return nil, ErrBusy
	}
	// Outside the mutex, for it runs git.
	turn := l.turn(git.CanonicalRepoKey(ctx, repoPath))
	select {
	case turn <- struct{}{}:
	case <-ctx.Done():
		l.unclaim(checkout)
		return nil, fmt.Errorf("waiting for another worktree of the repository: %w", ctx.Err())
	}
	return sync.OnceFunc(func() {
		// The turn first: a new claim of this checkout then finds it free.
		<-turn
		l.unclaim(checkout)
	}), nil
}

// claim marks a checkout as taken, and is false when it is already.
func (l *Locks) claim(checkout string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.checkouts[checkout] {
		return false
	}
	l.checkouts[checkout] = true
	return true
}

func (l *Locks) unclaim(checkout string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.checkouts, checkout)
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
