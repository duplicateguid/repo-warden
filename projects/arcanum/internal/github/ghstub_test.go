package github

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Shared gh-stub plumbing for this package's tests.
//
// WHY THIS EXISTS: writing an executable and then running it is racy when other
// goroutines are forking concurrently, which is exactly what a package full of
// `t.Parallel()` tests that shell out to `gh` does. The kernel refuses to exec a
// file that any process holds open for writing (ETXTBSY). os.WriteFile's fd is
// open only briefly, but a fork during that window gives the child a copy of it;
// the fd stays open in the child until its own exec closes it, and until then
// our exec of that file fails with "text file busy". The victim is whichever
// test happens to be starting a process, so the failure moves around and reads
// like a bug in the code under test rather than in the harness. This is
// golang/go#22315.
//
// WHAT DOES NOT FIX IT: giving each test its own stub path (already true here,
// every helper uses t.TempDir) and writing to a temp name then os.Rename-ing it
// into place. ETXTBSY is charged to the inode's writer count, and neither a
// fresh path nor a rename changes the inode. Both were measured: with 8
// background forkers, unique paths failed 59/300 and rename 54/300, i.e. no
// improvement.
//
// WHAT THIS DOES: after writing the stub, run it once with a sentinel argument
// that makes it exit immediately, retrying while that run reports ETXTBSY. A
// successful run proves no process holds a write fd on the inode any more, and
// nothing ever opens the stub for writing again, so every later exec is safe.
// Same measurement: 0/300. This removes the race without giving up t.Parallel,
// which matters across a 3300-test suite.

// stubWarmupArg is passed to a stub to make it exit before doing anything. No
// production call site passes it, so the guard is unreachable in a real run.
const stubWarmupArg = "__gh_stub_warmup__"

// stubWarmupTimeout bounds the retry loop. The window is microseconds; a stub
// still busy after this long means something else is wrong and the test should
// say so rather than spin.
const stubWarmupTimeout = 30 * time.Second

// writeGHStub writes script to a fresh temp dir as an executable `gh` and
// returns its path, guaranteeing the result can actually be exec'd.
func writeGHStub(t *testing.T, script string) string {
	t.Helper()
	return writeGHStubAt(t, filepath.Join(t.TempDir(), "gh"), script)
}

// writeGHStubAt is writeGHStub with a caller-chosen path, for stubs that need
// to sit beside a fixture file.
func writeGHStubAt(t *testing.T, path, script string) string {
	t.Helper()
	// Every stub in this package is a POSIX shell script, so the whole harness
	// is unusable on Windows rather than any one test being. The guard sits here
	// rather than in individual tests for that reason: it arrived on two of them
	// in issue_body_bounds_test.go, which left the other several dozen to fail
	// obscurely instead of skipping cleanly.
	if runtime.GOOS == "windows" {
		t.Skip("the gh stubs are POSIX shell scripts")
	}
	if err := os.WriteFile(path, []byte(guardScript(script)), 0o755); err != nil {
		t.Fatalf("writing gh stub: %v", err)
	}
	waitExecutable(t, path)
	return path
}

// guardScript inserts the warm-up early-exit directly after the shebang, so the
// probe cannot reach the body and trigger a stub's side effects (arg captures,
// append-only logs) that the test is about to assert on.
func guardScript(script string) string {
	guard := "if [ \"$1\" = \"" + stubWarmupArg + "\" ]; then exit 0; fi\n"
	if !strings.HasPrefix(script, "#!") {
		return "#!/bin/sh\n" + guard + script
	}
	shebang, body, found := strings.Cut(script, "\n")
	if !found {
		return script + "\n" + guard
	}
	return shebang + "\n" + guard + body
}

// waitExecutable blocks until the stub can be exec'd without ETXTBSY.
func waitExecutable(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(stubWarmupTimeout)
	for {
		err := exec.Command(path, stubWarmupArg).Run()
		if err == nil {
			return
		}
		if !errors.Is(err, syscall.ETXTBSY) {
			t.Fatalf("gh stub %s is not runnable: %v", path, err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("gh stub %s still reported ETXTBSY after %s", path, stubWarmupTimeout)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestWriteGHStubSurvivesConcurrentForks is the regression guard for the fix
// described at the top of this file.
//
// It reproduces the race deliberately instead of waiting for it: background
// goroutines fork continuously while the test writes and runs stub after stub,
// which is the shape that makes ETXTBSY likely. Against a helper that writes an
// executable and runs it directly this fails within a few iterations; with the
// warm-up it does not fail. If someone simplifies writeGHStub back to a bare
// os.WriteFile, this test goes red immediately rather than seeding an
// intermittent failure somewhere else in the package.
func TestWriteGHStubSurvivesConcurrentForks(t *testing.T) {
	t.Parallel()

	stop := make(chan struct{})
	var forkers sync.WaitGroup
	for range 6 {
		forkers.Add(1)
		go func() {
			defer forkers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = exec.Command("/bin/true").Run()
					// Throttled: the race needs fork pressure, not a busy
					// loop. This still catches a reverted helper on every
					// run (measured) while leaving CPU for the rest of the
					// suite, which runs in parallel with this test.
					time.Sleep(200 * time.Microsecond)
				}
			}
		}()
	}
	t.Cleanup(func() {
		close(stop)
		forkers.Wait()
	})

	for i := range 40 {
		gh := writeGHStub(t, "#!/bin/sh\nprintf 'ok'\n")
		out, err := exec.Command(gh).Output()
		if err != nil {
			t.Fatalf("iteration %d: running the stub failed: %v", i, err)
		}
		if string(out) != "ok" {
			t.Fatalf("iteration %d: stub output = %q, want \"ok\"", i, out)
		}
	}
}

// TestGuardScript checks the warm-up guard lands where it must: after the
// shebang (so the kernel still sees it) and before the body (so the probe
// cannot trigger a stub's side effects).
func TestGuardScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		script string
		want   string
	}{
		{
			name:   "inserts after a shebang",
			script: "#!/bin/sh\nbody\n",
			want:   "#!/bin/sh\nif [ \"$1\" = \"" + stubWarmupArg + "\" ]; then exit 0; fi\nbody\n",
		},
		{
			name:   "adds a shebang when absent",
			script: "body\n",
			want:   "#!/bin/sh\nif [ \"$1\" = \"" + stubWarmupArg + "\" ]; then exit 0; fi\nbody\n",
		},
		{
			name:   "handles a shebang with no trailing newline",
			script: "#!/bin/sh",
			want:   "#!/bin/sh\nif [ \"$1\" = \"" + stubWarmupArg + "\" ]; then exit 0; fi\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := guardScript(tc.script); got != tc.want {
				t.Errorf("guardScript(%q) = %q, want %q", tc.script, got, tc.want)
			}
		})
	}
}

// TestWriteGHStubGuardDoesNotRunBody pins the property that makes the warm-up
// safe for stubs with side effects: the probe must not reach the body. The
// append-only call log in gateGHStub would otherwise carry a phantom entry and
// corrupt assertions about which gh calls were made.
func TestWriteGHStubGuardDoesNotRunBody(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	gh := writeGHStubAt(t, filepath.Join(dir, "gh"), "#!/bin/sh\necho ran >> \""+marker+"\"\n")

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("warm-up executed the stub body: marker exists (stat err = %v)", err)
	}
	if err := exec.Command(gh).Run(); err != nil {
		t.Fatalf("running the stub: %v", err)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("reading marker: %v", err)
	}
	if string(data) != "ran\n" {
		t.Errorf("marker = %q, want exactly one entry", data)
	}
}
