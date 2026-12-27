package familiar

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Source lists the live agent sessions. Implementations are safe for
// concurrent use and cheap enough to poll every few seconds.
type Source interface {
	// Sessions returns the sessions that are live now. When the error is not
	// nil the sessions are unknown, not absent: do not treat any worktree as
	// free of sessions.
	Sessions() (Snapshot, error)
}

// Snapshot is what a Source found. It belongs to the caller.
type Snapshot struct {
	// Available is false when there is no session registry.
	Available bool
	// Sessions are the live sessions, never nil, in a stable order. No two
	// share both an ID and a Cwd. Name and Cwd may be empty, and the times are
	// zero when the registry does not give them.
	Sessions []Session
	// Skipped counts the registry files that could not be read or understood.
	Skipped int
}

// Processes answers what a Registry needs to know about a process.
// Implementations must be safe for concurrent use.
type Processes interface {
	// Alive reports whether a process with this pid exists.
	Alive(pid int) bool
	// StartTime returns when the process started, in the form the registry
	// records it. ok is false when the system cannot tell.
	StartTime(pid int) (start string, ok bool)
}

// systemProcesses asks the operating system. Its methods are per platform.
type systemProcesses struct{}

const (
	entryExt = ".json"
	// maxEntrySize bounds a read. Real entries are about 1 KiB, and a longer
	// file is cut short, so it fails to parse and is skipped.
	maxEntrySize = 64 << 10
	// maxMillis is the end of the year 9999. A later time cannot be marshalled
	// to JSON, which would break every response that holds it.
	maxMillis = 253402300799999

	entrypointDesktop = "claude-desktop"
	entrypointCLI     = "cli"
)

var (
	errNotRegular = errors.New("registry entry is not a regular file")
	errIncomplete = errors.New("registry entry has no pid or session id")
)

// hostSessionPattern is the only form of host session id that the desktop app
// accepts in a link. Nothing in it means anything to a URL.
var hostSessionPattern = regexp.MustCompile(`^local_[A-Za-z0-9-]{1,64}$`)

// Registry is the Source that reads the files Claude Code keeps, one per
// running process, in ~/.claude/sessions. That registry is not a documented
// interface, so anything unexpected is skipped rather than reported as an
// error. A Registry holds no state between calls.
type Registry struct {
	dir   string
	procs Processes
}

var _ Source = (*Registry)(nil)

// DefaultRegistryDir is where Claude Code keeps the session registry.
func DefaultRegistryDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate session registry: %w", err)
	}
	return filepath.Join(home, ".claude", "sessions"), nil
}

// NewRegistry reads the session registry in dir. A nil procs checks processes
// with the operating system.
func NewRegistry(dir string, procs Processes) *Registry {
	if procs == nil {
		procs = systemProcesses{}
	}
	return &Registry{dir: dir, procs: procs}
}

// Dir is the directory the registry is read from.
func (r *Registry) Dir() string {
	return r.dir
}

// Sessions reads the registry. A directory that does not exist is not an
// error: the snapshot is then not Available.
func (r *Registry) Sessions() (Snapshot, error) {
	snap := Snapshot{Sessions: []Session{}}
	files, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return snap, nil
	}
	if err != nil {
		info, statErr := os.Stat(r.dir)
		snap.Available = statErr == nil && info.IsDir()
		return snap, fmt.Errorf("read session registry: %w", err)
	}
	snap.Available = true
	for _, file := range files {
		r.collect(&snap, file)
	}
	return snap, nil
}

// collect adds the session of one directory entry to snap, if it is a live one.
// Files other than *.json are never opened.
func (r *Registry) collect(snap *Snapshot, file fs.DirEntry) {
	if filepath.Ext(file.Name()) != entryExt {
		return
	}
	entry, err := r.readEntry(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// The session ended between the listing and the read.
	case err != nil:
		snap.Skipped++
	case r.live(entry):
		addSession(snap, entry.session())
	}
}

// readEntry reads and parses one registry file. Only regular files are opened,
// so that a pipe cannot block the caller.
func (r *Registry) readEntry(file fs.DirEntry) (registryEntry, error) {
	if !file.Type().IsRegular() {
		return registryEntry{}, errNotRegular
	}
	f, err := os.Open(filepath.Join(r.dir, file.Name()))
	if err != nil {
		return registryEntry{}, fmt.Errorf("open registry entry: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxEntrySize))
	if err != nil {
		return registryEntry{}, fmt.Errorf("read registry entry: %w", err)
	}
	return parseEntry(data)
}

// live reports whether the process that wrote the entry is still running. The
// system keeps dead processes' files, and reuses pids, so the start times must
// also agree when both are known.
func (r *Registry) live(e registryEntry) bool {
	if !r.procs.Alive(e.PID) {
		return false
	}
	recorded := scalarText(e.ProcStart)
	if _, err := strconv.ParseUint(recorded, 10, 64); err != nil {
		// Absent, or in a form that cannot be compared.
		return true
	}
	actual, ok := r.procs.StartTime(e.PID)
	return !ok || actual == recorded
}

// addSession appends s. A session that two processes have open in the same
// directory is listed once, with the status that changed last. It keeps the
// desktop app's id whichever entry that is.
func addSession(snap *Snapshot, s Session) {
	i := slices.IndexFunc(snap.Sessions, func(o Session) bool { return o.ID == s.ID && o.Cwd == s.Cwd })
	switch {
	case i < 0:
		snap.Sessions = append(snap.Sessions, s)
	case s.StatusSince.After(snap.Sessions[i].StatusSince):
		s.HostSessionID = cmp.Or(s.HostSessionID, snap.Sessions[i].HostSessionID)
		snap.Sessions[i] = s
	default:
		snap.Sessions[i].HostSessionID = cmp.Or(snap.Sessions[i].HostSessionID, s.HostSessionID)
	}
}

// registryEntry holds the fields read from a registry file. The others are
// ignored.
type registryEntry struct {
	PID        int    `json:"pid"`
	SessionID  string `json:"sessionId"`
	Name       string `json:"name"`
	Cwd        string `json:"cwd"`
	Status     string `json:"status"`
	WaitingFor string `json:"waitingFor"`
	// StatusUpdatedAt and StartedAt are Unix milliseconds.
	StatusUpdatedAt int64           `json:"statusUpdatedAt"`
	StartedAt       int64           `json:"startedAt"`
	ProcStart       json.RawMessage `json:"procStart"`
	Entrypoint      string          `json:"entrypoint"`
	HostSessionID   string          `json:"hostSessionId"`
}

// parseEntry parses a registry file. A field whose type has changed is left
// empty without losing the rest of the entry, but the pid and session id are
// required.
func parseEntry(data []byte) (registryEntry, error) {
	var entry registryEntry
	var typeErr *json.UnmarshalTypeError
	if err := json.Unmarshal(data, &entry); err != nil && !errors.As(err, &typeErr) {
		return registryEntry{}, fmt.Errorf("parse registry entry: %w", err)
	}
	if entry.PID <= 0 || entry.SessionID == "" {
		return registryEntry{}, errIncomplete
	}
	return entry, nil
}

// session is the entry as a Session.
func (e registryEntry) session() Session {
	s := Session{
		ID:        e.SessionID,
		Name:      e.Name,
		Cwd:       e.Cwd,
		Status:    statusOf(e.Status),
		StartedAt: fromMillis(e.StartedAt),
		Origin:    originOf(e.Entrypoint),
		PID:       e.PID,
	}
	if hostSessionPattern.MatchString(e.HostSessionID) {
		s.HostSessionID = e.HostSessionID
	}
	s.StatusSince = cmp.Or(fromMillis(e.StatusUpdatedAt), s.StartedAt)
	if s.Status == StatusWaiting {
		s.WaitingFor = e.WaitingFor
	}
	return s
}

// statusOf maps a registry status. A missing or unknown one counts as idle, so
// that a live session is never hidden.
func statusOf(raw string) SessionStatus {
	switch status := SessionStatus(raw); status {
	case StatusBusy, StatusIdle, StatusWaiting:
		return status
	}
	return StatusIdle
}

// originOf says which Claude surface started a session.
func originOf(entrypoint string) Origin {
	switch entrypoint {
	case entrypointDesktop:
		return OriginClaudeDesktop
	case entrypointCLI:
		return OriginClaudeCLI
	}
	return OriginUnknown
}

// fromMillis converts Unix milliseconds, keeping an absent or out of range
// value zero.
func fromMillis(ms int64) time.Time {
	if ms <= 0 || ms > maxMillis {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// scalarText returns a JSON string or number as text, and "" for anything else.
func scalarText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var number json.Number
	if json.Unmarshal(raw, &number) == nil {
		return number.String()
	}
	return ""
}
