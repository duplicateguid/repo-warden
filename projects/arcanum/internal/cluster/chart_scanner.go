package cluster

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ChartInfo holds metadata parsed from a Chart.yaml file.
type ChartInfo struct {
	Name    string `yaml:"name" json:"name"`
	Version string `yaml:"version" json:"version"`
}

// ChartMapping maps a chart name to its source repository path.
type ChartMapping struct {
	ChartName    string `json:"chartName"`
	ChartVersion string `json:"chartVersion"`
	RepoPath     string `json:"repoPath"`
	RepoName     string `json:"repoName"`
	// VersionUnknown says that the repository's version could not be asked for,
	// so ChartVersion, from Chart.yaml, may not be the one it would deploy.
	VersionUnknown bool `json:"-"`
}

// VersionResolver returns a version string for the repo at the given path.
// If nil or if it returns "", the Chart.yaml version is used as fallback. An
// error means that it was stopped before it knew.
type VersionResolver func(repoPath string) (string, error)

// ScanCharts scans the given repo paths for Helm charts and builds a
// chart-name → repo mapping. It walks up to two levels deep:
//
//	helm-charts/*/Chart.yaml          (top-level charts)
//	helm-charts/*/charts/*/Chart.yaml (sub-charts inside parent charts)
//
// A repo that renames helm-charts in its .golem.yaml is scanned there instead.
//
// If resolver is non-nil, it is called once per repo to obtain the version
// string (e.g. from `gol repo-version`). A nil resolver or empty return
// falls back to the version in Chart.yaml. So does an error, which does not fail
// the scan: the charts are marked with VersionUnknown.
func ScanCharts(repoPaths []string, resolver VersionResolver) ([]ChartMapping, error) {
	var mappings []ChartMapping
	for _, repoPath := range repoPaths {
		found, err := scanRepoCharts(repoPath, resolver)
		if err != nil {
			return nil, fmt.Errorf("scanning %s: %w", repoPath, err)
		}
		mappings = append(mappings, found...)
	}
	return mappings, nil
}

// defaultChartsDir holds the charts of a repo that does not rename it.
const defaultChartsDir = "helm-charts"

// repoChartsDir returns the directory, relative to the repo, that holds its
// charts: dirs.helm-charts of its .golem.yaml, else defaultChartsDir. gol itself
// rejects a file it cannot use, so here one only falls back to the default
// rather than failing the scan of every other repo.
func repoChartsDir(repoPath string) string {
	data, err := os.ReadFile(filepath.Join(repoPath, ".golem.yaml"))
	if err != nil {
		return defaultChartsDir
	}
	var layout struct {
		Dirs struct {
			HelmCharts string `yaml:"helm-charts"`
		} `yaml:"dirs"`
	}
	if yaml.Unmarshal(data, &layout) != nil {
		return defaultChartsDir
	}
	dir := filepath.FromSlash(layout.Dirs.HelmCharts)
	if dir == "" || !filepath.IsLocal(dir) {
		return defaultChartsDir
	}
	return dir
}

func scanRepoCharts(repoPath string, resolver VersionResolver) ([]ChartMapping, error) {
	chartsDir := filepath.Join(repoPath, repoChartsDir(repoPath))
	_, err := os.Stat(chartsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}

	repoName := filepath.Base(repoPath)

	// Resolve version once per repo
	var repoVersion string
	var versionErr error
	if resolver != nil {
		repoVersion, versionErr = resolver(repoPath)
	}

	var mappings []ChartMapping

	entries, err := os.ReadDir(chartsDir)
	if err != nil {
		return nil, fmt.Errorf("reading charts dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		topDir := filepath.Join(chartsDir, entry.Name())

		// Top-level chart
		if m := parseChartYAML(topDir, repoPath, repoName, repoVersion); m != nil {
			mappings = append(mappings, *m)
		}

		// Sub-charts
		subMappings, err := scanSubCharts(topDir, repoPath, repoName, repoVersion)
		if err != nil {
			return nil, err
		}
		mappings = append(mappings, subMappings...)
	}

	for i := range mappings {
		mappings[i].VersionUnknown = versionErr != nil
	}
	return mappings, nil
}

func scanSubCharts(parentChartDir, repoPath, repoName, repoVersion string) ([]ChartMapping, error) {
	subChartsDir := filepath.Join(parentChartDir, "charts")
	_, err := os.Stat(subChartsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}

	entries, err := os.ReadDir(subChartsDir)
	if err != nil {
		return nil, fmt.Errorf("reading sub-charts dir: %w", err)
	}

	var mappings []ChartMapping
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subDir := filepath.Join(subChartsDir, entry.Name())
		if m := parseChartYAML(subDir, repoPath, repoName, repoVersion); m != nil {
			mappings = append(mappings, *m)
		}
	}
	return mappings, nil
}

func parseChartYAML(chartDir, repoPath, repoName, repoVersion string) *ChartMapping {
	chartFile := filepath.Join(chartDir, "Chart.yaml")
	data, err := os.ReadFile(chartFile)
	if err != nil {
		return nil
	}

	var info ChartInfo
	if yaml.Unmarshal(data, &info) != nil || info.Name == "" {
		return nil
	}

	version := repoVersion
	if version == "" {
		version = info.Version
	}

	return &ChartMapping{
		ChartName:    info.Name,
		ChartVersion: version,
		RepoPath:     repoPath,
		RepoName:     repoName,
	}
}

// BuildChartIndex creates a lookup from chart name to chart mapping.
func BuildChartIndex(mappings []ChartMapping) map[string]ChartMapping {
	index := make(map[string]ChartMapping, len(mappings))
	for _, m := range mappings {
		index[m.ChartName] = m
	}
	return index
}
