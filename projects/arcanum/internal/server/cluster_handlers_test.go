package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
