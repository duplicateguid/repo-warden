package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/scanner"
)

const scanEndpoint = "/api/scan"

type scanResponse struct {
	Found   int      `json:"found"`
	Added   int      `json:"added"`
	Removed int      `json:"removed"`
	Repos   []string `json:"repos"`
	Missing []string `json:"missing"`
	Error   string   `json:"error"`
}

// scanServer builds a server whose scanner serves canned results per root; a
// root absent from the map is reported unavailable, like a real missing path.
func scanServer(t *testing.T, cfg *config.Config, roots map[string][]string) *Server {
	t.Helper()
	sc := &mockScanner{scan: func(root string) ([]string, error) {
		repos, ok := roots[root]
		if !ok {
			return nil, fmt.Errorf("%w: %s", scanner.ErrRootUnavailable, root)
		}
		return repos, nil
	}}
	srv := NewWithDeps(cfg, &mockGit{}, sc, func(*config.Config) error { return nil }, WithSecurityDir(bestEffortTempDir(t)), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	return srv
}

// bestEffortTempDir returns a temp dir whose removal never fails the test.
// A successful scan kicks off untracked background security scans that can
// still be writing their state when the test ends; t.TempDir would fail the
// test on that race ("directory not empty").
func bestEffortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "arcanum-scan-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func postScan(t *testing.T, srv *Server, body string) (int, scanResponse) {
	t.Helper()
	rr := serveRecorder(srv, http.MethodPost, scanEndpoint, body)
	var out scanResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("invalid JSON %q: %v", rr.Body.String(), err)
	}
	return rr.Code, out
}

func TestHandleScanRejectsUnavailableExplicitPath(t *testing.T) {
	cfg := &config.Config{}
	srv := scanServer(t, cfg, map[string][]string{})

	code, out := postScan(t, srv, `{"path":"/home/Git/typo"}`)

	if code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", code)
	}
	if !strings.Contains(out.Error, "/home/Git/typo") {
		t.Errorf("error = %q, want it to name the path", out.Error)
	}
	if len(cfg.ScanRoots) != 0 {
		t.Errorf("a dead path was registered as a scan root: %v", cfg.ScanRoots)
	}
}

// scanBody returns a scan request body for path.
func scanBody(t *testing.T, path string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestHandleScanRefusesNonDirectoryBeforeScanning(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, path string }{
		{"missing", filepath.Join(dir, "missing")},
		{"regular file", file},
		{"traversal to a missing directory", dir + "/../" + filepath.Base(dir) + "/missing"},
		{"relative and missing", "no-such-directory"},
		{"option-like", "--help"},
		{"NUL byte", dir + "\x00"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			srv := scanServer(t, cfg, nil)
			srv.scanner = &mockScanner{scan: func(root string) ([]string, error) {
				t.Errorf("scanner received %q", root)
				return nil, nil
			}}

			code, out := postScan(t, srv, scanBody(t, tc.path))

			if code != http.StatusBadRequest || !strings.HasPrefix(out.Error, errScanPathPrefix) {
				t.Errorf("status = %d, error = %q, want 400 naming the path", code, out.Error)
			}
			if len(cfg.ScanRoots) != 0 {
				t.Errorf("a refused path was registered as a scan root: %v", cfg.ScanRoots)
			}
		})
	}
}

func TestHandleScanCleansExplicitPath(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "Git")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	for _, path := range []string{root, root + "/", root + "/../Git/.", "Git", "./Git"} {
		t.Run(path, func(t *testing.T) {
			cfg := &config.Config{}
			srv := scanServer(t, cfg, map[string][]string{root: {}})

			code, out := postScan(t, srv, scanBody(t, path))

			if code != http.StatusOK {
				t.Fatalf("status = %d, error = %q", code, out.Error)
			}
			if len(cfg.ScanRoots) != 1 || cfg.ScanRoots[0] != root {
				t.Errorf("scan roots = %v, want [%s]", cfg.ScanRoots, root)
			}
		})
	}
}

// A directory that disappears between the handler's check and the walk is
// still reported as a bad request and not registered.
func TestHandleScanRejectsPathThatVanishes(t *testing.T) {
	cfg := &config.Config{}
	srv := scanServer(t, cfg, nil)

	code, out := postScan(t, srv, scanBody(t, t.TempDir()))

	if code != http.StatusBadRequest || !strings.HasPrefix(out.Error, errScanPathPrefix) {
		t.Fatalf("status = %d, error = %q, want 400", code, out.Error)
	}
	if len(cfg.ScanRoots) != 0 {
		t.Errorf("scan roots = %v, want none", cfg.ScanRoots)
	}
}

func TestHandleScanExpandsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, "Git")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "alpha")
	cfg := &config.Config{}
	srv := scanServer(t, cfg, map[string][]string{root: {repo}})

	code, out := postScan(t, srv, `{"path":"~/Git"}`)

	if code != http.StatusOK || out.Added != 1 {
		t.Fatalf("status = %d, added = %d, error = %q", code, out.Added, out.Error)
	}
	if len(cfg.ScanRoots) != 1 || cfg.ScanRoots[0] != root {
		t.Errorf("scan roots = %v, want [%s]", cfg.ScanRoots, root)
	}
}

func TestHandleScanSkipsMissingRootsWithoutPruning(t *testing.T) {
	const live, dead = "/roots/live", "/roots/dead"
	cfg := &config.Config{
		ScanRoots: []string{live, dead},
		Repos: []config.RepoEntry{
			{Path: live + "/gone"},
			{Path: dead + "/kept"},
		},
	}
	srv := scanServer(t, cfg, map[string][]string{live: {live + "/fresh"}})

	code, out := postScan(t, srv, "")

	if code != http.StatusOK {
		t.Fatalf("status = %d, error = %q", code, out.Error)
	}
	if out.Added != 1 || out.Removed != 1 {
		t.Errorf("added = %d, removed = %d, want 1 and 1", out.Added, out.Removed)
	}
	if len(out.Missing) != 1 || out.Missing[0] != dead {
		t.Errorf("missing = %v, want [%s]", out.Missing, dead)
	}
	// Read under the lock: the scan leaves ecosystem detection writing.
	paths := srv.RepoPaths()
	want := []string{dead + "/kept", live + "/fresh"}
	if len(paths) != len(want) || paths[0] != want[0] || paths[1] != want[1] {
		t.Errorf("repos = %v, want %v (repos under an unavailable root must be kept)", paths, want)
	}
}

func TestHandleScanFailsWhenEveryRootIsMissing(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{"/roots/dead"}, Repos: []config.RepoEntry{{Path: "/roots/dead/kept"}}}
	srv := scanServer(t, cfg, map[string][]string{})

	code, out := postScan(t, srv, "")

	if code != http.StatusBadRequest || !strings.Contains(out.Error, "/roots/dead") {
		t.Fatalf("status = %d, error = %q; want 400 naming the root", code, out.Error)
	}
	if paths := srv.RepoPaths(); len(paths) != 1 {
		t.Errorf("repos were pruned against an unavailable root: %v", paths)
	}
}

func TestHandleScanWithoutRoots(t *testing.T) {
	srv := scanServer(t, &config.Config{}, map[string][]string{})
	code, out := postScan(t, srv, "")
	if code != http.StatusBadRequest || out.Error != errNoScanRoots {
		t.Fatalf("status = %d, error = %q", code, out.Error)
	}
}

func TestHandleScanPropagatesScannerFailure(t *testing.T) {
	srv := scanServer(t, &config.Config{ScanRoots: []string{"/roots/live"}}, nil)
	srv.scanner = &mockScanner{scan: func(string) ([]string, error) { return nil, errors.New("permission denied") }}
	code, out := postScan(t, srv, "")
	if code != http.StatusInternalServerError || out.Error != "permission denied" {
		t.Fatalf("status = %d, error = %q", code, out.Error)
	}
}

// fakeConfigFile stands in for config.yaml: an external writer replaces the
// content and bumps the modification time, as the `arc` CLI does on disk.
type fakeConfigFile struct {
	cfg     *config.Config
	stamp   time.Time
	loadErr error
	loads   int
}

func (f *fakeConfigFile) load() (*config.Config, error) {
	f.loads++
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	clone := *f.cfg
	return &clone, nil
}

func (f *fakeConfigFile) write(cfg *config.Config) {
	f.cfg = cfg
	f.stamp = f.stamp.Add(time.Second)
}

func reloadServer(t *testing.T, cfg *config.Config) (*Server, *fakeConfigFile) {
	t.Helper()
	file := &fakeConfigFile{cfg: cfg, stamp: time.Unix(1_700_000_000, 0)}
	srv := scanServer(t, cfg, map[string][]string{})
	srv.cfgSource = newConfigSource(file.load, func() time.Time { return file.stamp })
	srv.save = func(c *config.Config) error {
		clone := *c
		file.write(&clone)
		return nil
	}
	return srv, file
}

func TestExternalConfigChangeIsPickedUp(t *testing.T) {
	srv, file := reloadServer(t, &config.Config{})

	srv.reloadConfigIfChanged()
	if file.loads != 0 {
		t.Fatalf("reloaded an unchanged file %d times", file.loads)
	}

	// `arc scan` in a terminal: the file changes behind the daemon's back.
	file.write(&config.Config{Repos: []config.RepoEntry{{Path: "/repos/from-cli"}}, ScanRoots: []string{"/repos"}})

	rr := serveRecorder(srv, http.MethodGet, "/api/config", "")
	var got config.Config
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid config JSON: %v", err)
	}
	if len(got.Repos) != 1 || got.Repos[0].Path != "/repos/from-cli" {
		t.Errorf("repos = %v, want the CLI-added repo", got.Repos)
	}

	srv.reloadConfigIfChanged()
	if file.loads != 1 {
		t.Errorf("loads = %d, want exactly one reload per external change", file.loads)
	}
}

// TestDaemonSaveKeepsExternalChange is the regression test for the daemon
// clobbering a CLI scan: its next save must build on the file, not replace it.
func TestDaemonSaveKeepsExternalChange(t *testing.T) {
	srv, file := reloadServer(t, &config.Config{})
	file.write(&config.Config{Repos: []config.RepoEntry{{Path: "/repos/from-cli"}}})

	if err := srv.updateConfig(func() { srv.cfg.Theme = "dusk" }); err != nil {
		t.Fatalf("updateConfig() error: %v", err)
	}

	if len(file.cfg.Repos) != 1 || file.cfg.Theme != "dusk" {
		t.Errorf("saved config = %+v, want the CLI repo and the daemon's change", file.cfg)
	}
	loadsAfterSave := file.loads
	srv.reloadConfigIfChanged()
	if file.loads != loadsAfterSave {
		t.Error("the daemon's own save was mistaken for an external change")
	}
}

func TestExternalConfigReloadFailureKeepsLiveConfig(t *testing.T) {
	srv, file := reloadServer(t, &config.Config{Theme: "live"})
	file.write(&config.Config{Theme: "broken"})
	file.loadErr = errors.New("yaml: half-written file")

	srv.reloadConfigIfChanged()
	if srv.cfg.Theme != "live" {
		t.Errorf("theme = %q, want the live config kept", srv.cfg.Theme)
	}

	file.loadErr = nil
	srv.reloadConfigIfChanged()
	if srv.cfg.Theme != "broken" {
		t.Errorf("theme = %q, want the reload retried once the file parses", srv.cfg.Theme)
	}
}

func TestConfigSourceIgnoresMissingFile(t *testing.T) {
	src := newConfigSource(func() (*config.Config, error) { return nil, os.ErrNotExist }, func() time.Time { return time.Time{} })
	if _, changed := src.changed(); changed {
		t.Error("a missing config file must not count as a change")
	}
	var nilSource *configSource
	nilSource.markSeen()
	if _, changed := nilSource.changed(); changed {
		t.Error("a nil source must never report a change")
	}
}
