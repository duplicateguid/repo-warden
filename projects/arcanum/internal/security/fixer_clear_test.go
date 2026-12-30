package security

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// A request to clear that finds another to have taken the slot, after it looked,
// waits for that one: the fix is cleared, so neither is refused.
func TestClearFixWaitsForAClearThatGotThereFirst(t *testing.T) {
	f := newTestFixer(t)
	running, ok := f.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}
	// The other request arrives while this one cancels the running fix.
	running.cancel = func() {
		if _, ok := f.startDiscarding(testResumeRepoID); !ok {
			t.Error("the other request got no slot")
		}
	}

	cleared := make(chan error, 1)
	go func() { cleared <- f.ClearFix(t.Context(), testResumeRepoID) }()
	select {
	case err := <-cleared:
		t.Fatalf("ClearFix() = %v before the cancelled run had ended", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(running.ended)

	if err := within(t, func() error { return <-cleared }); err != nil {
		t.Errorf("ClearFix() = %v, want nil", err)
	}
}

func TestClearFixesAtOnceAreNotRefused(t *testing.T) {
	const rounds, requests = 200, 4
	f := newTestFixer(t)
	for range rounds {
		var wg sync.WaitGroup
		for range requests {
			wg.Go(func() {
				if err := f.ClearFix(t.Context(), testResumeRepoID); err != nil {
					t.Errorf("ClearFix() = %v", err)
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}

// A clear that panics does not leave the repository clearing for good.
func TestClearFixThatPanicsFreesTheRepository(t *testing.T) {
	const panicking = "reading its state"
	f := newTestFixer(t)
	f.log = func(format string, _ ...any) {
		if strings.Contains(format, panicking) {
			panic(panicking)
		}
	}
	path, err := f.store.fixFilePath(testResumeRepoID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := within(t, func() error { return f.ClearFix(t.Context(), testResumeRepoID) }); err != nil {
		t.Fatalf("ClearFix() = %v", err)
	}
	if f.IsClearing(testResumeRepoID) {
		t.Error("IsClearing() = true, want false after the panic")
	}
	if _, ok := f.claimFixSlot(testResumeRepoID, "test"); !ok {
		t.Error("no fix can be started after the panic")
	}
}
