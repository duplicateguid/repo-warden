package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func boolPtr(b bool) *bool { return &b }

func TestCommandExitCode(t *testing.T) {
	// Produce a genuine *exec.ExitError portably by re-executing this
	// test binary in a helper mode that exits 7 (avoids depending on bash).
	helper := exec.Command(os.Args[0], "-test.run=TestHelperProcessExit7")
	helper.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS_EXIT7=1")
	exitErr := helper.Run()

	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "nil error", err: nil, want: 0},
		{name: "non-exit error", err: errors.New("boom"), want: exitCodeStopped},
		{name: "exit error", err: exitErr, want: 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandExitCode(tt.err); got != tt.want {
				t.Fatalf("commandExitCode() = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestHelperProcessExit7 is not a real test; it is a helper subprocess used
// by TestCommandExitCode to generate a real *exec.ExitError with code 7.
func TestHelperProcessExit7(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS_EXIT7") != "1" {
		return
	}
	os.Exit(7)
}

func TestChangedSyncPaths(t *testing.T) {
	pathA := "/repos/a"
	pathB := "/repos/b"
	pathC := "/repos/c"
	syncPaths := []string{pathA, pathB, pathC}
	idA := git.PathToID(pathA)
	idB := git.PathToID(pathB)

	tests := []struct {
		name    string
		results []repoSyncResult
		want    []string
	}{
		{
			name:    "nil result skipped",
			results: []repoSyncResult{{RepoID: idA, Result: nil}},
			want:    nil,
		},
		{
			name:    "skipped status excluded",
			results: []repoSyncResult{{RepoID: idA, Result: &git.SyncResult{Status: git.SyncStatusSkipped}}},
			want:    nil,
		},
		{
			name:    "synced included",
			results: []repoSyncResult{{RepoID: idA, Result: &git.SyncResult{Status: git.SyncStatusSynced}}},
			want:    []string{pathA},
		},
		{
			name:    "cleaned included",
			results: []repoSyncResult{{RepoID: idB, Result: &git.SyncResult{Status: git.SyncStatusCleaned}}},
			want:    []string{pathB},
		},
		{
			name: "mixed results",
			results: []repoSyncResult{
				{RepoID: idA, Result: &git.SyncResult{Status: git.SyncStatusSynced}},
				{RepoID: idB, Result: &git.SyncResult{Status: git.SyncStatusFailed}},
			},
			want: []string{pathA},
		},
		{
			name:    "unknown repo id not matched",
			results: []repoSyncResult{{RepoID: "does-not-exist", Result: &git.SyncResult{Status: git.SyncStatusSynced}}},
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := changedSyncPaths(tt.results, syncPaths)
			if len(got) != len(tt.want) {
				t.Fatalf("changedSyncPaths() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("changedSyncPaths() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestApplyPresentConfigFields(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		newCfg config.Config
		verify func(*testing.T, *config.Config)
	}{
		{
			name:   "absent key leaves value untouched",
			raw:    `{"pr_display":"x"}`,
			newCfg: config.Config{AutoUpdate: boolPtr(true)},
			verify: func(t *testing.T, c *config.Config) {
				if c.AutoUpdate != nil {
					t.Fatal("auto_update should be untouched when key absent")
				}
			},
		},
		{
			name:   "present bool key applied",
			raw:    `{"auto_update":true}`,
			newCfg: config.Config{AutoUpdate: boolPtr(true)},
			verify: func(t *testing.T, c *config.Config) {
				if c.AutoUpdate == nil || !*c.AutoUpdate {
					t.Fatal("auto_update should be applied when key present")
				}
			},
		},
		{
			name:   "present int key applied",
			raw:    `{"pr_cache_ttl_minutes":15}`,
			newCfg: config.Config{PRCacheTTLMinutes: 15},
			verify: func(t *testing.T, c *config.Config) {
				if c.PRCacheTTLMinutes != 15 {
					t.Fatalf("pr_cache_ttl_minutes = %d, want 15", c.PRCacheTTLMinutes)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(tt.raw), &raw); err != nil {
				t.Fatalf("bad test JSON: %v", err)
			}
			s := &Server{cfg: &config.Config{}}
			newCfg := tt.newCfg
			s.applyPresentConfigFields(raw, &newCfg)
			tt.verify(t, s.cfg)
		})
	}
}

func TestApplyNonZeroConfigFields(t *testing.T) {
	s := &Server{cfg: &config.Config{
		ServerPort:       8080,
		Theme:            "dark",
		TerminalEmulator: "kitty",
	}}
	// Empty newCfg must not clobber existing non-zero values.
	s.applyNonZeroConfigFields(&config.Config{})
	if s.cfg.ServerPort != 8080 || s.cfg.Theme != "dark" || s.cfg.TerminalEmulator != "kitty" {
		t.Fatalf("empty newCfg clobbered existing config: %+v", s.cfg)
	}
	// Non-zero fields overwrite.
	s.applyNonZeroConfigFields(&config.Config{ServerPort: 9090, Theme: "light"})
	if s.cfg.ServerPort != 9090 || s.cfg.Theme != "light" {
		t.Fatalf("non-zero fields not applied: %+v", s.cfg)
	}
	if s.cfg.TerminalEmulator != "kitty" {
		t.Fatal("unset field should be preserved")
	}
}

func TestWSAuthorized(t *testing.T) {
	tests := []struct {
		name      string
		authToken string
		query     string
		want      bool
		wantCode  int
	}{
		{name: "no auth token required", authToken: "", query: "", want: true},
		{name: "correct token", authToken: "tok", query: "token=tok", want: true},
		{name: "wrong token", authToken: "tok", query: "token=nope", want: false, wantCode: http.StatusUnauthorized},
		{name: "missing token", authToken: "tok", query: "", want: false, wantCode: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{authToken: tt.authToken}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/ws?"+tt.query, nil)
			got := s.wsAuthorized(rec, req)
			if got != tt.want {
				t.Fatalf("wsAuthorized() = %v, want %v", got, tt.want)
			}
			if !tt.want && rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}
