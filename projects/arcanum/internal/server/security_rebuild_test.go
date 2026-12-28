package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

// installFakeBash puts a fake `bash` on PATH that appends every command it is
// asked to run (invoked as `bash -l -c "<command>"`) to logPath, then exits 0.
// This lets tests observe which gol commands the real security.Scanner
// actually executed without needing a real gol CLI.
func installFakeBash(t *testing.T, logPath string) {
	t.Helper()
	fakeBashDir := t.TempDir()
	fakeBash := filepath.Join(fakeBashDir, "bash")
	script := "#!/bin/sh\necho \"$3\" >> \"" + logPath + "\"\nexit 0\n"
	if err := os.WriteFile(fakeBash, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBashDir)
}

// runAndWaitForScans subscribes to security scan completion events, invokes
// trigger, then blocks until count scans have finished (or fails the test on
// timeout).
func runAndWaitForScans(t *testing.T, bus *notification.EventBus, count int, trigger func()) {
	t.Helper()
	done := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	remaining := count
	unsub := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{
		notification.EventSecurityScanComplete,
		notification.EventSecurityScanFailed,
	}}, func(notification.Event) {
		mu.Lock()
		remaining--
		finished := remaining <= 0
		mu.Unlock()
		if finished {
			once.Do(func() { close(done) })
		}
	})
	defer unsub()

	trigger()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for security scan(s) to complete")
	}
}

// writeSBOMs pre-populates repoPath's SBOM directory so a non-rebuild scan
// has something to reuse and can skip the (slow) build step.
func writeSBOMs(t *testing.T, repoPath string) {
	t.Helper()
	sbomsDir := filepath.Join(repoPath, "artifacts", "sboms")
	if err := os.MkdirAll(sbomsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sbomsDir, "existing.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// markGolem makes repoPath a golem-managed repo the same way a real one is
// detected: by the presence of a version.yaml marker at its root. Note that a
// real golem repo's configured ecosystems list its languages (go, node, ...)
// and typically does NOT contain a "golem" tag, which is why the marker file
// rather than the tag is what gates the build step.
func markGolem(t *testing.T, repoPath string) {
	t.Helper()
	p := filepath.Join(repoPath, "version.yaml")
	if err := os.WriteFile(p, []byte("major: 0\nminor: 1\npatch: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newSecurityTestServer(t *testing.T, cfg *config.Config, g *mockGit) *Server {
	t.Helper()
	return NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
}

func TestDecodeRebuildOption(t *testing.T) {
	tests := []struct {
		name string
		body string
		nil  bool
		want bool
	}{
		{name: "absent body (nil)", nil: true, want: true},
		{name: "empty body", body: "", want: true},
		{name: "empty object", body: "{}", want: true},
		{name: "explicit true", body: `{"rebuild":true}`, want: true},
		{name: "explicit false", body: `{"rebuild":false}`, want: false},
		{name: "malformed json", body: "{not-json", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var req *http.Request
			if tc.nil {
				req = newLocalRequest(http.MethodPost, "/", nil)
			} else {
				req = newLocalRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			}
			if got := decodeRebuildOption(req); got != tc.want {
				t.Errorf("decodeRebuildOption() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRepoHasGolem pins the server's golem detection to the presence of a
// version.yaml marker rather than the configured ecosystem tags. A repo can be
// golem-managed while its ecosystems list only names its languages (go, node,
// python, ...), which is the common case; keying off the tags made the backend
// refuse a rebuild that the UI had already offered.
func TestRepoHasGolem(t *testing.T) {
	tests := []struct {
		name         string
		writeVersion bool
		ecosystems   []string
		want         bool
	}{
		{name: "version.yaml present, no golem tag", writeVersion: true, ecosystems: []string{"go", "node"}, want: true},
		{name: "version.yaml present, no ecosystems", writeVersion: true, ecosystems: nil, want: true},
		{name: "no version.yaml, golem tag present", ecosystems: []string{"go", "golem"}, want: false},
		{name: "no version.yaml, no ecosystems", ecosystems: nil, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			if tc.writeVersion {
				versionPath := filepath.Join(repoPath, "version.yaml")
				if err := os.WriteFile(versionPath, []byte("major: 0\nminor: 1\npatch: 0\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath, Ecosystems: tc.ecosystems}}}
			srv := newSecurityTestServer(t, cfg, &mockGit{})
			if got := srv.repoHasGolem(repoPath); got != tc.want {
				t.Errorf("repoHasGolem() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestHandleTriggerSecurityScan_RebuildOption drives the manual "Run scan"
// endpoint end-to-end (real security.Scanner, fake bash) and asserts that the
// requested rebuild option controls whether the build step actually runs,
// for every documented body shape.
func TestHandleTriggerSecurityScan_RebuildOption(t *testing.T) {
	tests := []struct {
		name        string
		nilBody     bool
		body        string
		wantRebuild bool
	}{
		{name: "absent body defaults to rebuild", nilBody: true, wantRebuild: true},
		{name: "empty object defaults to rebuild", body: "{}", wantRebuild: true},
		{name: "explicit rebuild true", body: `{"rebuild":true}`, wantRebuild: true},
		{name: "explicit rebuild false", body: `{"rebuild":false}`, wantRebuild: false},
		{name: "malformed json defaults to rebuild", body: "{not-json", wantRebuild: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			// SBOMs already exist so a non-rebuild scan has a reason to skip
			// the build step; a rebuild scan must still build despite them.
			writeSBOMs(t, repoPath)
			markGolem(t, repoPath)
			id := git.PathToID(repoPath)

			logPath := filepath.Join(t.TempDir(), "bash.log")
			installFakeBash(t, logPath)

			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath, Ecosystems: []string{"go"}}}}
			srv := newSecurityTestServer(t, cfg, &mockGit{
				getRepoInfo: func(p string) (*git.RepoInfo, error) {
					return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p, Branch: "main"}, nil
				},
			})

			bus := notification.NewEventBus()
			srv.SetEventBus(bus)
			srv.securityScanner.SetEventBus(bus)

			var req *http.Request
			if tc.nilBody {
				req = newLocalRequest(http.MethodPost, "/api/repos/"+id+"/security/scan", nil)
			} else {
				req = newLocalRequest(http.MethodPost, "/api/repos/"+id+"/security/scan", strings.NewReader(tc.body))
			}
			w := httptest.NewRecorder()

			runAndWaitForScans(t, bus, 1, func() {
				srv.Handler().ServeHTTP(w, req)
			})

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
			}

			logBytes, _ := os.ReadFile(logPath)
			built := strings.Contains(string(logBytes), "gol build")
			if built != tc.wantRebuild {
				t.Fatalf("build invoked = %v, want %v (log: %q)", built, tc.wantRebuild, string(logBytes))
			}
		})
	}
}

// TestTriggerSecurityScans_RebuildOnlyForUpdatedRepos verifies that the sync
// path (scan_handlers.go's triggerSecurityScans) passes Rebuild=true only for repos
// that were actually updated by the sync, even though a repo scanned for the
// first time (or retried after failure) is still queued for scanning.
func TestTriggerSecurityScans_RebuildOnlyForUpdatedRepos(t *testing.T) {
	repoUpdated := t.TempDir()
	repoNotUpdated := t.TempDir()
	// repoNotUpdated already has SBOMs, so it will only rebuild if Rebuild is
	// explicitly requested; repoUpdated deliberately has none, to prove that
	// Rebuild -- not "no SBOMs yet" -- is what forces its build.
	writeSBOMs(t, repoNotUpdated)
	markGolem(t, repoUpdated)
	markGolem(t, repoNotUpdated)

	logPath := filepath.Join(t.TempDir(), "bash.log")
	installFakeBash(t, logPath)

	cfg := &config.Config{Repos: []config.RepoEntry{
		{Path: repoUpdated, Ecosystems: []string{"go"}},
		{Path: repoNotUpdated, Ecosystems: []string{"go"}},
	}}
	srv := newSecurityTestServer(t, cfg, &mockGit{})

	bus := notification.NewEventBus()
	srv.SetEventBus(bus)
	srv.securityScanner.SetEventBus(bus)

	runAndWaitForScans(t, bus, 2, func() {
		srv.triggerSecurityScans(t.Context(), []string{repoUpdated}, []string{repoUpdated, repoNotUpdated})
	})

	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("reading fake bash log: %v", err)
	}
	if buildCount := strings.Count(string(logBytes), "gol build"); buildCount != 1 {
		t.Fatalf("expected exactly 1 build invocation (only for the updated repo), got %d; log: %q",
			buildCount, string(logBytes))
	}
}
