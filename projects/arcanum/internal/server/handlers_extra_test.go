package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
)

func TestHandleSwitchToSSH(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	tests := []struct {
		name       string
		path       string
		id         string
		wantStatus int
		wantSwitch bool
	}{
		{name: "missing repo", path: repoPath, id: "missing", wantStatus: http.StatusNotFound},
		{name: "switches origin", path: repoPath, id: id, wantStatus: http.StatusOK, wantSwitch: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var runner *adapterRecordingRunner
			if tc.wantSwitch {
				runner = &adapterRecordingRunner{errs: map[string]error{}}
				old := git.DefaultRunner()
				git.SetRunner(runner)
				defer git.SetRunner(old)
			}
			srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: tc.path}}}, &mockGit{
				getRepoInfo: func(p string) (*git.RepoInfo, error) {
					return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p, Branch: "main", Status: git.StatusClean}, nil
				},
			}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
			req := newLocalRequest(http.MethodPost, "/api/repos/"+tc.id+"/switch-to-ssh", nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.wantSwitch && !runner.saw("remote set-url origin git@github.com:example/arcanum.git") {
				t.Fatalf("switch calls = %v, want remote set-url", runner.calls)
			}
		})
	}
}

func TestHandlePostSync(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	tests := []struct {
		name          string
		body          string
		want          int
		waitEcosystem bool
	}{
		{name: "invalid json", body: `{`, want: http.StatusBadRequest},
		{name: "no matching repos", body: `{"updatedRepoIds":["missing"]}`, want: http.StatusAccepted},
		{name: "matching repo", body: `{"updatedRepoIds":["` + id + `"]}`, want: http.StatusAccepted, waitEcosystem: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))

			// The matching-repo case spawns detectEcosystemsAsync, a background
			// goroutine that walks the repo dir. Wait for its completion event so
			// t.TempDir() cleanup doesn't race the concurrent directory walk.
			done := make(chan struct{})
			if tc.waitEcosystem {
				bus := notification.NewEventBus()
				srv.SetEventBus(bus)
				var once sync.Once
				unsub := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventEcosystemComplete}},
					func(notification.Event) { once.Do(func() { close(done) }) })
				defer unsub()
			}

			req := newLocalRequest(http.MethodPost, "/api/post-sync", strings.NewReader(tc.body))
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.want, w.Body.String())
			}

			if tc.waitEcosystem {
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Fatal("timed out waiting for ecosystem detection to complete")
				}
			}
		})
	}
}

// TestBuildCommandRunCmdNoSSHPass pins that gol cluster commands no longer
// receive a keyring password: gol's cluster plugin never uses SSH.
func TestBuildCommandRunCmdNoSSHPass(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}
	binDir := t.TempDir()
	writeSecretTool(t, binDir)
	t.Setenv("PATH", binDir)

	for _, command := range []string{"gol cluster switch x", "gol cluster status"} {
		t.Run(command, func(t *testing.T) {
			cmd := buildCommandRunCmd(context.Background(), commandRunRequest{Command: command, Repo: t.TempDir()})
			for _, kv := range cmd.Env {
				if strings.Contains(kv, "s3cr3t") {
					t.Fatalf("env leaks keyring secret: %q", kv)
				}
			}
		})
	}
}

func writeSecretTool(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "secret-tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 's3cr3t\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestStreamSecurityFixStatus(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	state := &security.FixJobState{
		RepoID:    id,
		RepoPath:  repoPath,
		Status:    security.FixFixing,
		Step:      3,
		Output:    []string{"line one"},
		StartedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := srv.securityStore.SaveFixState(state); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w := httptest.NewRecorder()
	// The job never ends, so the stream is ended once it has sent what is
	// checked below.
	srv.streamSecurityFixStatus(ctx, w, flushFunc(func() {
		if strings.Contains(w.Body.String(), "event: step") {
			cancel()
		}
	}), id)

	body := w.Body.String()
	for _, want := range []string{"event: output", "line one", "event: step"} {
		if !strings.Contains(body, want) {
			t.Fatalf("stream body = %q, want %q", body, want)
		}
	}
}

// flushFunc is an http.Flusher that calls itself on each flush.
type flushFunc func()

func (f flushFunc) Flush() { f() }

func TestStreamSecurityFixStatusCompletesWhenJobMissing(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	w := httptest.NewRecorder()
	srv.streamSecurityFixStatus(ctx, w, w, "missing")

	var seen map[string]string
	for _, line := range strings.Split(w.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &seen); err != nil {
				t.Fatal(err)
			}
		}
	}
	if seen[jsonKeyStatus] != "completed" {
		t.Fatalf("done event data = %v, want completed", seen)
	}
}
