package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/session"
	"udit.ca/arcanum/internal/shellenv"
)

// allowedCommandPrefixes lists the tools the command runner accepts.
var allowedCommandPrefixes = []string{
	"arc ",
	"git ",
	"gol ",
	"kubectl ",
	"helm ",
}

// longCommandThreshold is the minimum duration before a command-complete
// notification is emitted. Short commands do not generate events.
const longCommandThreshold = 30 * time.Second

// commandTimeout is how long a command may run. It is there for one that hangs,
// which would keep its slot in the limiter, so it is far above what a build
// takes. It is a variable only for tests.
var commandTimeout = time.Hour

const (
	streamStdout = "stdout"
	streamStderr = "stderr"

	// maxCommandLine is long enough for a tool that prints JSON on one line.
	maxCommandLine = 1 << 20
	// commandBacklog is how many lines may wait for a client that reads slowly.
	// Once the command has ended, os/exec closes the pipe after a moment, and
	// what does not fit here or was not read by then is lost.
	commandBacklog = 1 << 14
	// exitCodeStopped is reported for a command that did not end by itself, as
	// os/exec does for one that a signal ended.
	exitCodeStopped = -1
)

// isCommandAllowed reports whether cmd may be executed by the command runner.
//
// This is not a security boundary. It keeps the endpoint to the tools the
// dashboard's buttons use, and catches mistakes such as a chained second
// command: the command must begin with one of the listed prefixes and must not
// contain NUL, newlines, ; | & backticks, or the openers $( <( and >(.
//
// It does not contain a hostile caller. Arguments are not inspected, and an
// allowed tool can run arbitrary programs itself (git -c alias.x='!cmd' x).
// Anyone who can reach this endpoint can also open the terminal, which is a
// full shell as the same user. What protects both is the auth token and the
// Host and Origin checks.
func isCommandAllowed(cmd string) bool {
	if strings.ContainsAny(cmd, "\x00\n\r") {
		return false
	}
	if containsShellControl(cmd) {
		return false
	}
	trimmed := strings.TrimSpace(cmd)
	for _, prefix := range allowedCommandPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func containsShellControl(cmd string) bool {
	if strings.ContainsAny(cmd, ";|&`") {
		return true
	}
	return strings.Contains(cmd, "$(") || strings.Contains(cmd, "<(") || strings.Contains(cmd, ">(")
}

// commandRunRequest is the decoded body of a command-run request.
type commandRunRequest struct {
	Command string `json:"command"`
	Repo    string `json:"repo"`
	Source  string `json:"source,omitempty"`
	Tab     string `json:"tab,omitempty"`
}

// taggedLine is a single output line tagged with its originating stream.
type taggedLine struct {
	text   string
	stream string
}

// commandRun bundles the per-invocation state shared across the streaming
// and finalization helpers for a single command execution.
type commandRun struct {
	w       http.ResponseWriter
	flusher http.Flusher
	body    commandRunRequest
	repoID  string
	start   time.Time
}

func (s *Server) handleCommandRun(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeCommandRequest(w, r)
	if !ok {
		return
	}

	repoID := git.PathToID(body.Repo)
	release, ok := s.acquireCommandSlot(w, repoID)
	if !ok {
		return
	}
	defer release()

	flusher, ok := setupCommandSSE(w)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), commandTimeout)
	defer cancel()

	start := time.Now()
	running, err := startCommand(buildCommandRunCmd(ctx, body))
	if err != nil {
		sendSSEEvent(w, flusher, "error", map[string]string{"message": err.Error()})
		return
	}
	// However this handler ends, the command ends with it, before its slot is
	// given to another.
	defer func() {
		cancel()
		running.discard()
	}()

	run := &commandRun{
		w:       w,
		flusher: flusher,
		body:    body,
		repoID:  repoID,
		start:   start,
	}
	s.streamCommandOutput(r.Context(), run, running)
}

// decodeCommandRequest decodes and validates the command-run request body,
// writing an error response and returning ok=false on any failure.
func decodeCommandRequest(w http.ResponseWriter, r *http.Request) (commandRunRequest, bool) {
	var body commandRunRequest
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return body, false
	}
	if body.Command == "" || body.Repo == "" {
		writeJSON(w, http.StatusBadRequest, errorBody("command and repo are required"))
		return body, false
	}
	if !isCommandAllowed(body.Command) {
		writeJSON(w, http.StatusForbidden, errorBody("command not allowed"))
		return body, false
	}
	return body, true
}

// acquireCommandSlot enforces per-repo concurrency limiting. It returns a
// release function to call when the command completes; the function is a no-op
// when no limiter is configured.
func (s *Server) acquireCommandSlot(w http.ResponseWriter, repoID string) (func(), bool) {
	if s.limiter == nil {
		return func() { /* no limiter configured */ }, true
	}
	if !s.limiter.Acquire(repoID) {
		writeJSON(w, http.StatusTooManyRequests, errorBody("too many concurrent commands"))
		return nil, false
	}
	return func() { s.limiter.Release(repoID) }, true
}

// setupCommandSSE writes the SSE response headers and returns the flusher,
// or writes an error response and returns ok=false if streaming is unsupported.
func setupCommandSSE(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, errorBody("streaming not supported"))
		return nil, false
	}

	w.Header().Set(headerContentType, "text/event-stream")
	w.Header().Set(headerCacheControl, cacheControlNoCache)
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	return flusher, true
}

// buildCommandRunCmd constructs the command for the request. The shell and all
// that it started end with ctx. They are asked to stop first, so that git
// removes its lock files.
//
// On POSIX hosts this uses a login shell so the user's full environment
// (.profile, .bashrc) is sourced — the daemon's env is minimal and lacks vars
// golem needs (REGISTRY_USERNAME, DOCKER_HOST, KUBECONFIG, etc.). Windows
// deliberately skips the login shell, because a POSIX-oriented .bash_profile
// would rebuild PATH and discard the inherited Windows PATH that carries those
// same tools; the expanded PATH below supplies them instead.
//
// body.Command is a shell command line by design, so it is not escaped; see
// isCommandAllowed for what the prefix check does and does not provide.
func buildCommandRunCmd(ctx context.Context, body commandRunRequest) *boundedexec.Cmd {
	cmd := boundedexec.Command(ctx, shellenv.Path(), shellenv.Args(body.Command)...).TerminateFirst().KillGroup()
	cmd.Dir = body.Repo

	// Start from the user's login shell env; layer on extras
	env := shellenv.CommandEnv(shellenv.ExpandedPath())
	cmd.Env = append(env, fmt.Sprintf("ARCANUM_REPO_PATH=%s", body.Repo))
	return cmd
}

// runningCommand is a command that has started. lines has its output and is
// closed once the command has ended; result then has the error it ended with.
type runningCommand struct {
	lines  <-chan taggedLine
	result <-chan error
}

// startCommand starts cmd. The caller must read lines until it is closed, or
// call discard, since a command whose output nobody takes cannot end.
//
// os/exec reads the output, not this package: a pipe read here would stay open
// for as long as anything the command left in the background holds it.
func startCommand(cmd *boundedexec.Cmd) (*runningCommand, error) {
	lines := make(chan taggedLine, commandBacklog)
	tagged := func(stream string) *boundedexec.LineWriter {
		return boundedexec.NewLineWriter(maxCommandLine, func(line string) {
			lines <- taggedLine{text: line, stream: stream}
		})
	}
	stdout, stderr := tagged(streamStdout), tagged(streamStderr)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	result := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		stdout.Flush()
		stderr.Flush()
		result <- err
		close(lines)
	}()
	return &runningCommand{lines: lines, result: result}, nil
}

// discard drops the output that is left and returns once the command has ended.
func (c *runningCommand) discard() {
	for range c.lines { // nobody is left to read it
	}
}

// commandExitCode extracts the process exit code from the error returned by
// Wait. Any other error means that the command was stopped.
func commandExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return exitCodeStopped
}

// streamCommandOutput drains output lines to the SSE response until the command
// has ended, then finalizes the response and persists the session entry. A
// command that ended because the client left, which ends client, has nobody to
// report to and is not recorded. One that ended because the server is stopping,
// which ends client too, is.
func (s *Server) streamCommandOutput(client context.Context, run *commandRun, running *runningCommand) {
	// Never nil: the dashboard reads the output of a command that printed nothing.
	outputLines := []session.OutputLine{}
	for tl := range running.lines {
		emitOutputLine(run.w, run.flusher, tl, &outputLines)
	}
	err := <-running.result
	if boundedexec.Interrupted(err) {
		note := fmt.Sprintf("Stopped after %s", commandTimeout)
		switch {
		case errors.Is(context.Cause(client), errStopping):
			note = "Stopped: " + errStopping.Error()
		case client.Err() != nil:
			return
		}
		emitOutputLine(run.w, run.flusher, taggedLine{text: note, stream: streamStderr}, &outputLines)
	}
	s.finishCommand(run, commandExitCode(err), outputLines)
}

// emitOutputLine streams a single output line as an SSE event and appends it to
// the buffered output for session persistence.
func emitOutputLine(w http.ResponseWriter, flusher http.Flusher, tl taggedLine, outputLines *[]session.OutputLine) {
	sendSSEEvent(w, flusher, "output", map[string]string{
		"line":   tl.text,
		"stream": tl.stream,
	})
	*outputLines = append(*outputLines, session.OutputLine{
		Text:   tl.text,
		Stream: tl.stream,
	})
}

// finishCommand emits the terminal "done" event, publishes a notification for
// long-running commands, and persists the session entry (fire-and-forget). The
// event carries the entry's ID, so that the client can tell the command it has
// just streamed from the rest of the history.
func (s *Server) finishCommand(run *commandRun, exitCode int, outputLines []session.OutputLine) {
	duration := time.Since(run.start)
	durationStr := fmt.Sprintf("%.1fs", duration.Seconds())
	entryID := generateEntryID()
	sendSSEEvent(run.w, run.flusher, "done", map[string]any{
		"entryId":  entryID,
		"exitCode": exitCode,
		"duration": durationStr,
	})

	// Emit notification for long-running commands.
	if duration >= longCommandThreshold {
		s.emitCommandCompleteEvent(run.body.Command, run.repoID, exitCode, duration)
	}

	tab := run.body.Tab
	if tab == "" {
		tab = "terminal"
	}
	source := run.body.Source
	if source == "" {
		source = "manual"
	}
	entry := session.SessionEntry{
		ID:        entryID,
		Timestamp: run.start,
		Tab:       tab,
		Command:   run.body.Command,
		Output:    outputLines,
		ExitCode:  exitCode,
		Duration:  durationStr,
		Source:    source,
	}
	// Best-effort persistence — tracked via startBG so Close can wait for it
	// and so registration can't race shutdown; errors are intentionally
	// ignored (fire-and-forget).
	s.startBG(func(context.Context) {
		_ = s.sessions.Append(run.repoID, run.body.Repo, entry)
	})
}

func sendSSEEvent(w http.ResponseWriter, flusher http.Flusher, event string, data any) {
	jsonData, _ := json.Marshal(data)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, jsonData)
	flusher.Flush()
}

func generateEntryID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// emitCommandCompleteEvent publishes a command-complete notification.
func (s *Server) emitCommandCompleteEvent(command, repoID string, exitCode int, duration time.Duration) {
	severity := notification.SeverityInfo
	if exitCode != 0 {
		severity = notification.SeverityError
	}

	durationStr := fmt.Sprintf("%.1fs", duration.Seconds())
	notification.PublishIfBus(s.eventBus, notification.New(
		notification.EventCommandComplete,
		severity,
		fmt.Sprintf("Command completed: %s (%s)", truncateCommand(command, 50), durationStr),
		notification.WithRepoID(repoID),
		notification.WithMetadata("exitCode", strconv.Itoa(exitCode)),
		notification.WithMetadata("duration", durationStr),
	))
}

// truncateCommand shortens a command string to maxLen, appending "…" if truncated.
func truncateCommand(command string, maxLen int) string {
	if len(command) <= maxLen {
		return command
	}
	return command[:maxLen] + "…"
}
