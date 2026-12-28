package cluster

import (
	"os"
	"path/filepath"
	"testing"
)

func writeChartYAML(t *testing.T, dir, name, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "name: " + name + "\nversion: " + version + "\n"
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanCharts_TopLevelCharts(t *testing.T) {
	repo := t.TempDir()
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "myapp"), "myapp", "1.0.0")
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "sidecar"), "sidecar", "0.2.0")

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}

	if len(mappings) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(mappings))
	}

	index := BuildChartIndex(mappings)
	if m, ok := index["myapp"]; !ok {
		t.Error("expected myapp in index")
	} else if m.ChartVersion != "1.0.0" {
		t.Errorf("myapp version = %q, want 1.0.0", m.ChartVersion)
	}
	if _, ok := index["sidecar"]; !ok {
		t.Error("expected sidecar in index")
	}
}

func TestScanCharts_SubCharts(t *testing.T) {
	repo := t.TempDir()
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "parent"), "parent", "2.0.0")
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "parent", "charts", "child-a"), "child-a", "1.1.0")
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "parent", "charts", "child-b"), "child-b", "1.2.0")

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}

	if len(mappings) != 3 {
		t.Fatalf("expected 3 mappings (parent + 2 children), got %d", len(mappings))
	}

	index := BuildChartIndex(mappings)
	for _, name := range []string{"parent", "child-a", "child-b"} {
		if _, ok := index[name]; !ok {
			t.Errorf("expected %s in index", name)
		}
	}
}

func TestScanCharts_NoChartsDir(t *testing.T) {
	repo := t.TempDir()

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 0 {
		t.Errorf("expected 0 mappings for repo without charts dir, got %d", len(mappings))
	}
}

func TestScanCharts_MultipleRepos(t *testing.T) {
	repo1 := t.TempDir()
	repo2 := t.TempDir()
	writeChartYAML(t, filepath.Join(repo1, "helm-charts", "alpha"), "alpha", "1.0.0")
	writeChartYAML(t, filepath.Join(repo2, "helm-charts", "beta"), "beta", "2.0.0")

	mappings, err := ScanCharts([]string{repo1, repo2}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}

	if len(mappings) != 2 {
		t.Fatalf("expected 2 mappings, got %d", len(mappings))
	}

	index := BuildChartIndex(mappings)
	if m := index["alpha"]; m.RepoPath != repo1 {
		t.Errorf("alpha repoPath = %q, want %q", m.RepoPath, repo1)
	}
	if m := index["beta"]; m.RepoPath != repo2 {
		t.Errorf("beta repoPath = %q, want %q", m.RepoPath, repo2)
	}
}

func TestScanCharts_InvalidYAML(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, "helm-charts", "bad")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("{{not yaml"), 0o644); err != nil {
		t.Fatal(err)
	}

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 0 {
		t.Errorf("expected 0 mappings for invalid YAML, got %d", len(mappings))
	}
}

func TestScanCharts_EmptyName(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, "helm-charts", "noname")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("version: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 0 {
		t.Errorf("expected 0 mappings for chart without name, got %d", len(mappings))
	}
}

func TestBuildChartIndex(t *testing.T) {
	mappings := []ChartMapping{
		{ChartName: "a", ChartVersion: "1.0.0", RepoPath: "/x", RepoName: "x"},
		{ChartName: "b", ChartVersion: "2.0.0", RepoPath: "/y", RepoName: "y"},
	}
	index := BuildChartIndex(mappings)
	if len(index) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(index))
	}
	if index["a"].RepoPath != "/x" {
		t.Errorf("index[a].RepoPath = %q, want /x", index["a"].RepoPath)
	}
}

func TestScanCharts_FilesInChartsDir(t *testing.T) {
	repo := t.TempDir()
	chartsDir := filepath.Join(repo, "helm-charts")
	if err := os.MkdirAll(chartsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A regular file, not a directory — should be skipped
	if err := os.WriteFile(filepath.Join(chartsDir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeChartYAML(t, filepath.Join(chartsDir, "valid"), "valid", "1.0.0")

	mappings, err := ScanCharts([]string{repo}, nil)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 1 {
		t.Fatalf("expected 1 mapping, got %d", len(mappings))
	}
}

func TestScanCharts_VersionResolver(t *testing.T) {
	repo := t.TempDir()
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "myapp"), "myapp", "1.0.0")

	resolver := func(string) (string, error) {
		return "2.5.0-rc1", nil
	}

	mappings, err := ScanCharts([]string{repo}, resolver)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 1 {
		t.Fatalf("expected 1 mapping, got %d", len(mappings))
	}
	if mappings[0].ChartVersion != "2.5.0-rc1" {
		t.Errorf("ChartVersion = %q, want %q", mappings[0].ChartVersion, "2.5.0-rc1")
	}
}

func TestScanCharts_VersionResolverEmpty(t *testing.T) {
	repo := t.TempDir()
	writeChartYAML(t, filepath.Join(repo, "helm-charts", "myapp"), "myapp", "1.0.0")

	// Resolver returns empty — should fall back to Chart.yaml version
	resolver := func(string) (string, error) {
		return "", nil
	}

	mappings, err := ScanCharts([]string{repo}, resolver)
	if err != nil {
		t.Fatalf("ScanCharts: %v", err)
	}
	if len(mappings) != 1 {
		t.Fatalf("expected 1 mapping, got %d", len(mappings))
	}
	if mappings[0].ChartVersion != "1.0.0" {
		t.Errorf("ChartVersion = %q, want %q (Chart.yaml fallback)", mappings[0].ChartVersion, "1.0.0")
	}
}

func TestScanCharts_GolemLayout(t *testing.T) {
	tests := []struct{ name, layout, chartsDir string }{
		{"renamed", "dirs:\n  helm-charts: charts\n", "charts"},
		{"nested", "dirs:\n  helm-charts: ./deploy/charts/\n", "deploy/charts"},
		{"other directories only", "dirs:\n  images: docker\n", "helm-charts"},
		{"malformed", "dirs: [", "helm-charts"},
		{"outside the repo", "dirs:\n  helm-charts: ../elsewhere\n", "helm-charts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			if err := os.WriteFile(filepath.Join(repo, ".golem.yaml"), []byte(tt.layout), 0o644); err != nil {
				t.Fatal(err)
			}
			writeChartYAML(t, filepath.Join(repo, filepath.FromSlash(tt.chartsDir), "app"), "app", "1.0.0")
			writeChartYAML(t, filepath.Join(repo, filepath.FromSlash(tt.chartsDir), "app", "charts", "sub"), "sub", "1.0.0")

			mappings, err := ScanCharts([]string{repo}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(mappings) != 2 {
				t.Errorf("got %d mappings, want the chart and its sub-chart: %+v", len(mappings), mappings)
			}
		})
	}
}
