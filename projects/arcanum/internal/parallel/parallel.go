// Package parallel provides tiny, dependency-free helpers for running
// order-preserving, bounded-concurrency work over a slice.
//
// The per-repo git operations in Arcanum are I/O-bound: each call shells out to
// one or more git subprocesses (and sometimes the network). Running them in a
// serial loop makes wall time the sum of every repo's latency. These helpers fan
// the work out across a bounded worker pool while keeping results in input order,
// so callers observe no change in ordering.
package parallel

import "sync"

// KeyedMutex serializes work that shares the same key while letting work with
// distinct keys proceed concurrently. It is used to keep mutating git
// operations on aliases of the same repository (symlinks, duplicate config
// entries, linked worktrees) from racing on the same lock files, without
// serializing genuinely distinct repositories.
type KeyedMutex struct {
	mu sync.Mutex
	m  map[string]*sync.Mutex
}

// NewKeyedMutex returns a ready-to-use KeyedMutex.
func NewKeyedMutex() *KeyedMutex {
	return &KeyedMutex{m: make(map[string]*sync.Mutex)}
}

// Lock acquires the mutex for key and returns a function that releases it.
// Callers with the same key run one at a time; callers with different keys do
// not block each other.
func (k *KeyedMutex) Lock(key string) func() {
	k.mu.Lock()
	if k.m == nil {
		k.m = make(map[string]*sync.Mutex)
	}
	mu, ok := k.m[key]
	if !ok {
		mu = &sync.Mutex{}
		k.m[key] = mu
	}
	k.mu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// DefaultLimit is a sensible default worker count for I/O-bound per-repo work.
// The work spends most of its time waiting on git subprocesses, so modest
// oversubscription of CPUs keeps the pipeline saturated.
const DefaultLimit = 16

// Map applies fn to every element of items concurrently using DefaultLimit
// workers and returns the results in the same order as items.
func Map[T any, R any](items []T, fn func(int, T) R) []R {
	return MapLimit(items, DefaultLimit, fn)
}

// MapLimit applies fn to every element of items using at most limit concurrent
// workers and returns the results in the same order as items. A limit <= 0 is
// treated as DefaultLimit. When there are fewer items than the limit, only as
// many workers as items are started.
func MapLimit[T any, R any](items []T, limit int, fn func(int, T) R) []R {
	results := make([]R, len(items))
	if len(items) == 0 {
		return results
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > len(items) {
		limit = len(items)
	}

	indexes := make(chan int)
	var wg sync.WaitGroup
	wg.Add(limit)
	for w := 0; w < limit; w++ {
		go func() {
			defer wg.Done()
			for i := range indexes {
				results[i] = fn(i, items[i])
			}
		}()
	}
	for i := range items {
		indexes <- i
	}
	close(indexes)
	wg.Wait()

	return results
}
