package server

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
)

var errZellijMissing = exec.ErrNotFound

func TestParseZellijSessions(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []zellijSession
	}{
		{"empty", "", nil},
		{"whitespace_only", "   \n  \n", nil},
		{
			"single_running",
			"awesome-name [Created 5s ago]",
			[]zellijSession{{name: "awesome-name", exited: false}},
		},
		{
			"single_exited",
			"tasteful-tomato [Created 2h ago] (EXITED - attach to resurrect)",
			[]zellijSession{{name: "tasteful-tomato", exited: true}},
		},
		{
			"mixed_with_blank_lines",
			"live-one [Created 1s ago]\n\ndead-one [Created 9h ago] (EXITED - attach to resurrect)\n",
			[]zellijSession{
				{name: "live-one", exited: false},
				{name: "dead-one", exited: true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseZellijSessions(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d sessions, want %d (%v)", len(got), len(tt.want), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("session[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestParseAttachedSocketPaths(t *testing.T) {
	// A listening (01) socket and a connected (03) socket for an attached
	// session; an orphaned session has only a listening line.
	procNetUnix := strings.Join([]string{
		"Num               RefCount Protocol Flags    Type St Inode Path",
		"0000000000000000: 00000002 00000000 00010000 0001 01 111   /run/user/1000/zellij/0.43.1/attached",
		"0000000000000000: 00000003 00000000 00000000 0001 03 112   /run/user/1000/zellij/0.43.1/attached",
		"0000000000000000: 00000002 00000000 00010000 0001 01 113   /run/user/1000/zellij/0.43.1/orphan",
		"0000000000000000: 00000003 00000000 00000000 0001 03 114", // anonymous, no path
		"garbage line",
	}, "\n")

	got := parseAttachedSocketPaths(procNetUnix)
	if !got["/run/user/1000/zellij/0.43.1/attached"] {
		t.Error("attached socket should be detected as connected")
	}
	if got["/run/user/1000/zellij/0.43.1/orphan"] {
		t.Error("orphan socket (listening only) must NOT be detected as connected")
	}
	if len(got) != 1 {
		t.Errorf("expected exactly 1 attached path, got %d: %v", len(got), got)
	}
}

func TestSelectOrphanedSessions(t *testing.T) {
	sock := func(name string) string { return "/run/user/1000/zellij/0.43.1/" + name }
	servers := []zellijServerProc{
		{name: "orphan-old", socketPath: sock("orphan-old"), ppid: 1, age: 10 * time.Minute},
		{name: "attached", socketPath: sock("attached"), ppid: 1, age: 10 * time.Minute},
		{name: "has-parent", socketPath: sock("has-parent"), ppid: 4242, age: 10 * time.Minute},
		{name: "too-young", socketPath: sock("too-young"), ppid: 1, age: 5 * time.Second},
	}
	attached := map[string]bool{sock("attached"): true}

	got := selectOrphanedSessions(servers, attached, DefaultZellijMinAge)
	if len(got) != 1 || got[0].name != "orphan-old" {
		t.Fatalf("orphan selection = %v, want [orphan-old] (attached/parented/young must be excluded)", got)
	}
}

// fakeProc builds a fake /proc tree in dir containing the given zellij server
// processes plus one decoy non-zellij process and one zellij *client*. Each
// server's /proc/<pid> dir mtime is set so its age = ageByName.
func fakeProc(t *testing.T, servers map[string]fakeServer) string {
	t.Helper()
	root := t.TempDir()
	now := time.Now()
	pid := 1000

	mkProc := func(p int, cmdline string, ppid int, age time.Duration) {
		d := filepath.Join(root, strconv.Itoa(p))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "cmdline"), []byte(cmdline), 0o644); err != nil {
			t.Fatal(err)
		}
		stat := fmt.Sprintf("%d (zellij) S %d 0 0", p, ppid)
		if err := os.WriteFile(filepath.Join(d, "stat"), []byte(stat), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(d, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	for name, fs := range servers {
		sockArg := "/run/user/1000/zellij/0.43.1/" + name
		cmdline := strings.Join([]string{"/home/u/.cargo/bin/zellij", "--server", sockArg}, "\x00")
		mkProc(pid, cmdline, fs.ppid, fs.age)
		pid++
	}
	// Decoy: a non-zellij process.
	mkProc(pid, strings.Join([]string{"/bin/bash", "-l"}, "\x00"), 1, time.Hour)
	pid++
	// Decoy: a zellij CLIENT (no --server) must be ignored.
	mkProc(pid, strings.Join([]string{"/home/u/.cargo/bin/zellij", "attach", "some-session"}, "\x00"), 4242, time.Hour)
	// A non-numeric entry that must be skipped.
	if err := os.MkdirAll(filepath.Join(root, "self"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

type fakeServer struct {
	ppid int
	age  time.Duration
}

func TestScanZellijServers(t *testing.T) {
	root := fakeProc(t, map[string]fakeServer{
		"alpha": {ppid: 1, age: 9 * time.Minute},
		"beta":  {ppid: 5000, age: 1 * time.Minute},
	})
	saved := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = saved })

	servers := scanZellijServers(time.Now())
	if len(servers) != 2 {
		t.Fatalf("scanned %d servers, want 2 (client and non-zellij must be excluded): %+v", len(servers), servers)
	}
	byName := map[string]zellijServerProc{}
	for _, s := range servers {
		byName[s.name] = s
	}
	if a := byName["alpha"]; a.ppid != 1 || a.age < 8*time.Minute {
		t.Errorf("alpha = %+v, want ppid 1 and age ~9m", a)
	}
	if b := byName["beta"]; b.ppid != 5000 {
		t.Errorf("beta ppid = %d, want 5000", b.ppid)
	}
}

func TestReadPPID(t *testing.T) {
	dir := t.TempDir()
	// comm field contains spaces and parens to exercise the LastIndex(')') parse.
	statPath := filepath.Join(dir, "stat")
	if err := os.WriteFile(statPath, []byte("1234 (we (ird) ) S 1 0 0 0"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readPPID(statPath); got != 1 {
		t.Fatalf("readPPID = %d, want 1", got)
	}
	if got := readPPID(filepath.Join(dir, "missing")); got != 0 {
		t.Fatalf("readPPID(missing) = %d, want 0", got)
	}
	// A stat with no closing paren and too few fields → 0.
	noParen := filepath.Join(dir, "noparen")
	if err := os.WriteFile(noParen, []byte("123 zellij"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readPPID(noParen); got != 0 {
		t.Fatalf("readPPID(noparen) = %d, want 0", got)
	}
}

// writeFakeZellij creates a stub zellij script. `list-sessions` prints `listing`;
// `delete-session [--force] <name>` records the name to deletes.txt, but exits
// non-zero for a session named "fail-session". Returns script + deletes path.
func writeFakeZellij(t *testing.T, listing string) (script, deletesPath string) {
	t.Helper()
	dir := t.TempDir()
	deletesPath = filepath.Join(dir, "deletes.txt")
	sessionsPath := filepath.Join(dir, "sessions.txt")
	if err := os.WriteFile(sessionsPath, []byte(listing), 0o644); err != nil {
		t.Fatalf("writing sessions file: %v", err)
	}

	script = filepath.Join(dir, "zellij")
	body := "#!/bin/sh\n" +
		"if [ \"$1\" = \"list-sessions\" ]; then cat \"" + sessionsPath + "\"; exit 0; fi\n" +
		"if [ \"$1\" = \"delete-session\" ]; then\n" +
		"  shift\n" +
		"  [ \"$1\" = \"--force\" ] && shift\n" +
		"  if [ \"$1\" = \"fail-session\" ]; then exit 1; fi\n" +
		"  echo \"$1\" >> \"" + deletesPath + "\"\n" +
		"fi\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("writing fake zellij: %v", err)
	}
	return script, deletesPath
}

func stubZellijCommand(t *testing.T, script string) {
	t.Helper()
	saved := zellijCommand
	zellijCommand = func(ctx context.Context, _ string, args ...string) *boundedexec.Cmd {
		return boundedexec.Command(ctx, script, args...)
	}
	t.Cleanup(func() { zellijCommand = saved })
}

// setupReapEnv wires a fake /proc, a fake /proc/net/unix, and a fake zellij so a
// full reap can be exercised. attachedNames get a connected (03) socket line.
func setupReapEnv(t *testing.T, servers map[string]fakeServer, attachedNames []string, listing string) string {
	t.Helper()
	root := fakeProc(t, servers)
	savedRoot := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = savedRoot })

	var lines []string
	for name := range servers {
		sock := "/run/user/1000/zellij/0.43.1/" + name
		lines = append(lines, "0: 00000002 0 00010000 0001 01 1 "+sock)
	}
	for _, name := range attachedNames {
		sock := "/run/user/1000/zellij/0.43.1/" + name
		lines = append(lines, "0: 00000003 0 00000000 0001 03 2 "+sock)
	}
	unixDir := t.TempDir()
	unixPath := filepath.Join(unixDir, "unix")
	if err := os.WriteFile(unixPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	savedUnix := procNetUnixPath
	procNetUnixPath = unixPath
	t.Cleanup(func() { procNetUnixPath = savedUnix })

	script, deletes := writeFakeZellij(t, listing)
	stubZellijCommand(t, script)
	return deletes
}

func TestReapZellijSessions_OrphanedRunning(t *testing.T) {
	servers := map[string]fakeServer{
		"orphan-a":    {ppid: 1, age: 10 * time.Minute},
		"orphan-b":    {ppid: 1, age: 10 * time.Minute},
		"user-open":   {ppid: 1, age: 10 * time.Minute}, // attached → protected
		"with-parent": {ppid: 9000, age: 10 * time.Minute},
		"young":       {ppid: 1, age: 3 * time.Second},
	}
	deletes := setupReapEnv(t, servers, []string{"user-open"},
		"orphan-a [Created 1s ago]\norphan-b [Created 1s ago]\nuser-open [Created 1s ago]\nstale [Created 9h ago] (EXITED - attach to resurrect)")

	var log bytes.Buffer
	reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &log, DefaultZellijMinAge)

	// orphan-a, orphan-b (running orphans) + stale (EXITED) = 3.
	if reaped != 3 {
		t.Fatalf("reaped = %d, want 3 (two running orphans + one EXITED)", reaped)
	}

	deleted := strings.Fields(readFileString(t, deletes))
	deletedSet := map[string]bool{}
	for _, n := range deleted {
		deletedSet[n] = true
	}
	for _, want := range []string{"orphan-a", "orphan-b", "stale"} {
		if !deletedSet[want] {
			t.Errorf("expected %q to be reaped; deleted=%v", want, deleted)
		}
	}
	for _, never := range []string{"user-open", "with-parent", "young"} {
		if deletedSet[never] {
			t.Errorf("%q must NEVER be reaped (attached/parented/young)", never)
		}
	}

	if want := "scanned=5 protected=1 targeted=3 reaped=3"; !strings.Contains(log.String(), want) {
		t.Errorf("sweep log missing %q; got: %q", want, log.String())
	}
}

func TestReapZellijSessions_DeleteFailure(t *testing.T) {
	servers := map[string]fakeServer{"fail-session": {ppid: 1, age: 10 * time.Minute}}
	setupReapEnv(t, servers, nil, "fail-session [Created 1s ago]")

	var log bytes.Buffer
	if reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &log, DefaultZellijMinAge); reaped != 0 {
		t.Fatalf("reaped = %d, want 0 when delete fails", reaped)
	}
	if !strings.Contains(log.String(), "fail-session") {
		t.Errorf("expected a failure log mentioning fail-session, got: %q", log.String())
	}
}

func TestReapZellijSessions_ListErrorStillReapsOrphans(t *testing.T) {
	root := fakeProc(t, map[string]fakeServer{"lonely": {ppid: 1, age: 10 * time.Minute}})
	savedRoot := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = savedRoot })

	savedUnix := procNetUnixPath
	procNetUnixPath = filepath.Join(t.TempDir(), "does-not-exist")
	t.Cleanup(func() { procNetUnixPath = savedUnix })

	// zellij list-sessions fails, but the /proc orphan must still be reaped.
	dir := t.TempDir()
	deletes := filepath.Join(dir, "d.txt")
	script := filepath.Join(dir, "zellij")
	body := "#!/bin/sh\n" +
		"if [ \"$1\" = \"list-sessions\" ]; then exit 1; fi\n" +
		"if [ \"$1\" = \"delete-session\" ]; then shift; [ \"$1\" = \"--force\" ] && shift; echo \"$1\" >> \"" + deletes + "\"; fi\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	stubZellijCommand(t, script)

	if reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &bytes.Buffer{}, DefaultZellijMinAge); reaped != 1 {
		t.Fatalf("reaped = %d, want 1", reaped)
	}
	if got := strings.TrimSpace(readFileString(t, deletes)); got != "lonely" {
		t.Fatalf("deleted = %q, want lonely", got)
	}
}

func TestReapZellijSessions_NoZellijProcess(t *testing.T) {
	// /proc with no zellij servers and an empty session list → nothing reaped.
	deletes := setupReapEnv(t, map[string]fakeServer{}, nil, "")
	if reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &bytes.Buffer{}, DefaultZellijMinAge); reaped != 0 {
		t.Fatalf("reaped = %d, want 0", reaped)
	}
	if _, err := os.Stat(deletes); err == nil {
		t.Error("no delete-session should have been recorded")
	}
}

func TestReapZellijSessions_DedupOrphanAndExited(t *testing.T) {
	// A session that is both a running orphan AND listed as EXITED must be
	// reaped exactly once.
	servers := map[string]fakeServer{"dup": {ppid: 1, age: 10 * time.Minute}}
	deletes := setupReapEnv(t, servers, nil,
		"dup [Created 9h ago] (EXITED - attach to resurrect)")
	if reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &bytes.Buffer{}, DefaultZellijMinAge); reaped != 1 {
		t.Fatalf("reaped = %d, want 1 (deduped)", reaped)
	}
	if got := strings.Fields(readFileString(t, deletes)); len(got) != 1 {
		t.Fatalf("delete called %d times, want 1: %v", len(got), got)
	}
}

func TestReapZellijSessions_NoZellij(t *testing.T) {
	saved := lookPathFn
	lookPathFn = func(string, string) (string, error) { return "", errZellijMissing }
	t.Cleanup(func() { lookPathFn = saved })

	srv := New(&config.Config{}, nil, "test")
	if got := srv.ReapZellijSessions(t.Context()); got != 0 {
		t.Fatalf("ReapZellijSessions = %d, want 0 when zellij is missing", got)
	}
}

func TestReapZellijSessions_ServerMethod(t *testing.T) {
	servers := map[string]fakeServer{"reapme": {ppid: 1, age: 10 * time.Minute}}
	// setupReapEnv stubs zellijCommand to a real script; lookPathFn only needs to
	// return some path (zellijCommand ignores it).
	deletes := setupReapEnv(t, servers, nil, "reapme [Created 1s ago]")

	saved := lookPathFn
	lookPathFn = func(name, _ string) (string, error) {
		if name == "zellij" {
			return "/fake/zellij", nil
		}
		return "", errZellijMissing
	}
	t.Cleanup(func() { lookPathFn = saved })

	srv := New(&config.Config{}, nil, "test")
	if got := srv.ReapZellijSessions(t.Context()); got != 1 {
		t.Fatalf("ReapZellijSessions = %d, want 1", got)
	}
	if got := strings.TrimSpace(readFileString(t, deletes)); got != "reapme" {
		t.Fatalf("deleted = %q, want reapme", got)
	}
}

func TestStartZellijReaper_Disabled(t *testing.T) {
	var calls int32
	saved := zellijCommand
	zellijCommand = func(ctx context.Context, _ string, _ ...string) *boundedexec.Cmd {
		atomic.AddInt32(&calls, 1)
		return boundedexec.Command(ctx, "true")
	}
	t.Cleanup(func() { zellijCommand = saved })

	srv := New(&config.Config{}, nil, "test")
	done := srv.StartZellijReaper(context.Background(), 0, DefaultZellijMinAge)

	// A disabled reaper starts no goroutine, so its completion channel is
	// already closed — assert that instead of sleeping and hoping.
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("disabled reaper should report completion immediately")
	}
	if n := atomic.LoadInt32(&calls); n != 0 {
		t.Fatalf("expected reaper to be disabled, but it ran %d times", n)
	}
}

func TestStartZellijReaper_RunsAndStops(t *testing.T) {
	var listCalls int32
	script, _ := writeFakeZellij(t, "live [Created 1s ago]")

	saved := lookPathFn
	lookPathFn = func(name, _ string) (string, error) {
		if name == "zellij" {
			return script, nil
		}
		return "", errZellijMissing
	}
	t.Cleanup(func() { lookPathFn = saved })

	savedCmd := zellijCommand
	zellijCommand = func(ctx context.Context, _ string, args ...string) *boundedexec.Cmd {
		if len(args) > 0 && args[0] == "list-sessions" {
			atomic.AddInt32(&listCalls, 1)
		}
		return boundedexec.Command(ctx, script, args...)
	}
	t.Cleanup(func() { zellijCommand = savedCmd })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := New(&config.Config{}, nil, "test")
	done := srv.StartZellijReaper(ctx, 10*time.Millisecond, 0)

	// Poll rather than sleeping for a fixed budget: each sweep spawns a real
	// subprocess, so on a loaded machine the first tick can easily land later
	// than any hard-coded wall-clock deadline.
	waitForAtomic(t, &listCalls, 1)

	cancel()

	// Wait for the goroutine to actually finish its final shutdown sweep
	// rather than sampling the counter after a wall-clock delay: only then is
	// it safe for t.Cleanup to restore zellijCommand/lookPathFn, and only then
	// is the sweep count final.
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reaper did not stop within 10s of cancellation")
	}

	// The loop ran the startup sweep, at least one tick, and the final sweep;
	// once it has exited the count must not move again.
	settled := atomic.LoadInt32(&listCalls)
	if settled < 2 {
		t.Fatalf("expected a shutdown sweep in addition to the ticks, got %d", settled)
	}
	if n := atomic.LoadInt32(&listCalls); n != settled {
		t.Fatalf("reaper kept running after it reported completion: %d → %d", settled, n)
	}
}

// waitForAtomic blocks until counter reaches want, failing the test if it does
// not happen within a generous deadline.
func waitForAtomic(t *testing.T, counter *int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(counter) >= want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("expected counter to reach %d, got %d", want, atomic.LoadInt32(counter))
}

func TestZellijMinAge_ConfiguredAndDefault(t *testing.T) {
	srv := New(&config.Config{}, nil, "test")
	if got := srv.zellijMinAge(); got != DefaultZellijMinAge {
		t.Fatalf("zellijMinAge() default = %s, want %s", got, DefaultZellijMinAge)
	}
	srv.zellijReapMinAge = 90 * time.Second
	if got := srv.zellijMinAge(); got != 90*time.Second {
		t.Fatalf("zellijMinAge() = %s, want 90s", got)
	}
}

// hungDeleteZellij lists two exited sessions and never answers the removal of the
// first.
const hungDeleteZellij = `#!/bin/sh
if [ "$1" = "list-sessions" ]; then
  printf 'hung (EXITED)\nhealthy (EXITED)\n'
elif [ "$2" = "hung" ]; then
  exec sleep 60
fi
`

// setupHungZellij wires a machine without zellij servers and a zellij that hangs
// as hungDeleteZellij does.
func setupHungZellij(t *testing.T) {
	t.Helper()
	setupReapEnv(t, map[string]fakeServer{}, nil, "")
	stubZellijCommand(t, writeExecutable(t, t.TempDir(), "zellij", hungDeleteZellij))
	saved := lookPathFn
	lookPathFn = func(string, string) (string, error) { return "/fake/zellij", nil }
	t.Cleanup(func() { lookPathFn = saved })
}

// Each session has a deadline of its own, so that what one of them takes is not
// taken from the next.
func TestHungZellijSessionDoesNotStarveTheRest(t *testing.T) {
	setTimeout(t, &zellijTimeout, time.Second)
	setTimeout(t, &zellijFinalSweepTimeout, shortTimeout) // not for this sweep
	setupHungZellij(t)

	srv := New(&config.Config{}, nil, "test")
	within(t, func() {
		if reaped := srv.ReapZellijSessions(t.Context()); reaped != 1 {
			t.Errorf("reaped = %d, want the session after the hung one", reaped)
		}
	})
}

// The last sweep is what the end of the daemon waits for, so it has a deadline
// on the whole of it.
func TestZellijReaperBoundsTheSweepItEndsWith(t *testing.T) {
	setTimeout(t, &zellijTimeout, time.Minute)
	setTimeout(t, &zellijFinalSweepTimeout, 2*time.Second)
	setupHungZellij(t)
	var removals int32
	stub := zellijCommand
	zellijCommand = func(ctx context.Context, path string, args ...string) *boundedexec.Cmd {
		if args[0] == "delete-session" {
			atomic.AddInt32(&removals, 1)
		}
		return stub(ctx, path, args...)
	}
	t.Cleanup(func() { zellijCommand = stub })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv := New(&config.Config{}, nil, "test")
	done := srv.StartZellijReaper(ctx, time.Hour, 0)
	waitForAtomic(t, &removals, 1)
	cancel()

	within(t, func() { <-done })
	if got := atomic.LoadInt32(&removals); got < 2 {
		t.Errorf("removals = %d, want the last sweep to have tried as well", got)
	}
}

// The last sweep has to be over before the daemon stops waiting for it.
func TestLastZellijSweepEndsBeforeTheDaemonDoes(t *testing.T) {
	if zellijFinalSweepTimeout >= daemon.CloseTimeout {
		t.Errorf("the last sweep has %s, and the daemon closes in %s", zellijFinalSweepTimeout, daemon.CloseTimeout)
	}
}

// inUseZellij lists what is in the file "listing". A client attaches meanwhile if
// there is a file "attach" with its line of the socket table, and a session is
// active again, so deleted only by force, if there is a file "active".
const inUseZellij = `#!/bin/sh
cd '%[1]s'
if [ "$1" = "list-sessions" ]; then
  cat listing
  if [ -f attach ]; then cat attach >> '%[2]s'; fi
  exit 0
fi
echo "$*" >> calls
if [ -f active ] && [ "$2" != "--force" ]; then exit 1; fi
`

// A plan can be minutes old when a session's turn comes.
func TestReapZellijSessions_SessionInUseSinceThePlan(t *testing.T) {
	const attach = "\n0: 00000003 0 00000000 0001 03 2 /run/user/1000/zellij/0.43.1/back\n"
	orphan := map[string]fakeServer{"back": {ppid: 1, age: time.Hour}}
	exited := "back [Created 9h ago] (EXITED - attach to resurrect)\n"
	tests := []struct {
		name       string
		servers    map[string]fakeServer
		listing    string
		marker     string
		wantCalls  string
		wantReaped int
		wantLog    string
	}{
		{name: "orphan stays one", servers: orphan, wantCalls: "delete-session --force back", wantReaped: 1},
		{name: "orphan gets a client", servers: orphan, marker: "attach", wantLog: "a client has attached"},
		{name: "exited stays so", listing: exited, wantCalls: "delete-session back", wantReaped: 1},
		{
			name: "exited is resurrected", listing: exited, marker: "active",
			wantCalls: "delete-session back", wantLog: `failed to delete session "back"`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setupReapEnv(t, tc.servers, nil, "")
			dir := t.TempDir()
			files := map[string]string{"listing": tc.listing}
			if tc.marker != "" {
				files[tc.marker] = attach
			}
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			script := fmt.Sprintf(inUseZellij, dir, procNetUnixPath)
			stubZellijCommand(t, writeExecutable(t, dir, "zellij", script))

			var log bytes.Buffer
			reaped := reapZellijSessions(t.Context(), "/fake/zellij", nil, &log, DefaultZellijMinAge)

			if reaped != tc.wantReaped {
				t.Errorf("reaped = %d, want %d", reaped, tc.wantReaped)
			}
			if calls := strings.TrimSpace(readFileString(t, filepath.Join(dir, "calls"))); calls != tc.wantCalls {
				t.Errorf("zellij %q, want %q", calls, tc.wantCalls)
			}
			if !strings.Contains(log.String(), tc.wantLog) {
				t.Errorf("log = %q, want %q", log.String(), tc.wantLog)
			}
		})
	}
}

// --- small helpers ---

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
