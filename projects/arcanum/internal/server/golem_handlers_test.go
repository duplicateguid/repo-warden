package server

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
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
)

// writeGolemConfig writes a golem config fixture under home and redirects
// the config lookup at it. Overriding the lookup is what makes these tests
// hermetic: golemConfigPaths consults GOLEM_CONFIG_DIR and XDG_CONFIG_HOME,
// so on a host that has either, setting HOME alone is not enough — the real
// file wins and the fixture is silently ignored. The status command is stubbed
// to fail so no test shells out to a real gol.
func writeGolemConfig(t *testing.T, home, content string) {
	t.Helper()
	cfgDir := filepath.Join(home, ".golem")
	if testErr := os.MkdirAll(cfgDir, 0o755); testErr != nil {
		t.Fatalf("mkdir golem config: %v", testErr)
	}
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if testErr := os.WriteFile(cfgPath, []byte(content), 0o644); testErr != nil {
		t.Fatalf("write golem config: %v", testErr)
	}
	original := golemConfigPathsFn
	t.Cleanup(func() { golemConfigPathsFn = original })
	golemConfigPathsFn = func() []string { return []string{cfgPath} }
	originalStatus := golemStatusRunFn
	t.Cleanup(func() { golemStatusRunFn = originalStatus })
	golemStatusRunFn = func(context.Context) ([]byte, error) { return nil, errors.New("gol not available") }
}

func TestGolemConfigPathsOrder(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	override := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "defaults",
			env:  map[string]string{golemConfigDirEnv: "", xdgConfigHomeEnv: ""},
			want: []string{
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
		{
			name: "xdg and explicit directory come first",
			env:  map[string]string{golemConfigDirEnv: override, xdgConfigHomeEnv: xdg},
			want: []string{
				filepath.Join(override, "config.yaml"),
				filepath.Join(xdg, "golem", "config.yaml"),
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
		{
			name: "relative xdg is ignored",
			env:  map[string]string{golemConfigDirEnv: "", xdgConfigHomeEnv: "relative/dir"},
			want: []string{
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			got := golemConfigPaths()
			for _, p := range got {
				if strings.HasPrefix(p, "/etc") {
					t.Fatalf("golemConfigPaths() contains system path %q", p)
				}
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("golemConfigPaths() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHandleGolemClustersSuccess(t *testing.T) {
	home := t.TempDir()
	writeGolemConfig(t, home, strings.Join([]string{
		"active-cluster: dev",
		"clusters:",
		"  dev:",
		"    kube-context: ctx-dev",
		"    registries: [reg1]",
		"",
	}, "\n"))
	t.Setenv("HOME", home)
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	rr := serveRecorder(srv, http.MethodGet, "/api/golem/clusters", "")
	requireStatus(t, rr, http.StatusOK)
}

func TestGolemStatus(t *testing.T) {
	tests := []struct {
		name string
		out  string
		err  error
		want golemClusterStatus
	}{
		{name: "aligned", out: `{"cluster":"dev","state":"aligned","current_context":"c","expected_context":"c","remedy":""}`,
			want: golemClusterStatus{State: "aligned", CurrentContext: "c", ExpectedContext: "c"}},
		{name: "drifted", out: `{"state":"drifted","current_context":"a","expected_context":"b","remedy":"gol cluster switch dev"}`,
			want: golemClusterStatus{State: "drifted", CurrentContext: "a", ExpectedContext: "b", Remedy: "gol cluster switch dev"}},
		{name: "unknown", out: `{"state":"unknown","expected_context":"b"}`, want: golemClusterStatus{State: "unknown", ExpectedContext: "b"}},
		{name: "not applicable", out: `{"state":"not-applicable"}`, want: golemClusterStatus{State: "not-applicable"}},
		{name: "no active cluster", out: `{"state":"no-active-cluster"}`, want: golemClusterStatus{State: "no-active-cluster"}},
		{name: "run failure", err: errors.New("exec: gol: not found"), want: golemClusterStatus{State: golemStateUnavailable}},
		{name: "not json", out: "Error: unknown command \"cluster\"", want: golemClusterStatus{State: golemStateUnavailable}},
		{name: "json without state", out: `{}`, want: golemClusterStatus{State: golemStateUnavailable}},
	}
	original := golemStatusRunFn
	t.Cleanup(func() { golemStatusRunFn = original })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golemStatusRunFn = func(context.Context) ([]byte, error) { return []byte(tt.out), tt.err }
			if got := golemStatus(context.Background()); got != tt.want {
				t.Fatalf("golemStatus() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// stubGolLookPath points the executable lookup at golPath, or reports gol as
// missing when golPath is empty. PATH alone cannot do this: the expanded path
// puts system directories first, so a host-installed gol would run.
func stubGolLookPath(t *testing.T, golPath string) {
	t.Helper()
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) {
		if name != cmdGol || golPath == "" {
			return "", exec.ErrNotFound
		}
		return golPath, nil
	}
}

func TestRunGolemClusterStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}
	const driftedJSON = "{\"state\":\"drifted\"}\n"
	const printDrifted = "#!/bin/sh\necho '{\"state\":\"drifted\"}'\n"
	tests := []struct {
		name    string
		script  string
		timeout time.Duration
		want    string
		wantErr error
		failed  bool
	}{
		{name: "json with exit 1 is kept", script: printDrifted + "exit 1\n", want: driftedJSON},
		{name: "exit 0", script: printDrifted, want: driftedJSON},
		{name: "gol missing", wantErr: exec.ErrNotFound, failed: true},
		{name: "no output and failure", script: "#!/bin/sh\necho 'unknown command' >&2\nexit 1\n", failed: true},
		{name: "child holding stdout open", script: printDrifted + "/bin/sleep 3 &\n", want: driftedJSON},
		{name: "timeout discards partial output", script: printDrifted + "/bin/sleep 3\n",
			timeout: 200 * time.Millisecond, wantErr: context.DeadlineExceeded, failed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golPath := ""
			if tt.script != "" {
				golPath = filepath.Join(t.TempDir(), cmdGol)
				writeFakeTool(t, golPath, tt.script)
			}
			stubGolLookPath(t, golPath)
			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}
			start := time.Now()
			out, err := runGolemClusterStatus(ctx)
			if elapsed := time.Since(start); elapsed >= 3*time.Second {
				t.Fatalf("run took %v, want it cut short", elapsed)
			}
			if (err != nil) != tt.failed {
				t.Fatalf("err = %v, want failure %v", err, tt.failed)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if string(out) != tt.want {
				t.Fatalf("out = %q, want %q", out, tt.want)
			}
		})
	}
}

func TestHandleGolemClustersReducedShape(t *testing.T) {
	cfg := "active-cluster: prod\nclusters:\n  prod:\n    kube-context: prod-ctx\n    master-ip: 10.0.0.1\n    type: vanilla\n    managed-cluster: true\n    registries: [reg.local]\n  alpha:\n    kube-context: alpha-ctx\n"
	writeGolemConfig(t, t.TempDir(), cfg)

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	req := newLocalRequest(http.MethodGet, "/api/golem/clusters", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	clusters := got["clusters"].([]any)
	if len(clusters) != 2 || clusters[0].(map[string]any)["name"] != "alpha" {
		t.Fatalf("clusters not sorted by name: %v", clusters)
	}
	prod := clusters[1].(map[string]any)
	wantKeys := map[string]bool{"name": true, "kubeContext": true, "registries": true}
	for k := range prod {
		if !wantKeys[k] {
			t.Fatalf("unexpected cluster key %q in %v", k, prod)
		}
	}
	if got["status"].(map[string]any)["state"] != string(golemStateUnavailable) {
		t.Fatalf("status = %v, want unavailable", got["status"])
	}
}

func TestHandleGolemClustersStatusAndEmptyRegistries(t *testing.T) {
	writeGolemConfig(t, t.TempDir(), "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	golemStatusRunFn = func(context.Context) ([]byte, error) {
		return []byte(`{"state":"drifted","current_context":"other","expected_context":"ctx-dev","remedy":"gol cluster switch dev"}`), nil
	}

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	rr := serveRecorder(srv, http.MethodGet, "/api/golem/clusters", "")
	requireStatus(t, rr, http.StatusOK)

	var got struct {
		Clusters []map[string]json.RawMessage `json:"clusters"`
		Status   map[string]string            `json:"status"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := map[string]string{
		"state":           "drifted",
		"currentContext":  "other",
		"expectedContext": "ctx-dev",
		"remedy":          "gol cluster switch dev",
	}
	if !maps.Equal(got.Status, want) {
		t.Fatalf("status = %v, want %v", got.Status, want)
	}
	if len(got.Clusters) != 1 || string(got.Clusters[0]["registries"]) != "[]" {
		t.Fatalf("clusters = %s, want registries []", rr.Body.String())
	}
}
