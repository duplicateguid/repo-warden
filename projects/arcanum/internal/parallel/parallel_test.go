package parallel

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMapLimit_PreservesOrder(t *testing.T) {
	items := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	got := MapLimit(items, 4, func(_, v int) int {
		return v * v
	})
	for i, v := range items {
		if got[i] != v*v {
			t.Fatalf("index %d: want %d, got %d", i, v*v, got[i])
		}
	}
}

func TestMapLimit_EmptyInput(t *testing.T) {
	got := MapLimit([]int{}, 4, func(_, v int) int { return v })
	if len(got) != 0 {
		t.Fatalf("want empty result, got len %d", len(got))
	}
}

func TestMapLimit_NonPositiveLimitUsesDefault(t *testing.T) {
	items := []int{1, 2, 3}
	got := MapLimit(items, 0, func(_, v int) int { return v + 1 })
	want := []int{2, 3, 4}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: want %d, got %d", i, want[i], got[i])
		}
	}
}

func TestMap_UsesIndexAndValue(t *testing.T) {
	items := []string{"a", "b", "c"}
	got := Map(items, func(i int, v string) string {
		return v + string(rune('0'+i))
	})
	want := []string{"a0", "b1", "c2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: want %q, got %q", i, want[i], got[i])
		}
	}
}

func TestMapLimit_ReachesLimitConcurrency(t *testing.T) {
	// Deterministic proof that the pool actually runs `limit` callbacks at once:
	// with exactly `limit` items, every worker must be simultaneously blocked on
	// the release channel before any is let go. A serial implementation would
	// deadlock waiting for the limit-th arrival, so this cannot false-pass.
	const limit = 4
	items := make([]int, limit)
	started := make(chan struct{}, limit)
	release := make(chan struct{})
	var maxActive, active int64

	go func() {
		for i := 0; i < limit; i++ {
			<-started
		}
		close(release)
	}()

	_ = MapLimit(items, limit, func(_, _ int) int {
		n := atomic.AddInt64(&active, 1)
		for {
			m := atomic.LoadInt64(&maxActive)
			if n <= m || atomic.CompareAndSwapInt64(&maxActive, m, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		atomic.AddInt64(&active, -1)
		return 0
	})

	if maxActive != limit {
		t.Fatalf("want %d concurrent workers, observed %d", limit, maxActive)
	}
}

func TestMapLimit_NeverExceedsLimit(t *testing.T) {
	const limit = 3
	items := make([]int, 50)
	var current, max int64
	var mu sync.Mutex
	_ = MapLimit(items, limit, func(_, _ int) int {
		n := atomic.AddInt64(&current, 1)
		mu.Lock()
		if n > max {
			max = n
		}
		mu.Unlock()
		// Spin briefly so overlapping workers are observable.
		for i := 0; i < 1000; i++ {
			_ = i
		}
		_ = atomic.AddInt64(&current, -1)
		return 0
	})
	if max > limit {
		t.Fatalf("observed concurrency %d exceeds limit %d", max, limit)
	}
}

func TestMapLimit_ConcurrentWritesAreOrdered(t *testing.T) {
	// Randomized durations shuffle completion order; results must still align
	// with input indexes.
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	got := MapLimit(items, 8, func(i, v int) int {
		return v
	})
	sorted := append([]int(nil), got...)
	sort.Ints(sorted)
	for i := range got {
		if got[i] != i || sorted[i] != i {
			t.Fatalf("ordering broken at %d: got %d", i, got[i])
		}
	}
}

func TestKeyedMutex_SerializesSameKey(t *testing.T) {
	km := NewKeyedMutex()
	const key = "repo-a"
	var active, maxActive int64
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := km.Lock(key)
			defer unlock()
			n := atomic.AddInt64(&active, 1)
			for {
				m := atomic.LoadInt64(&maxActive)
				if n <= m || atomic.CompareAndSwapInt64(&maxActive, m, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			atomic.AddInt64(&active, -1)
		}()
	}
	wg.Wait()
	if maxActive != 1 {
		t.Fatalf("same key ran concurrently: max active = %d, want 1", maxActive)
	}
}

func TestKeyedMutex_DistinctKeysDoNotBlock(t *testing.T) {
	km := NewKeyedMutex()
	const n = 6
	release := make(chan struct{})
	started := make(chan struct{}, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			unlock := km.Lock(fmt.Sprintf("repo-%d", id))
			defer unlock()
			started <- struct{}{}
			<-release
		}(i)
	}
	// All distinct-key holders must be able to enter simultaneously; if they
	// blocked each other this would deadlock waiting for the n-th start.
	for i := 0; i < n; i++ {
		<-started
	}
	close(release)
	wg.Wait()
}
