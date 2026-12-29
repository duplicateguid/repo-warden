// Package parallel provides tiny, dependency-free helpers for running
// order-preserving, bounded-concurrency work over a slice.
//
// The per-repo git operations in Arcanum are I/O-bound: each call shells out to
// one or more git subprocesses (and sometimes the network). Running them in a
// serial loop makes wall time the sum of every repo's latency. These helpers fan
// the work out across a bounded worker pool while keeping results in input order,
// so callers observe no change in ordering.
//
// Entry points: Map and MapLimit.
package parallel

import "sync"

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
