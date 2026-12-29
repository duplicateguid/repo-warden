// Package cluster finds the Helm charts in repositories and maps each chart to
// the repository it comes from.
// It only reads files: it does not talk to a cluster, and callers supply the
// version of a repository through a VersionResolver.
// Entry points: ScanCharts, BuildChartIndex.
package cluster
