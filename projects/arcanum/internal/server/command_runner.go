package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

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
	cmd     *exec.Cmd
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

	ctx := r.Context()
	cmd := buildCommandRunCmd(ctx, body)

	stdout, stderrPipe, ok := openCommandPipes(w, flusher, cmd)
	if !ok {
		return
	}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		sendSSEEvent(w, flusher, "error", map[string]string{"message": err.Error()})
		return
	}

	lineCh := make(chan taggedLine, 100)
	var scanWg sync.WaitGroup
	scanWg.Add(2)
	go scanIntoChannel(ctx, stdout, "stdout", lineCh, &scanWg)
	go scanIntoChannel(ctx, stderrPipe, "stderr", lineCh, &scanWg)

	doneCh := make(chan int, 1)
	go reapCommand(cmd, stdout, stderrPipe, &scanWg, lineCh, doneCh)

	run := &commandRun{
		w:       w,
		flusher: flusher,
		cmd:     cmd,
		body:    body,
		repoID:  repoID,
		start:   start,
	}
	s.streamCommandOutput(ctx, run, lineCh, doneCh)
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

// buildCommandRunCmd constructs the *exec.Cmd for the request.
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
func buildCommandRunCmd(ctx context.Context, body commandRunRequest) *exec.Cmd {
	cmd := exec.CommandContext(ctx, shellenv.Path(), shellenv.Args(body.Command)...)
	cmd.Dir = body.Repo

	// Start from the user's login shell env; layer on extras
	env := shellenv.CommandEnv(shellenv.ExpandedPath())
	cmd.Env = append(env, fmt.Sprintf("ARCANUM_REPO_PATH=%s", body.Repo))
	return cmd
}

// openCommandPipes opens the stdout and stderr pipes for cmd, emitting an SSE
// error event and returning ok=false on failure.
func openCommandPipes(w http.ResponseWriter, flusher http.Flusher, cmd *exec.Cmd) (io.ReadCloser, io.ReadCloser, bool) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		sendSSEEvent(w, flusher, "error", map[string]string{"message": err.Error()})
		return nil, nil, false
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = stdout.Close()
		sendSSEEvent(w, flusher, "error", map[string]string{"message": err.Error()})
		return nil, nil, false
	}
	return stdout, stderrPipe, true
}

// scanIntoChannel reads lines from r and forwards them, tagged with stream,
// onto lineCh until EOF or ctx cancellation. It recovers from panics to keep
// the daemon alive.
func scanIntoChannel(ctx context.Context, r io.Reader, stream string, lineCh chan<- taggedLine, wg *sync.WaitGroup) {
	defer func() {
		if recover() != nil { /* keep daemon alive */
		}
	}()
	defer wg.Done()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024) // 1MB max line for JSON output
	for sc.Scan() {
		select {
		case lineCh <- taggedLine{text: sc.Text(), stream: stream}:
		case <-ctx.Done():
			return
		}
	}
}

// reapState carries the shared state for the command-reaping goroutine so its
// normal and panic-recovery paths can coordinate channel closing without
// double-closing or double-signaling.
type reapState struct {
	cmd          *exec.Cmd
	stdout       io.Closer
	stderrPipe   io.Closer
	lineCh       chan taggedLine
	doneCh       chan int
	lineChClosed bool
	doneSignaled bool
}

func (rs *reapState) closeLineCh() {
	if !rs.lineChClosed {
		rs.lineChClosed = true
		close(rs.lineCh)
	}
}

func (rs *reapState) signalDone(code int) {
	if !rs.doneSignaled {
		rs.doneSignaled = true
		rs.doneCh <- code
	}
}

// recoverCleanup handles a panic in the reaping goroutine: it force-kills the
// process, closes the pipes, reaps the process if needed, and ensures lineCh is
// closed and doneCh signaled exactly once so the drain loop can exit.
func (rs *reapState) recoverCleanup() {
	if recover() == nil {
		return
	}
	if rs.cmd.Process != nil {
		_ = rs.cmd.Process.Kill()
	}
	_ = rs.stdout.Close()
	_ = rs.stderrPipe.Close()
	if rs.cmd.Process != nil && rs.cmd.ProcessState == nil {
		_ = rs.cmd.Wait()
	}
	rs.closeLineCh()
	rs.signalDone(-1)
}

// commandExitCode extracts the process exit code from the error returned by
// cmd.Wait(), returning 0 on success or a non-ExitError failure.
func commandExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 0
}

// reapCommand waits for both scanners to drain, reaps the process, then closes
// lineCh and reports the exit code on doneCh.
//
// Wait for both scanners to finish reading all output BEFORE calling
// cmd.Wait(). cmd.Wait() closes the stdout/stderr pipes once it sees the
// process exit, so reading must complete first; otherwise the final buffered
// lines can be dropped (see os/exec StdoutPipe docs). The scanners terminate on
// EOF when the process closes its write ends, so this does not deadlock. Close
// lineCh only immediately before sending doneCh so the main select loop does
// not busy-spin on a closed channel while cmd.Wait() runs.
func reapCommand(cmd *exec.Cmd, stdout, stderrPipe io.Closer, scanWg *sync.WaitGroup, lineCh chan taggedLine, doneCh chan int) {
	rs := &reapState{cmd: cmd, stdout: stdout, stderrPipe: stderrPipe, lineCh: lineCh, doneCh: doneCh}
	defer rs.recoverCleanup()
	scanWg.Wait()
	exitCode := commandExitCode(cmd.Wait())
	rs.closeLineCh()
	rs.signalDone(exitCode)
}

// streamCommandOutput drains output lines to the SSE response until the command
// exits, then finalizes the response and persists the session entry.
func (s *Server) streamCommandOutput(ctx context.Context, run *commandRun, lineCh chan taggedLine, doneCh chan int) {
	var outputLines []session.OutputLine
	for {
		select {
		case <-ctx.Done():
			_ = run.cmd.Process.Kill()
			return
		case tl, ok := <-lineCh:
			if !ok {
				// Channel closed — should not happen before doneCh, but handle gracefully
				continue
			}
			emitOutputLine(run.w, run.flusher, tl, &outputLines)
		case exitCode := <-doneCh:
			// Channel is closed; drain any remaining buffered lines
			for tl := range lineCh {
				emitOutputLine(run.w, run.flusher, tl, &outputLines)
			}
			s.finishCommand(run, exitCode, outputLines)
			return
		}
	}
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
	s.startBG(func() {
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
