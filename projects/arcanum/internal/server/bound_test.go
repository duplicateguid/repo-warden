//go:build unix

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/boundedexec/execguard"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const (
	// returnBudget is far above what stopping a command takes and far below the
	// time the scripts sleep, so a call that takes longer was not bounded.
	returnBudget = 20 * time.Second
	shortTimeout = 300 * time.Millisecond
	// hangingScript leaves a child that holds the output too, and records its ID.
	hangingScript = "#!/bin/sh\necho started\nsleep 60 &\necho $! > \"$CHILD\"\nsleep 60\n"
	// lingeringScript ends at once, but its child holds the output.
	lingeringScript = "#!/bin/sh\necho started\nsleep 60 &\necho $! > \"$CHILD\"\n"
)

func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, map[string]string{
		"terminal_window.go": "a terminal window has to outlive the request that opened it",
	})
}

func setTimeout(t *testing.T, timeout *time.Duration, d time.Duration) {
	t.Helper()
	old := *timeout
	*timeout = d
	t.Cleanup(func() { *timeout = old })
}

// within fails instead of hanging when call is not bounded.
func within(t *testing.T, call func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); call() }()
	select {
	case <-done:
	case <-time.After(returnBudget):
		t.Fatalf("still running after %s", returnBudget)
	}
}

// childOf returns the ID that a script wrote to path, once it has.
func childOf(t *testing.T, path string) int {
	t.Helper()
	for deadline := time.Now().Add(returnBudget); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		data, _ := os.ReadFile(path)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			return pid
		}
	}
	t.Fatal("the command did not start")
	return 0
}

func assertEnded(t *testing.T, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("child %d was left running", pid)
	}
}

// commandRunning returns the body of a request that runs script, and the file to
// which the script writes its child's ID. git runs the script, since only a few
// tools are allowed and the user's own could be found first.
func commandRunning(t *testing.T, script string) (repo, body, child string) {
	t.Helper()
	path := writeExecutable(t, t.TempDir(), "script", script)
	child = filepath.Join(t.TempDir(), "child")
	t.Setenv("CHILD", child)
	repo = t.TempDir()
	data, err := json.Marshal(commandRunRequest{Command: "git -c 'alias.x=!" + path + "' x", Repo: repo})
	if err != nil {
		t.Fatal(err)
	}
	return repo, string(data), child
}

func newBoundServer(t *testing.T, repos ...config.RepoEntry) *Server {
	t.Helper()
	srv := NewWithDeps(&config.Config{MaxSessionSizeMB: 1, Repos: repos}, &mockGit{}, &mockScanner{}, nil,
		WithPluginDirs(t.TempDir(), t.TempDir()), WithSessionDir(t.TempDir()))
	t.Cleanup(srv.Close)
	return srv
}

func doneExitCode(t *testing.T, events []sseEvent) float64 {
	t.Helper()
	last := events[len(events)-1]
	code, ok := last.Data["exitCode"].(float64)
	if last.Type != "done" || !ok {
		t.Fatalf("last event = %+v, want done with an exit code", last)
	}
	return code
}

func TestHangingCommandIsStopped(t *testing.T) {
	// Long enough for a login shell and git to get to the script.
	setTimeout(t, &commandTimeout, 3*time.Second)
	repo, body, child := commandRunning(t, hangingScript)
	srv := newBoundServer(t)

	var rr *httptest.ResponseRecorder
	within(t, func() { rr = serveRecorder(srv, http.MethodPost, "/api/command/run", body) })

	assertEnded(t, childOf(t, child))
	events := parseSSEResponse(t, rr.Body.String())
	if code := doneExitCode(t, events); code != exitCodeStopped {
		t.Errorf("exit code = %v, want %d", code, exitCodeStopped)
	}
	if note := events[len(events)-2].Data; note["line"] != "Stopped after 3s" || note["stream"] != streamStderr {
		t.Errorf("last line = %v, want why it ended", note)
	}
	srv.Close() // waits for the entry to be written
	sess, err := srv.sessions.Load(git.PathToID(repo))
	if err != nil || len(sess.Entries) != 1 || sess.Entries[0].ExitCode != exitCodeStopped {
		t.Errorf("session = %+v, %v, want the stopped command", sess, err)
	}
}

// A development server started in the background holds the output open. The
// command itself has succeeded, and must not wait for it.
func TestCommandLeavingAChildBehindEnds(t *testing.T) {
	_, body, child := commandRunning(t, lingeringScript)
	srv := newBoundServer(t)

	var rr *httptest.ResponseRecorder
	within(t, func() { rr = serveRecorder(srv, http.MethodPost, "/api/command/run", body) })
	defer func() { _ = syscall.Kill(childOf(t, child), syscall.SIGKILL) }()

	events := parseSSEResponse(t, rr.Body.String())
	if code := doneExitCode(t, events); code != 0 {
		t.Errorf("exit code = %v, want 0", code)
	}
	if line := events[len(events)-2].Data["line"]; line != "started" {
		t.Errorf("last line = %v, want the output", line)
	}
}

func TestCommandEndsWithItsClient(t *testing.T) {
	repo, body, child := commandRunning(t, hangingScript)
	srv := newBoundServer(t)
	srv.limiter = NewCommandLimiter(1, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	rr := httptest.NewRecorder()
	req := newLocalRequest(http.MethodPost, "/api/command/run", strings.NewReader(body)).WithContext(ctx)
	served := make(chan struct{})
	go func() { defer close(served); srv.Handler().ServeHTTP(rr, req) }()
	pid := childOf(t, child)
	cancel()
	within(t, func() { <-served })

	assertEnded(t, pid)
	if strings.Contains(rr.Body.String(), "event: done") {
		t.Errorf("body = %s, want no result", rr.Body.String())
	}
	if !srv.limiter.Acquire(git.PathToID(repo)) {
		t.Error("the command kept its slot")
	}
	srv.Close()
	if sess, err := srv.sessions.Load(git.PathToID(repo)); err == nil && len(sess.Entries) != 0 {
		t.Errorf("session = %+v, want nothing recorded", sess.Entries)
	}
}

// A client that reads slowly must still get the end of the output, although the
// pipe is closed a moment after the command has ended.
func TestSlowReaderGetsAllOutput(t *testing.T) {
	// More than os/exec reads at once, and less than the pipe and the backlog hold.
	const count = 10000
	script := writeExecutable(t, t.TempDir(), "script", "#!/bin/sh\nseq "+strconv.Itoa(count)+"\n")
	cmd := boundedexec.Command(t.Context(), script)
	cmd.WaitDelay = 100 * time.Millisecond
	running, err := startCommand(cmd)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * cmd.WaitDelay)
	got := 0
	for range running.lines {
		got++
	}
	if err := <-running.result; err != nil || got != count {
		t.Errorf("got %d lines and %v, want %d", got, err, count)
	}
}

func TestCommandThatDoesNotStart(t *testing.T) {
	srv := newBoundServer(t)
	body := `{"command": "git version", "repo": "` + filepath.Join(t.TempDir(), "missing") + `"}`
	events := parseSSEResponse(t, serveRecorder(srv, http.MethodPost, "/api/command/run", body).Body.String())
	if len(events) != 1 || events[0].Type != "error" {
		t.Errorf("events = %+v, want one error", events)
	}
}

// setUpCluster puts the scripts first on the PATH, as the tools they are named
// after, and configures an active cluster.
func setUpCluster(t *testing.T, scripts map[string]string) (child string) {
	t.Helper()
	bin := t.TempDir()
	for name, script := range scripts {
		writeFakeTool(t, filepath.Join(bin, name), script)
	}
	child = filepath.Join(t.TempDir(), "child")
	t.Setenv("CHILD", child)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeGolemConfig(t, t.TempDir(), "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) { return filepath.Join(bin, name), nil }
	return child
}

func TestUnreachableClusterDoesNotHoldRequests(t *testing.T) {
	const noAnswer = "no answer from the cluster within 300ms"
	cases := []struct {
		path      string
		status    int
		available bool
	}{
		{"/api/cluster/health", http.StatusOK, false},
		{"/api/cluster/pods/problems", http.StatusInternalServerError, false},
		{"/api/cluster/nodes/resources", http.StatusOK, true},
		{"/api/cluster/events", http.StatusInternalServerError, false},
		{"/api/cluster/helm/releases", http.StatusInternalServerError, false},
		{"/api/cluster/deploys/drift", http.StatusInternalServerError, false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			setTimeout(t, &clusterTimeout, shortTimeout)
			child := setUpCluster(t, map[string]string{cmdKubectl: hangingScript, cmdHelm: hangingScript})
			srv := newBoundServer(t)

			var rr *httptest.ResponseRecorder
			within(t, func() { rr = serveRecorder(srv, http.MethodGet, tc.path, "") })

			assertEnded(t, childOf(t, child))
			requireStatus(t, rr, tc.status)
			var got struct {
				Available bool   `json:"available"`
				Error     string `json:"error"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Available != tc.available || !strings.Contains(got.Error, noAnswer) {
				t.Errorf("response = %+v, want %q", got, noAnswer)
			}
		})
	}
}

// The nodes answered and the pods did not: no failing pods is not the answer.
func TestHealthNeedsBothAnswers(t *testing.T) {
	setTimeout(t, &clusterTimeout, 2*time.Second)
	setUpCluster(t, map[string]string{cmdKubectl: "#!/bin/sh\ncase \"$*\" in *nodes*) echo '{}';; *) sleep 60;; esac\n"})
	ctx, cancel := context.WithTimeout(t.Context(), clusterTimeout)
	defer cancel()
	within(t, func() {
		if got, err := clusterHealth(ctx, "ctx-dev"); !boundedexec.Interrupted(err) {
			t.Errorf("clusterHealth() = %+v, %v, want an error", got, err)
		}
	})
}

func repoWithChart(t *testing.T) config.RepoEntry {
	t.Helper()
	repo := t.TempDir()
	dir := filepath.Join(repo, "helm-charts", "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("name: app\nversion: 2.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.RepoEntry{Path: repo}
}

// The version in Chart.yaml stands in for one that gol did not give in time, but
// it is not what the repository would deploy, so it is no sign of drift.
func TestHangingVersionLookupIsNotDrift(t *testing.T) {
	const releases = "#!/bin/sh\necho '[{\"name\":\"rel\",\"chart\":\"app-1.0.0\"}]'\n"
	cases := []struct {
		name, gol, path, want string
	}{
		{"charts", hangingScript, "/api/cluster/charts", `"chartVersion":"2.0.0"`},
		{"drift", hangingScript, "/api/cluster/deploys/drift", `"drifts":null`},
		{"drift when gol fails", "#!/bin/sh\nexit 1\n", "/api/cluster/deploys/drift", `"repoVersion":"2.0.0"`},
		{"drift when gol answers", "#!/bin/sh\necho 3.0.0\n", "/api/cluster/deploys/drift", `"repoVersion":"3.0.0"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setTimeout(t, &repoVersionTimeout, shortTimeout)
			if tc.gol != hangingScript {
				setTimeout(t, &repoVersionTimeout, returnBudget)
			}
			setUpCluster(t, map[string]string{cmdGol: tc.gol, cmdHelm: releases})
			srv := newBoundServer(t, repoWithChart(t))
			within(t, func() {
				rr := serveRecorder(srv, http.MethodGet, tc.path, "")
				if body := rr.Body.String(); rr.Code != http.StatusOK || !strings.Contains(body, tc.want) {
					t.Errorf("response = %d %s, want %s", rr.Code, body, tc.want)
				}
			})
		})
	}
}

func TestHangingZellijDoesNotHoldTheReaper(t *testing.T) {
	setTimeout(t, &zellijTimeout, shortTimeout)
	setupReapEnv(t, map[string]fakeServer{"orphan": {ppid: 1, age: time.Hour}}, nil, "")
	stubZellijCommand(t, writeExecutable(t, t.TempDir(), "zellij", "#!/bin/sh\nsleep 60 &\nsleep 60\n"))
	var log bytes.Buffer
	within(t, func() {
		if reaped := reapZellijSessions(t.Context(), "zellij", nil, &log, 0); reaped != 0 {
			t.Errorf("reaped = %d, want 0", reaped)
		}
	})
	for _, want := range []string{"failed to list sessions: stopped after 300ms", `failed to delete session "orphan": stopped after 300ms`} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log = %q, want %q", log.String(), want)
		}
	}
}

// A sweep whose time is up leaves the rest to the next one.
func TestStoppedSweepDeletesNothingMore(t *testing.T) {
	deletes := setupReapEnv(t, map[string]fakeServer{"orphan": {ppid: 1, age: time.Hour}}, nil, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if reaped := reapZellijSessions(ctx, "zellij", nil, &bytes.Buffer{}, 0); reaped != 0 || readFileString(t, deletes) != "" {
		t.Errorf("reaped = %d, deleted %q, want nothing", reaped, readFileString(t, deletes))
	}
}
