package server

import (
	"sync"
	"testing"
)

func TestCommandLimiter_BasicAcquireRelease(t *testing.T) {
	cl := NewCommandLimiter(2, 5)

	if !cl.Acquire("repo1") {
		t.Fatal("expected first acquire to succeed")
	}
	if !cl.Acquire("repo1") {
		t.Fatal("expected second acquire for same repo to succeed")
	}
	if cl.Acquire("repo1") {
		t.Fatal("expected third acquire for same repo to fail (per-repo limit)")
	}

	cl.Release("repo1")
	if !cl.Acquire("repo1") {
		t.Fatal("expected acquire after release to succeed")
	}
}

func TestCommandLimiter_TotalLimit(t *testing.T) {
	cl := NewCommandLimiter(3, 2)

	if !cl.Acquire("repo1") {
		t.Fatal("expected first acquire to succeed")
	}
	if !cl.Acquire("repo2") {
		t.Fatal("expected second acquire for different repo to succeed")
	}
	if cl.Acquire("repo3") {
		t.Fatal("expected third acquire to fail (total limit)")
	}

	cl.Release("repo1")
	if !cl.Acquire("repo3") {
		t.Fatal("expected acquire after release to succeed")
	}
}

func TestCommandLimiter_PerRepoIsolation(t *testing.T) {
	cl := NewCommandLimiter(1, 10)

	if !cl.Acquire("repo1") {
		t.Fatal("first repo1 acquire should succeed")
	}
	if cl.Acquire("repo1") {
		t.Fatal("second repo1 acquire should fail")
	}
	// Different repo should succeed
	if !cl.Acquire("repo2") {
		t.Fatal("repo2 acquire should succeed independently")
	}
}

func TestCommandLimiter_Concurrent(t *testing.T) {
	cl := NewCommandLimiter(5, 10)
	var wg sync.WaitGroup
	acquired := make(chan bool, 20)

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			acquired <- cl.Acquire("repo1")
		}()
	}

	wg.Wait()
	close(acquired)

	successCount := 0
	for ok := range acquired {
		if ok {
			successCount++
		}
	}

	if successCount != 5 {
		t.Errorf("expected exactly 5 successful acquires (per-repo limit), got %d", successCount)
	}
}

func TestCommandLimiter_ReleaseUnknownRepo(t *testing.T) {
	cl := NewCommandLimiter(2, 5)
	// Should not panic
	cl.Release("nonexistent")
}
