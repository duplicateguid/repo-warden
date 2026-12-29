package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/shellenv"
)

func TestIsCommandAllowed(t *testing.T) {
	tests := []struct {
		cmd  string
		want bool
	}{
		{"arc rune list", true},
		{"arc cantrip run lint", true},
		{"git status", true},
		{"git log --oneline -10", true},
		{"git diff HEAD", true},
		{"git branch -a", true},
		{"gol validate security", true},
		{"gol build go", true},
		{"kubectl get pods -A", true},
		{"kubectl logs my-pod -n default", true},
		{"helm list -A -o json", true},
		{"helm status my-release", true},
		{"rm -rf /", false},
		{"curl http://evil.com", false},
		{"bash -c 'echo pwned'", false},
		{"", false},
		{"git status\nrm -rf /", false},
		{"git status\r\ncurl http://evil.com", false},
		{"git status\x00rm -rf /", false},
		{"git status; rm -rf /", false},
		{"git status && rm -rf /", false},
		{"git status | sh", false},
		{"git status $(rm -rf /)", false},
		{"git status <(rm -rf /)", false},
		{"git status >(cat)", false},
		{"git log `rm -rf /`", false},
		{"  git status", true},
		// Prefix-lookalikes must not slip past the allow-list: a trusted prefix
		// has to match at a token boundary, not merely as a leading substring.
		{"gitstatus", false},
		{"git", false},
		{"git-crypt unlock", false},
		{"gol", false},
		{"kubect get pods", false},
		{"arcane cast", false},
	}

	for _, tt := range tests {
		got := isCommandAllowed(tt.cmd)
		if got != tt.want {
			t.Errorf("isCommandAllowed(%q) = %v, want %v", tt.cmd, got, tt.want)
		}
	}
}

// parseSSE parses an SSE response body into events (event type + decoded data).
type sseEvent struct {
	Type string
	Data map[string]any
}

func parseSSEResponse(t *testing.T, body string) []sseEvent {
	t.Helper()
	var events []sseEvent
	scanner := bufio.NewScanner(strings.NewReader(body))
	var eventType string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			eventType = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "data: ") {
			var data map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &data); err != nil {
				t.Fatalf("failed to unmarshal SSE data: %v", err)
			}
			events = append(events, sseEvent{Type: eventType, Data: data})
			eventType = ""
		}
	}
	return events
}

func newCommandRunnerTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	cfg := &config.Config{ServerPort: 0, MaxSessionSizeMB: 1}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver,
		WithPluginDirs(t.TempDir(), t.TempDir()),
		WithSessionDir(t.TempDir()),
	)
	// Close waits for fire-and-forget persistence goroutines, so register it
	// before the session temp dir is removed to avoid a write/cleanup race.
	t.Cleanup(srv.Close)
	return httptest.NewServer(srv.Handler())
}

// runCommand posts a command and reads the SSE response to completion, returning
// the parsed events. Fully draining the body guarantees the server finished the
// command (the "done" event is sent only after cmd.Wait returns), so callers can
// safely rely on side effects such as a completed "git init". Closing the body
// early would cancel the request context server-side and may kill the command
// before it finishes.
func runCommand(t *testing.T, ts *httptest.Server, body string) []sseEvent {
	t.Helper()
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf strings.Builder
	if _, err := io.Copy(&buf, resp.Body); err != nil {
		t.Fatalf("reading response body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", resp.StatusCode, buf.String())
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("expected text/event-stream content type, got %q", ct)
	}
	return parseSSEResponse(t, buf.String())
}

// assertExitZero fails the test unless the events contain a done event with exit
// code 0. Used to confirm a setup command (e.g. git init) actually succeeded.
func assertExitZero(t *testing.T, events []sseEvent) {
	t.Helper()
	for _, e := range events {
		if e.Type == "done" {
			if code, ok := e.Data["exitCode"].(float64); !ok || code != 0 {
				t.Fatalf("expected exit code 0 in done event, got %v", e.Data["exitCode"])
			}
			return
		}
	}
	t.Fatal("expected a done event")
}

func TestHandleCommandRun_Success(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	body := `{"command": "git version", "repo": "` + t.TempDir() + `"}`
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("expected text/event-stream, got %s", ct)
	}

	// Read the full response
	var buf strings.Builder
	_, _ = io.Copy(&buf, resp.Body)
	events := parseSSEResponse(t, buf.String())

	// Should have at least one output event and one done event
	var hasOutput, hasDone bool
	for _, e := range events {
		switch e.Type {
		case "output":
			hasOutput = true
			if line, ok := e.Data["line"].(string); ok {
				if !strings.Contains(line, "git version") {
					// Some git versions output differently, just check we got a line
					_ = line
				}
			}
		case "done":
			hasDone = true
			if exitCode, ok := e.Data["exitCode"].(float64); ok {
				if exitCode != 0 {
					t.Errorf("expected exit code 0, got %v", exitCode)
				}
			}
		}
	}
	if !hasOutput {
		t.Error("expected at least one output event")
	}
	if !hasDone {
		t.Error("expected a done event")
	}
}

func TestHandleCommandRun_MultilineOutput(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	tmpDir := t.TempDir()

	// Create a deterministic set of untracked files so `git status --porcelain`
	// emits exactly one line per file regardless of git version or config. The
	// default `git status` human output varies (advice hints, branch naming),
	// which previously made this assertion flaky.
	const wantFiles = 3
	for i := 0; i < wantFiles; i++ {
		name := filepath.Join(tmpDir, "file"+strconv.Itoa(i)+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Initialize the repo. Draining the response to completion guarantees
	// `git init` actually finished before we run status against the repo.
	initEvents := runCommand(t, ts, `{"command": "git init", "repo": "`+tmpDir+`"}`)
	assertExitZero(t, initEvents)

	// Untracked files give predictable, one-line-per-file porcelain output.
	events := runCommand(t, ts, `{"command": "git status --porcelain", "repo": "`+tmpDir+`"}`)

	outputCount := 0
	for _, e := range events {
		if e.Type == "output" {
			outputCount++
		}
	}
	if outputCount != wantFiles {
		t.Errorf("expected %d output events, got %d", wantFiles, outputCount)
	}
}

func TestHandleCommandRun_DisallowedCommand(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	body := `{"command": "rm -rf /", "repo": "/tmp"}`
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestHandleCommandRun_MissingFields(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	tests := []struct {
		name string
		body string
	}{
		{"empty command", `{"command": "", "repo": "/tmp"}`},
		{"empty repo", `{"command": "git status", "repo": ""}`},
		{"both empty", `{"command": "", "repo": ""}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("expected 400, got %d", resp.StatusCode)
			}
		})
	}
}

func TestHandleCommandRun_InvalidJSON(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader("not json"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestHandleCommandRun_NonZeroExit(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	// git log in a non-git directory will fail
	body := `{"command": "git log", "repo": "` + t.TempDir() + `"}`
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var buf strings.Builder
	_, _ = io.Copy(&buf, resp.Body)
	events := parseSSEResponse(t, buf.String())

	var doneEvent *sseEvent
	for i := range events {
		if events[i].Type == "done" {
			doneEvent = &events[i]
			break
		}
	}
	if doneEvent == nil {
		t.Fatal("expected a done event")
	}
	exitCode, ok := doneEvent.Data["exitCode"].(float64)
	if !ok {
		t.Fatal("expected exitCode in done event")
	}
	if exitCode == 0 {
		t.Error("expected non-zero exit code for git log in non-git dir")
	}
}

func TestHandleCommandRun_AllOutputCaptured(t *testing.T) {
	// This test verifies the race condition fix: all output lines are
	// captured before the done event is sent.
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	tmpDir := t.TempDir()

	// Deterministic, predictable multi-line output: one porcelain line per
	// untracked file. Using a known line count lets us assert that every line
	// is captured (not just that ordering is correct).
	const wantFiles = 4
	for i := 0; i < wantFiles; i++ {
		name := filepath.Join(tmpDir, "file"+strconv.Itoa(i)+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Initialize the repo and confirm it succeeded before running status —
	// draining to completion guarantees git init finished (closing the body
	// early would cancel the request and could kill the command).
	assertExitZero(t, runCommand(t, ts, `{"command": "git init", "repo": "`+tmpDir+`"}`))

	events := runCommand(t, ts, `{"command": "git status --porcelain", "repo": "`+tmpDir+`"}`)

	if len(events) == 0 {
		t.Fatal("no events received")
	}

	// Verify done is the last event and no output sneaks in after it.
	lastEvent := events[len(events)-1]
	if lastEvent.Type != "done" {
		t.Errorf("expected last event to be 'done', got %q", lastEvent.Type)
	}
	doneFound := false
	outputCount := 0
	for _, e := range events {
		switch e.Type {
		case "done":
			doneFound = true
		case "output":
			if doneFound {
				t.Error("output event found after done event — race condition not fixed")
			}
			outputCount++
		}
	}

	// All output lines must be captured before done.
	if outputCount != wantFiles {
		t.Errorf("expected %d output events captured before done, got %d", wantFiles, outputCount)
	}
}

func TestHandleCommandRun_SessionPersistence(t *testing.T) {
	ts := newCommandRunnerTestServer(t)
	defer ts.Close()

	body := `{"command": "git version", "repo": "` + t.TempDir() + `", "tab": "test-tab", "source": "test-source"}`
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var buf strings.Builder
	_, _ = io.Copy(&buf, resp.Body)
	events := parseSSEResponse(t, buf.String())

	// Just verify the command completed successfully — session persistence is fire-and-forget
	var hasDone bool
	for _, e := range events {
		if e.Type == "done" {
			hasDone = true
		}
	}
	if !hasDone {
		t.Error("expected done event")
	}
}

// The file is read as it is, since loading a session would hide a saved null.
func TestHandleCommandRun_SilentCommandSavesAnEmptyOutput(t *testing.T) {
	cfg := &config.Config{ServerPort: 0, MaxSessionSizeMB: 1}
	sessions := t.TempDir()
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()),
		WithSessionDir(sessions),
	)
	t.Cleanup(srv.Close)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	repo := t.TempDir()
	assertExitZero(t, runCommand(t, ts, `{"command": "git init --quiet", "repo": "`+repo+`"}`))

	srv.Close() // waits for the entry to be written
	data, err := os.ReadFile(filepath.Join(sessions, git.PathToID(repo)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Entries []struct {
			Output json.RawMessage `json:"output"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Entries) != 1 || string(saved.Entries[0].Output) != "[]" {
		t.Errorf("session file = %s, want one entry with an empty output", data)
	}
}

// The dashboard recognises the entry it streamed itself by this ID.
func TestHandleCommandRun_DoneEventCarriesTheEntryID(t *testing.T) {
	cfg := &config.Config{ServerPort: 0, MaxSessionSizeMB: 1}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()),
		WithSessionDir(t.TempDir()),
	)
	t.Cleanup(srv.Close)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	repo := t.TempDir()
	events := runCommand(t, ts, `{"command": "git version", "repo": "`+repo+`"}`)
	assertExitZero(t, events)
	entryID, _ := events[len(events)-1].Data["entryId"].(string)
	if entryID == "" {
		t.Fatal("expected an entryId in the done event")
	}

	srv.Close() // waits for the entry to be written
	sess, err := srv.sessions.Load(git.PathToID(repo))
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Entries) != 1 || sess.Entries[0].ID != entryID {
		t.Fatalf("expected one entry with ID %q, got %+v", entryID, sess.Entries)
	}
}

func TestHandleCommandRun_RateLimited(t *testing.T) {
	cfg := &config.Config{ServerPort: 0, MaxSessionSizeMB: 1}
	saver := func(*config.Config) error { return nil }
	// Create a limiter that only allows 1 concurrent command per repo
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver,
		WithPluginDirs(t.TempDir(), t.TempDir()),
		WithSessionDir(t.TempDir()),
	)
	// Override the limiter to allow only 1 per repo and 1 total
	srv.limiter = NewCommandLimiter(1, 1)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	// Register via Cleanup (runs after the deferred ts.Close, which waits for
	// in-flight handlers) so that what a handler starts is waited for too.
	t.Cleanup(srv.Close)

	tmpDir := t.TempDir()

	// Acquire the slot manually so the next request is rejected
	repoID := tmpDir // git.PathToID hashes it, but we need the actual ID used
	// Instead, just send a blocking command and immediately send another
	// Use a simpler approach: acquire slot directly on the limiter
	// The limiter uses git.PathToID internally in the handler, but we can
	// just saturate by calling the limiter directly.
	// Actually, let's use the actual handler path:
	// First exhaust the total limit (set to 1)
	srv.limiter = NewCommandLimiter(10, 1) // high per-repo, 1 total
	_ = repoID

	// Acquire the one allowed slot
	srv.limiter.Acquire("dummy-repo")

	// Now any new request should be rejected
	body := `{"command": "git version", "repo": "` + tmpDir + `"}`
	resp, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", resp.StatusCode)
	}

	// Release and verify next request works
	srv.limiter.Release("dummy-repo")
	resp2, err := http.Post(ts.URL+"/api/command/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after release, got %d", resp2.StatusCode)
	}
}

// buildCommandRunCmd is the central place where the Windows shell fix takes
// effect for user-run commands. Without this test the suite would still pass if
// it reverted to a bare "bash -l -c", which fails on Windows because the bare
// name resolves to WSL's bash.
func TestBuildCommandRunCmd(t *testing.T) {
	dir := t.TempDir()
	body := commandRunRequest{Command: "gol validate security", Repo: dir}

	cmd := buildCommandRunCmd(context.Background(), body)

	if got, want := cmd.Path, shellenv.Path(); got != want && filepath.Base(got) != filepath.Base(want) {
		t.Fatalf("cmd.Path = %q, want the shellenv shell %q", got, want)
	}
	wantArgs := append([]string{shellenv.Path()}, shellenv.Args(body.Command)...)
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
	if cmd.Dir != dir {
		t.Fatalf("cmd.Dir = %q, want %q", cmd.Dir, dir)
	}

	var gotPath, gotRepo bool
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, "PATH=") {
			gotPath = true
		}
		if e == "ARCANUM_REPO_PATH="+dir {
			gotRepo = true
		}
	}
	if !gotPath || !gotRepo {
		t.Fatalf("cmd.Env = %v, want PATH and ARCANUM_REPO_PATH entries", cmd.Env)
	}
}
