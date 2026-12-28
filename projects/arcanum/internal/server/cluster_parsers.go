package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"udit.ca/arcanum/internal/cluster"
)

// --- kubectl JSON output structures ---

type k8sNodeList struct {
	Items []k8sNode `json:"items"`
}

type k8sNode struct {
	Metadata k8sMeta   `json:"metadata"`
	Status   k8sStatus `json:"status"`
}

type k8sMeta struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Labels            map[string]string `json:"labels"`
	CreationTimestamp string            `json:"creationTimestamp"`
}

type k8sStatus struct {
	Conditions        []k8sCondition       `json:"conditions"`
	ContainerStatuses []k8sContainerStatus `json:"containerStatuses"`
	Phase             string               `json:"phase"`
}

type k8sCondition struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

type k8sPodList struct {
	Items []k8sPod `json:"items"`
}

type k8sPod struct {
	Metadata k8sMeta      `json:"metadata"`
	Status   k8sPodStatus `json:"status"`
	Spec     k8sPodSpec   `json:"spec"`
}

type k8sPodStatus struct {
	Phase             string               `json:"phase"`
	Conditions        []k8sCondition       `json:"conditions"`
	ContainerStatuses []k8sContainerStatus `json:"containerStatuses"`
}

type k8sContainerStatus struct {
	Name         string                       `json:"name"`
	RestartCount int                          `json:"restartCount"`
	State        map[string]k8sContainerState `json:"state"`
	Image        string                       `json:"image"`
	Ready        bool                         `json:"ready"`
}

type k8sContainerState struct {
	Reason    string `json:"reason"`
	Message   string `json:"message"`
	StartedAt string `json:"startedAt"`
}

type k8sPodSpec struct {
	NodeName   string         `json:"nodeName"`
	Containers []k8sContainer `json:"containers"`
}

type k8sContainer struct {
	Image string `json:"image"`
}

type k8sEventList struct {
	Items []k8sEvent `json:"items"`
}

type k8sEvent struct {
	Metadata       k8sMeta `json:"metadata"`
	Type           string  `json:"type"`
	Reason         string  `json:"reason"`
	Message        string  `json:"message"`
	Count          int     `json:"count"`
	FirstTimestamp string  `json:"firstTimestamp"`
	LastTimestamp  string  `json:"lastTimestamp"`
	InvolvedObject struct {
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"involvedObject"`
}

// --- Parsers ---

func parseNodeSummary(data []byte) clusterNodeSummary {
	var list k8sNodeList
	if json.Unmarshal(data, &list) != nil {
		return clusterNodeSummary{}
	}
	summary := clusterNodeSummary{Total: len(list.Items)}
	for _, node := range list.Items {
		if isNodeReady(node) {
			summary.Ready++
		}
	}
	return summary
}

func isNodeReady(node k8sNode) bool {
	for _, c := range node.Status.Conditions {
		if c.Type == "Ready" {
			return c.Status == "True"
		}
	}
	return false
}

func parsePodSummary(data []byte) clusterPodSummary {
	var list k8sPodList
	if json.Unmarshal(data, &list) != nil {
		return clusterPodSummary{}
	}
	summary := clusterPodSummary{Total: len(list.Items)}
	for _, pod := range list.Items {
		switch pod.Status.Phase {
		case "Running":
			summary.Running++
		case k8sPhasePending:
			summary.Pending++
		case "Failed":
			summary.Failed++
		case "Succeeded":
			// completed jobs — don't count as running
		case "Unknown":
			summary.Failed++
		}
	}
	return summary
}

func parseProblemPods(data []byte) []problemPod {
	var list k8sPodList
	if json.Unmarshal(data, &list) != nil {
		return nil
	}

	var problems []problemPod
	for _, pod := range list.Items {
		if isPodHealthy(pod) {
			continue
		}
		if problems == nil {
			problems = make([]problemPod, 0, len(list.Items))
		}
		pp := buildProblemPod(pod)
		problems = append(problems, pp)
	}
	return problems
}

func isPodHealthy(pod k8sPod) bool {
	if pod.Status.Phase == "Succeeded" {
		return true
	}
	if pod.Status.Phase != "Running" {
		return false
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if !cs.Ready {
			return false
		}
	}
	return true
}

func buildProblemPod(pod k8sPod) problemPod {
	pp := problemPod{
		Name:      pod.Metadata.Name,
		Namespace: pod.Metadata.Namespace,
		Status:    pod.Status.Phase,
		Node:      pod.Spec.NodeName,
	}

	// Compute age from creation timestamp
	if t, err := time.Parse(time.RFC3339, pod.Metadata.CreationTimestamp); err == nil {
		pp.Age = formatAge(time.Since(t))
	}

	// Get image from spec containers
	if len(pod.Spec.Containers) > 0 {
		pp.Image = pod.Spec.Containers[0].Image
	}

	// Aggregate restarts and find failure reason from container statuses
	for _, cs := range pod.Status.ContainerStatuses {
		pp.Restarts += cs.RestartCount
		if pp.Reason == "" {
			pp.Reason = extractContainerReason(cs)
		}
	}

	if pp.Reason == "" && pod.Status.Phase == k8sPhasePending {
		pp.Reason = extractPendingReason(pod)
	}
	return pp
}

func extractContainerReason(cs k8sContainerStatus) string {
	for _, state := range cs.State {
		if state.Reason != "" {
			return state.Reason
		}
	}
	return ""
}

func extractPendingReason(pod k8sPod) string {
	for _, c := range pod.Status.Conditions {
		if c.Type == "PodScheduled" && c.Status == "False" {
			return "Unschedulable"
		}
	}
	return k8sPhasePending
}

func formatAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func parseNodeConditions(data []byte, err error) map[string]string {
	if err != nil || data == nil {
		return map[string]string{}
	}
	var list k8sNodeList
	if json.Unmarshal(data, &list) != nil {
		return map[string]string{}
	}
	conditions := make(map[string]string, len(list.Items))
	for _, node := range list.Items {
		for _, c := range node.Status.Conditions {
			if c.Type != "Ready" && c.Status == "True" {
				conditions[node.Metadata.Name] = c.Type
				break
			}
		}
	}
	return conditions
}

func parseTopNodes(data []byte, conditions map[string]string) []nodeResources {
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var nodes []nodeResources
	for _, line := range lines {
		if node := parseTopNodeLine(line, conditions); node != nil {
			if nodes == nil {
				nodes = make([]nodeResources, 0, len(lines))
			}
			nodes = append(nodes, *node)
		}
	}
	return nodes
}

func parseTopNodeLine(line string, conditions map[string]string) *nodeResources {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return nil
	}

	node := &nodeResources{
		Name:     fields[0],
		CPUUsage: fields[1],
		CPUPct:   parsePercent(fields[2]),
		MemUsage: fields[3],
		MemPct:   parsePercent(fields[4]),
	}

	if cond, ok := conditions[node.Name]; ok {
		node.Condition = cond
	}
	return node
}

func parsePercent(s string) int {
	s = strings.TrimSuffix(s, "%")
	v, _ := strconv.Atoi(s)
	return v
}

func parseWarningEvents(data []byte) []warningEvent {
	var list k8sEventList
	if json.Unmarshal(data, &list) != nil {
		return nil
	}

	events := make([]warningEvent, 0, len(list.Items))
	for _, e := range list.Items {
		events = append(events, warningEvent{
			Type:      e.Type,
			Reason:    e.Reason,
			Object:    fmt.Sprintf("%s/%s", e.InvolvedObject.Kind, e.InvolvedObject.Name),
			Message:   e.Message,
			Count:     e.Count,
			FirstSeen: e.FirstTimestamp,
			LastSeen:  e.LastTimestamp,
			Namespace: e.InvolvedObject.Namespace,
		})
	}

	// Return last 15 events (newest first — input is sorted by lastTimestamp)
	const maxEvents = 15
	if len(events) > maxEvents {
		events = events[len(events)-maxEvents:]
	}
	// Reverse to newest-first
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	return events
}

func computeDeployDrift(releases []helmRelease, chartIndex map[string]cluster.ChartMapping) []deployDrift {
	var drifts []deployDrift
	for _, rel := range releases {
		chartName := extractChartName(rel.Chart)
		mapping, ok := chartIndex[chartName]
		if !ok || mapping.VersionUnknown {
			continue
		}
		deployedVersion := extractChartVersion(rel.Chart)
		if isPlaceholderVersion(deployedVersion) || isPlaceholderVersion(mapping.ChartVersion) {
			continue
		}
		if mapping.ChartVersion != deployedVersion {
			if drifts == nil {
				drifts = make([]deployDrift, 0, len(releases))
			}
			drifts = append(drifts, deployDrift{
				ChartName:       chartName,
				RepoName:        mapping.RepoName,
				DeployedVersion: deployedVersion,
				RepoVersion:     mapping.ChartVersion,
			})
		}
	}
	return drifts
}

// extractChartName gets the chart name from helm's "chart" field (e.g. "myapp-1.0.0" → "myapp").
func extractChartName(chartField string) string {
	// Helm chart field format: name-version (e.g. "web-gateway-3.2.1")
	// Find last hyphen followed by a version-like token (digit-prefixed or known placeholder).
	for i := len(chartField) - 1; i >= 0; i-- {
		if chartField[i] == '-' {
			suffix := chartField[i+1:]
			if isVersionToken(suffix) {
				return chartField[:i]
			}
		}
	}
	return chartField
}

// extractChartVersion returns the version suffix from helm's "chart" field
// (e.g. "web-gateway-3.2.1" → "3.2.1", "chart-latest" → "latest").
// Returns "" when no recognizable version suffix is found.
func extractChartVersion(chartField string) string {
	for i := len(chartField) - 1; i >= 0; i-- {
		if chartField[i] == '-' {
			suffix := chartField[i+1:]
			if isVersionToken(suffix) {
				return suffix
			}
		}
	}
	return ""
}

// isVersionToken reports whether s looks like a version token: starts with a
// digit, or matches a known placeholder/pre-release label.
func isVersionToken(s string) bool {
	if len(s) == 0 {
		return false
	}
	if s[0] >= '0' && s[0] <= '9' {
		return true
	}
	lower := strings.ToLower(s)
	switch {
	case lower == "latest",
		lower == "dev",
		lower == "snapshot",
		lower == "alpha",
		lower == "beta":
		return true
	}
	if strings.HasPrefix(lower, "rc") {
		return true
	}
	return false
}

// isPlaceholderVersion reports whether v is a non-meaningful version that
// should be excluded from drift comparison.
func isPlaceholderVersion(v string) bool {
	if v == "" || v == "0.0.0" {
		return true
	}
	lower := strings.ToLower(v)
	return lower == "latest" || lower == "dev" || lower == "snapshot"
}
