package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// golemStatsServer tracks one git repository with the given remote ("" for
// none) and points golem's config at a temp directory holding `runs` saved
// runs for github.com/acme/widget.
func golemStatsServer(t *testing.T, remote string, runs int) (*Server, string) {
	t.Helper()
	repo := t.TempDir()
	gitCmds := [][]string{{"init", "-q"}}
	if remote != "" {
		gitCmds = append(gitCmds, []string{"remote", "add", "origin", remote})
	}
	for _, args := range gitCmds {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	// No test reaches the real gol; tests of its answer replace this again.
	stubGolLookPath(t, "")
	golemDir := t.TempDir()
	t.Setenv("GOLEM_CONFIG_DIR", golemDir)
	statsDir := filepath.Join(golemDir, "stats")
	if err := os.MkdirAll(statsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lines string
	for i := range runs {
		at := time.Now().Add(-time.Duration(i) * 20 * 24 * time.Hour).Format(time.RFC3339)
		lines += fmt.Sprintf(`{"schema":1,"repo":"github.com/acme/widget","at":%q,"command":"build","result":"passed","seconds":2}`+"\n", at)
	}
	if err := os.WriteFile(filepath.Join(statsDir, "github.com_acme_widget.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{ServerPort: 8420, Repos: []config.RepoEntry{{Path: repo}}}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })
	t.Cleanup(srv.Close)
	return srv, git.PathToID(repo)
}

func TestHandleGolemStats(t *testing.T) {
	const remote = "git@github.com:acme/widget.git"
	tests := []struct {
		name          string
		remote        string
		query         string
		wantAvailable bool
		wantRuns      int
		wantDays      int
	}{
		{name: "default window", remote: remote, wantAvailable: true, wantRuns: 2, wantDays: 30},
		{name: "seven days", remote: remote, query: "?days=7", wantAvailable: true, wantRuns: 1, wantDays: 7},
		{name: "all time", remote: remote, query: "?days=0", wantAvailable: true, wantRuns: 3, wantDays: 0},
		{name: "invalid window falls back", remote: remote, query: "?days=-4", wantAvailable: true, wantRuns: 2, wantDays: 30},
		{name: "no remote", remote: "", wantAvailable: false, wantDays: 30},
		{name: "no saved runs for this remote", remote: "git@github.com:acme/other.git", wantAvailable: false, wantDays: 30},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, repoID := golemStatsServer(t, tc.remote, 3)
			rr := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodGet, "/api/repos/"+repoID+"/golem-stats"+tc.query, nil))
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rr.Code)
			}
			var body golemStatsResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Available != tc.wantAvailable || body.Summary.Runs != tc.wantRuns || body.Summary.Days != tc.wantDays {
				t.Errorf("got available=%v runs=%d days=%d, want %v/%d/%d",
					body.Available, body.Summary.Runs, body.Summary.Days, tc.wantAvailable, tc.wantRuns, tc.wantDays)
			}
		})
	}
}

func TestHandleGolemStats_NotFound(t *testing.T) {
	srv, _ := golemStatsServer(t, "", 0)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodGet, "/api/repos/nonexistent/golem-stats", nil))
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}

// answeringGol writes a stand-in for gol that prints the given document.
func answeringGol(t *testing.T, document string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	golPath := filepath.Join(t.TempDir(), cmdGol)
	writeFakeTool(t, golPath, "#!/bin/sh\ncat <<'END'\n"+document+"\nEND\n")
	return golPath
}

func TestHandleGolemStats_FromGol(t *testing.T) {
	const (
		remote = "git@github.com:acme/widget.git"
		empty  = `{"schema":1,"runs":{},"reliability":{},"timing":{},"security":{"available":%t},"achievements":[]}`
		full   = `{"schema":1,"runs":{"runs":9},"reliability":{},"timing":{},"security":{},"achievements":[{"id":"quick-fix","group":"runs"}]}`
	)
	tests := []struct {
		name          string
		document      string
		saved         int
		wantAvailable bool
		wantRuns      int
		wantGolem     bool
	}{
		{name: "golem's numbers", document: full, wantAvailable: true, wantRuns: 9, wantGolem: true},
		{name: "scans only", document: fmt.Sprintf(empty, true), wantAvailable: true, wantGolem: true},
		{name: "only older runs", document: fmt.Sprintf(empty, false), saved: 2, wantAvailable: true, wantGolem: true},
		{name: "nothing", document: fmt.Sprintf(empty, false), wantGolem: true},
		{name: "another schema", document: `{"schema":2}`, saved: 2, wantAvailable: true, wantRuns: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, repoID := golemStatsServer(t, remote, tc.saved)
			stubGolLookPath(t, answeringGol(t, tc.document))
			rr := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodGet, "/api/repos/"+repoID+"/golem-stats?days=0", nil))
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rr.Code)
			}
			var body golemStatsResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Available != tc.wantAvailable || body.Summary.Runs != tc.wantRuns || (body.Golem != nil) != tc.wantGolem {
				t.Errorf("got available=%v runs=%d golem=%v", body.Available, body.Summary.Runs, body.Golem != nil)
			}
		})
	}
}

func TestAbsolutePathList(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	sep := string(os.PathListSeparator)
	in := strings.Join([]string{".", first, "", "bin", second}, sep)
	if got, want := absolutePathList(in), first+sep+second; got != want {
		t.Errorf("absolutePathList(%q) = %q, want %q", in, got, want)
	}
}
