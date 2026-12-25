package server

import "sync"

// CommandLimiter enforces concurrency limits on command execution,
// both per-repo and globally.
type CommandLimiter struct {
	mu         sync.Mutex
	perRepo    map[string]int
	total      int
	maxPerRepo int
	maxTotal   int
}

// NewCommandLimiter creates a limiter with the given per-repo and total caps.
func NewCommandLimiter(maxPerRepo, maxTotal int) *CommandLimiter {
	return &CommandLimiter{
		perRepo:    make(map[string]int),
		maxPerRepo: maxPerRepo,
		maxTotal:   maxTotal,
	}
}

// Acquire attempts to reserve a slot for the given repo. Returns true if the
// slot was acquired, false if limits would be exceeded.
func (cl *CommandLimiter) Acquire(repoID string) bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()

	if cl.total >= cl.maxTotal {
		return false
	}
	if cl.perRepo[repoID] >= cl.maxPerRepo {
		return false
	}

	cl.total++
	cl.perRepo[repoID]++
	return true
}

// Release frees a slot for the given repo.
func (cl *CommandLimiter) Release(repoID string) {
	cl.mu.Lock()
	defer cl.mu.Unlock()

	if cl.perRepo[repoID] > 0 {
		cl.perRepo[repoID]--
		if cl.perRepo[repoID] == 0 {
			delete(cl.perRepo, repoID)
		}
	}
	if cl.total > 0 {
		cl.total--
	}
}
