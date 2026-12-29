// Package background runs goroutines that can be stopped and waited for
// together, so that a process can end without cutting its own work off.
//
// Entry points: NewGroup, Group.Go, Group.Stop and Wait.
package background

import (
	"context"
	"sync"
)

// Group is a set of goroutines that share a context. Stop asks them to end, and
// Close says when they have.
type Group struct {
	ctx    context.Context
	cancel context.CancelCauseFunc

	mu      sync.Mutex
	running int
	closed  bool
	idle    chan struct{} // closed once the group is closed and nothing runs
}

// NewGroup returns a Group in which nothing runs.
func NewGroup() *Group {
	ctx, cancel := context.WithCancelCause(context.Background())
	return &Group{ctx: ctx, cancel: cancel, idle: make(chan struct{})}
}

// Context ends when the group is stopped, with the cause given to Stop.
func (g *Group) Context() context.Context { return g.ctx }

// Go runs fn in a goroutine of its own, and reports whether it does: a closed
// group starts nothing. fn is given the group's context, which may have ended.
func (g *Group) Go(fn func(ctx context.Context)) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.running++
	go func() {
		defer g.done()
		fn(g.ctx)
	}()
	return true
}

// Stop ends the group's context. What still has to be done after that, such as
// saving a result, can be started until Close.
func (g *Group) Stop(cause error) { g.cancel(cause) }

// Close has Go refuse from now on, and returns a channel that is closed once
// nothing runs. It does not stop what does.
func (g *Group) Close() (idle <-chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed {
		g.closed = true
		g.closeIfIdle()
	}
	return g.idle
}

func (g *Group) done() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running--
	if g.closed {
		g.closeIfIdle()
	}
}

func (g *Group) closeIfIdle() {
	if g.running == 0 {
		close(g.idle)
	}
}

// Wait waits for every channel in ended to be closed, and reports whether they
// all were before ctx ended.
func Wait(ctx context.Context, ended ...<-chan struct{}) bool {
	for _, one := range ended {
		select {
		case <-one:
			continue
		default:
		}
		select {
		case <-one:
		case <-ctx.Done():
			return false
		}
	}
	return true
}
