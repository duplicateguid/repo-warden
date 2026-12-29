package server

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/shellenv"
)

// DefaultZellijReapInterval is how often the daemon sweeps for orphaned Zellij
// sessions while running.
const DefaultZellijReapInterval = 5 * time.Minute

// DefaultZellijMinAge is the minimum age an orphaned session's server must reach
// before it is reaped. It guards against racing a legitimately-launching session
// whose client socket has not yet connected.
const DefaultZellijMinAge = 2 * time.Minute

// zellijSweepTimeout bounds a whole sweep. What is left is for the next one.
const zellijSweepTimeout = time.Minute

// procUnixStateConnected is the St (state) value in /proc/net/unix for an
// established connection. A zellij session socket with such an entry has a live
// client attached and must never be reaped.
const procUnixStateConnected = "03"

// Overridable seams for testing.
var (
	// zellijTimeout bounds one zellij command, which waits for an answer from the
	// session's server.
	zellijTimeout = 10 * time.Second
	// zellijCommand builds the command used to talk to the zellij binary.
	zellijCommand = boundedexec.Command
	// procRoot is the /proc mount used to discover zellij server processes.
	procRoot = "/proc"
	// procNetUnixPath is the unix-socket connection table.
	procNetUnixPath = "/proc/net/unix"
	// timeNow returns the current time (for computing process age).
	timeNow = time.Now
)

// zellijSession is a single entry parsed from `zellij list-sessions`.
type zellijSession struct {
	name   string
	exited bool
}

// zellijServerProc is a running `zellij --server <socket>` process.
type zellijServerProc struct {
	pid        int
	ppid       int
	name       string // session name (basename of the socket path)
	socketPath string
	age        time.Duration
}

// parseZellijSessions parses the output of `zellij list-sessions --no-formatting`.
// Each line looks like "name [Created ...]" for a live session, or
// "name [Created ...] (EXITED - attach to resurrect)" for a dead one.
func parseZellijSessions(out string) []zellijSession {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	sessions := make([]zellijSession, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		sessions = append(sessions, zellijSession{
			name:   fields[0],
			exited: strings.Contains(line, "EXITED"),
		})
	}
	return sessions
}

// runZellij runs one zellij command and returns its stdout.
func runZellij(ctx context.Context, zellijPath string, env []string, args ...string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, zellijTimeout)
	defer cancel()
	cmd := zellijCommand(limited, zellijPath, args...).KillGroup()
	cmd.Env = env
	out, err := cmd.Output()
	return out, boundedexec.StoppedAfter(ctx, zellijTimeout, err)
}

// listZellijSessions returns the sessions currently known to Zellij.
func listZellijSessions(ctx context.Context, zellijPath string, env []string) ([]zellijSession, error) {
	out, err := runZellij(ctx, zellijPath, env, "list-sessions", "--no-formatting")
	if err != nil {
		return nil, err
	}
	return parseZellijSessions(string(out)), nil
}

// parseAttachedSocketPaths returns the set of unix-socket paths that currently
// have at least one established (connected) endpoint, per /proc/net/unix. A
// zellij session socket appearing here has a live client attached.
func parseAttachedSocketPaths(procNetUnix string) map[string]bool {
	attached := make(map[string]bool)
	for _, line := range strings.Split(procNetUnix, "\n") {
		fields := strings.Fields(line)
		// Fields: Num RefCount Protocol Flags Type St Inode Path
		if len(fields) < 8 {
			continue
		}
		if fields[5] == procUnixStateConnected {
			attached[fields[7]] = true
		}
	}
	return attached
}

// readProcNetUnix reads the unix-socket connection table, returning "" on error.
func readProcNetUnix() string {
	data, err := os.ReadFile(procNetUnixPath)
	if err != nil {
		return ""
	}
	return string(data)
}

// zellijServerSocket extracts the session socket path from a process cmdline
// file if the process is a `zellij --server <socket>`. Client processes (which
// have no --server flag) return ok=false.
func zellijServerSocket(cmdlinePath string) (string, bool) {
	data, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return "", false
	}
	args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
	if len(args) == 0 || !strings.HasSuffix(args[0], "zellij") {
		return "", false
	}
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--server" && strings.Contains(args[i+1], "/zellij/") {
			return args[i+1], true
		}
	}
	return "", false
}

// readPPID parses the parent PID from a /proc/<pid>/stat file. The comm field
// (in parentheses) may contain spaces, so fields are read after the last ')'.
func readPPID(statPath string) int {
	data, err := os.ReadFile(statPath)
	if err != nil {
		return 0
	}
	s := string(data)
	idx := strings.LastIndex(s, ")")
	if idx < 0 {
		return 0
	}
	fields := strings.Fields(s[idx+1:])
	// After comm: [0]=state, [1]=ppid.
	if len(fields) < 2 {
		return 0
	}
	ppid, _ := strconv.Atoi(fields[1])
	return ppid
}

// readZellijServerProc reads a single process directory and returns a
// zellijServerProc if it is a zellij server.
func readZellijServerProc(pid int, now time.Time) (zellijServerProc, bool) {
	dir := filepath.Join(procRoot, strconv.Itoa(pid))
	socketPath, ok := zellijServerSocket(filepath.Join(dir, "cmdline"))
	if !ok {
		return zellijServerProc{}, false
	}
	var age time.Duration
	if fi, statErr := os.Stat(dir); statErr == nil {
		age = now.Sub(fi.ModTime())
	}
	return zellijServerProc{
		pid:        pid,
		ppid:       readPPID(filepath.Join(dir, "stat")),
		name:       filepath.Base(socketPath),
		socketPath: socketPath,
		age:        age,
	}, true
}

// scanZellijServers walks procRoot and returns the running `zellij --server`
// processes, with parent PID, session socket path and age.
func scanZellijServers(now time.Time) []zellijServerProc {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil
	}
	var servers []zellijServerProc
	for _, e := range entries {
		pid, convErr := strconv.Atoi(e.Name())
		if convErr != nil {
			continue
		}
		if proc, ok := readZellijServerProc(pid, now); ok {
			servers = append(servers, proc)
		}
	}
	return servers
}

// selectOrphanedSessions returns the names of running sessions that are safe to
// reap: their socket has no attached client, their server has been re-parented
// to init (ppid 1, i.e. the spawning process is gone), and they are at least
// minAge old (so a mid-launch session is not caught before its client connects).
func selectOrphanedSessions(servers []zellijServerProc, attached map[string]bool, minAge time.Duration) []string {
	orphans := make([]string, 0, len(servers))
	for _, s := range servers {
		switch {
		case attached[s.socketPath]:
			// A client is attached — never reap.
		case s.ppid != 1:
			// Spawning parent still alive.
		case s.age < minAge:
			// Too young; may be mid-launch.
		default:
			orphans = append(orphans, s.name)
		}
	}
	return orphans
}

// zellijSweep summarizes one reap pass for observable logging.
type zellijSweep struct {
	scanned   int      // running zellij --server processes found
	protected int      // running sessions spared because a client is attached
	targets   []string // sessions selected for deletion (orphaned + EXITED)
}

// countAttachedServers returns how many running servers have a live client.
func countAttachedServers(servers []zellijServerProc, attached map[string]bool) int {
	n := 0
	for _, s := range servers {
		if attached[s.socketPath] {
			n++
		}
	}
	return n
}

// exitedSessionNames returns EXITED (serialized) sessions, which have no running
// server and so are invisible to the /proc scan. zellij fails when there are no
// sessions at all, so only a command that was stopped is logged.
func exitedSessionNames(ctx context.Context, zellijPath string, env []string, log io.Writer) []string {
	sessions, err := listZellijSessions(ctx, zellijPath, env)
	if boundedexec.Interrupted(err) {
		logZellijReaper(log, "failed to list sessions: %v", err)
	}
	if err != nil {
		return nil
	}
	var names []string
	for _, s := range sessions {
		if s.exited {
			names = append(names, s.name)
		}
	}
	return names
}

// planZellijReap scans for orphaned-but-running sessions (no attached client)
// and EXITED sessions, de-duplicated, returning a summary for logging.
func planZellijReap(ctx context.Context, zellijPath string, env []string, log io.Writer, minAge time.Duration) zellijSweep {
	servers := scanZellijServers(timeNow())
	attached := parseAttachedSocketPaths(readProcNetUnix())

	sweep := zellijSweep{
		scanned:   len(servers),
		protected: countAttachedServers(servers, attached),
	}
	seen := make(map[string]bool)
	addTarget := func(name string) {
		if !seen[name] {
			seen[name] = true
			sweep.targets = append(sweep.targets, name)
		}
	}
	for _, name := range selectOrphanedSessions(servers, attached, minAge) {
		addTarget(name)
	}
	for _, name := range exitedSessionNames(ctx, zellijPath, env, log) {
		addTarget(name)
	}
	return sweep
}

// deleteZellijSession force-deletes a single session, terminating its running
// server and removing its serialized cache folder. Returns true on success.
func deleteZellijSession(ctx context.Context, zellijPath string, env []string, log io.Writer, name string) bool {
	if _, err := runZellij(ctx, zellijPath, env, "delete-session", "--force", name); err != nil {
		logZellijReaper(log, "failed to delete session %q: %v", name, err)
		return false
	}
	return true
}

// reapZellijSessions deletes orphaned-but-running sessions (no client attached)
// and any EXITED sessions, logging a concise summary of every sweep. Returns the
// number successfully reaped. It stops when ctx ends.
func reapZellijSessions(ctx context.Context, zellijPath string, env []string, log io.Writer, minAge time.Duration) int {
	sweep := planZellijReap(ctx, zellijPath, env, log, minAge)
	reaped := 0
	for _, name := range sweep.targets {
		if ctx.Err() != nil {
			break
		}
		if deleteZellijSession(ctx, zellijPath, env, log, name) {
			reaped++
		}
	}
	logZellijReaper(log, "sweep: scanned=%d protected=%d targeted=%d reaped=%d",
		sweep.scanned, sweep.protected, len(sweep.targets), reaped)
	return reaped
}

func logZellijReaper(w io.Writer, format string, args ...any) {
	prefixed := append([]any{time.Now().Format("2006/01/02 15:04:05")}, args...)
	_, _ = fmt.Fprintf(w, "%s zellij-reaper: "+format+"\n", prefixed...)
}

// zellijMinAge returns the configured minimum orphan age, falling back to the
// default when unset.
func (s *Server) zellijMinAge() time.Duration {
	if s.zellijReapMinAge > 0 {
		return s.zellijReapMinAge
	}
	return DefaultZellijMinAge
}

// ReapZellijSessions sweeps for and deletes orphaned/dead Zellij sessions once.
// It is a no-op (returns 0) when zellij is not installed. It stops when ctx
// ends, and by itself after a minute.
func (s *Server) ReapZellijSessions(ctx context.Context) int {
	ctx, cancel := context.WithTimeout(ctx, zellijSweepTimeout)
	defer cancel()
	expandedPath := shellenv.ExpandedPath()
	zellijPath, err := lookPathFn("zellij", expandedPath)
	if err != nil {
		return 0
	}
	return reapZellijSessions(ctx, zellijPath, shellenv.CommandEnv(expandedPath), s.logWriter, s.zellijMinAge())
}

// StartZellijReaper launches a background loop that reaps orphaned Zellij
// sessions on startup, on every interval tick, and once more on shutdown (ctx
// cancel). Passing interval <= 0 disables the reaper. minAge sets the minimum
// orphan age before reaping (<= 0 uses DefaultZellijMinAge).
//
// The returned channel is closed once the loop has performed its final
// shutdown sweep and exited, so a caller that cancels ctx can wait for the
// reaper to be genuinely finished instead of guessing at a delay.
func (s *Server) StartZellijReaper(ctx context.Context, interval, minAge time.Duration) <-chan struct{} {
	done := make(chan struct{})
	if interval <= 0 {
		close(done)
		return done
	}
	s.zellijReapMinAge = minAge

	started := s.startBG(func(context.Context) {
		defer close(done)
		s.ReapZellijSessions(ctx) // clear any backlog at startup.

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				// The final sweep comes after the end of ctx, so it has only
				// its own deadline.
				s.ReapZellijSessions(context.WithoutCancel(ctx))
				return
			case <-ticker.C:
				s.ReapZellijSessions(ctx)
			}
		}
	})
	if !started {
		close(done)
	}
	return done
}
