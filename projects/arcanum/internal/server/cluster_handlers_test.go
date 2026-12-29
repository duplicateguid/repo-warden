package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func TestHandleClusterHealth_NoKubectl(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}

	var result clusterHealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Available {
		t.Error("expected available=false when kubectl not found")
	}
	if result.Error == "" {
		t.Error("expected non-empty error message")
	}
}

func TestHandleClusterCharts(t *testing.T) {
	repo := t.TempDir()
	chartDir := filepath.Join(repo, "helm-charts", "myapp")
	if err := os.MkdirAll(chartDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chartDir, "Chart.yaml"), []byte("name: myapp\nversion: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		ServerPort: 8420,
		Repos:      []config.RepoEntry{{Path: repo}},
	}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/charts")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}

	var result struct {
		Charts []struct {
			ChartName string `json:"chartName"`
		} `json:"charts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Charts) != 1 {
		t.Fatalf("expected 1 chart, got %d", len(result.Charts))
	}
	if result.Charts[0].ChartName != "myapp" {
		t.Errorf("chart name = %q, want myapp", result.Charts[0].ChartName)
	}
}

func TestHandleClusterHelmReleases_NoHelm(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/helm/releases")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if result["available"] != false {
		t.Error("expected available=false when helm not found")
	}
}

func TestHandleClusterPodProblems_NoKubectl(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/pods/problems")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if result["available"] != false {
		t.Error("expected available=false")
	}
}

func TestHandleClusterNodeResources_NoKubectl(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/nodes/resources")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestHandleClusterEvents_NoKubectl(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestHandleClusterDeployDrift_NoHelm(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		fetch:       func(string) error { return nil },
		pull:        func(string) error { return nil },
	}, &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/cluster/deploys/drift")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
}

func TestClusterHandlersActiveContextErrors(t *testing.T) {
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) { return "/bin/" + name, nil }
	t.Setenv("HOME", t.TempDir())
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name  string
		path  string
		wants []int
	}{
		{name: "health reports unavailable", path: "/api/cluster/health", wants: []int{http.StatusOK}},
		{name: "pods active context error", path: "/api/cluster/pods/problems", wants: []int{http.StatusInternalServerError}},
		{name: "nodes active context or top error", path: "/api/cluster/nodes/resources", wants: []int{http.StatusOK, http.StatusInternalServerError}},
		{name: "events active context error", path: "/api/cluster/events", wants: []int{http.StatusInternalServerError}},
		{name: "helm active context error", path: "/api/cluster/helm/releases", wants: []int{http.StatusInternalServerError}},
		{name: "drift active context error", path: "/api/cluster/deploys/drift", wants: []int{http.StatusInternalServerError}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatusOneOf(t, serveRecorder(srv, http.MethodGet, tt.path, ""), tt.wants...)
		})
	}
}

func TestClusterHandlersWithFakeTools(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTool(t, filepath.Join(binDir, "kubectl"), `#!/bin/sh
case "$*" in
  *"get nodes -o json"*) echo '{"items":[{"metadata":{"name":"n1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}' ;;
  *"get pods -A -o json"*) echo '{"items":[{"metadata":{"name":"p1","namespace":"ns","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0,"image":"img"}]},"spec":{"nodeName":"n1","containers":[{"image":"img"}]}}]}' ;;
  *"top nodes"*) echo 'n1 10m 10% 100Mi 20%' ;;
  *"get events"*) echo '{"items":[]}' ;;
  *) echo '{}' ;;
esac
`)
	writeFakeTool(t, filepath.Join(binDir, "helm"), `#!/bin/sh
echo '[{"name":"rel","namespace":"ns","revision":"1","updated":"now","status":"deployed","chart":"app-1.0.0","app_version":"1"}]'
`)
	home := t.TempDir()
	writeGolemConfig(t, home, "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, expandedPath string) (string, error) {
		return exec.LookPath(name)
	}

	repo := t.TempDir()
	chartDir := filepath.Join(repo, "helm-charts", "app")
	if testErr := os.MkdirAll(chartDir, 0o755); testErr != nil {
		t.Fatalf("mkdir chart: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(chartDir, "Chart.yaml"), []byte("name: app\nversion: 2.0.0\n"), 0o644); testErr != nil {
		t.Fatalf("write chart: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
	}{
		{name: "health success", path: "/api/cluster/health"},
		{name: "pod problems success", path: "/api/cluster/pods/problems"},
		{name: "node resources success", path: "/api/cluster/nodes/resources"},
		{name: "events success", path: "/api/cluster/events"},
		{name: "helm releases success", path: "/api/cluster/helm/releases"},
		{name: "deploy drift success", path: "/api/cluster/deploys/drift"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), http.StatusOK)
		})
	}
}

// The dashboard's types have no null for a list, so an empty cluster is sent as
// empty lists, as is one whose kubectl output cannot be read.
func TestClusterHandlersSendEmptyLists(t *testing.T) {
	tests := []struct{ name, kubectlOutput string }{
		{name: "empty cluster", kubectlOutput: "{}"},
		{name: "kubectl output that is not JSON", kubectlOutput: "not-json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newEmptyClusterServer(t, tt.kubectlOutput)
			for _, path := range []string{
				"/api/cluster/pods/problems",
				"/api/cluster/nodes/resources",
				"/api/cluster/events",
				"/api/cluster/charts",
				"/api/cluster/helm/releases",
				"/api/cluster/deploys/drift",
			} {
				t.Run(path, func(t *testing.T) { requireEmptyList(t, srv, path) })
			}
		})
	}
}

func requireEmptyList(t *testing.T, srv *Server, path string) {
	t.Helper()
	w := serveRecorder(srv, http.MethodGet, path, "")
	requireStatus(t, w, http.StatusOK)
	if body := w.Body.String(); strings.Contains(body, "null") || !strings.Contains(body, "[]") {
		t.Errorf("body = %s, want an empty list", body)
	}
}

// newEmptyClusterServer is a server whose kubectl prints kubectlOutput and whose
// helm knows of no release.
func newEmptyClusterServer(t *testing.T, kubectlOutput string) *Server {
	t.Helper()
	binDir := t.TempDir()
	writeFakeTool(t, filepath.Join(binDir, "kubectl"), "#!/bin/sh\necho '"+kubectlOutput+"'\n")
	writeFakeTool(t, filepath.Join(binDir, "helm"), "#!/bin/sh\necho 'null'\n")
	home := t.TempDir()
	writeGolemConfig(t, home, "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) { return exec.LookPath(name) }

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	return srv
}

func TestClusterHelmInvalidJSONBranches(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTool(t, filepath.Join(binDir, "helm"), `#!/bin/sh
echo 'not-json'
`)
	home := t.TempDir()
	writeGolemConfig(t, home, "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, expandedPath string) (string, error) {
		return exec.LookPath(name)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
	}{
		{name: "helm releases invalid json", path: "/api/cluster/helm/releases"},
		{name: "deploy drift invalid json", path: "/api/cluster/deploys/drift"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), http.StatusInternalServerError)
		})
	}
}
