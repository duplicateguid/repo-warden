package cluster

import (
	"context"
	"path/filepath"
	"testing"
)

// A version that could not be asked for does not fail the scan of the other
// repositories, and the charts say that theirs is a stand-in.
func TestScanChartsMarksAnUnknownVersion(t *testing.T) {
	const slow, quick = "slow", "quick"
	root := t.TempDir()
	repos := []string{filepath.Join(root, slow), filepath.Join(root, quick)}
	for _, repo := range repos {
		name := filepath.Base(repo)
		writeChartYAML(t, filepath.Join(repo, "helm-charts", name), name, "1.0.0")
		writeChartYAML(t, filepath.Join(repo, "helm-charts", name, "charts", name+"-sub"), name+"-sub", "1.0.0")
	}

	mappings, err := ScanCharts(repos, func(repoPath string) (string, error) {
		if filepath.Base(repoPath) == slow {
			return "", context.DeadlineExceeded
		}
		return "2.0.0", nil
	})
	if err != nil || len(mappings) != 4 {
		t.Fatalf("ScanCharts() = %+v, %v, want 4 charts", mappings, err)
	}
	for _, m := range mappings {
		wantVersion := "2.0.0"
		if m.RepoName == slow {
			wantVersion = "1.0.0"
		}
		if m.ChartVersion != wantVersion || m.VersionUnknown != (m.RepoName == slow) {
			t.Errorf("chart = %+v", m)
		}
	}
}
