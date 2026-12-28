package server

import (
	"fmt"
	"testing"
	"time"

	"udit.ca/arcanum/internal/cluster"
)

// ---------------------------------------------------------------------------
// parseNodeSummary
// ---------------------------------------------------------------------------

func TestParseNodeSummary(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		wantTotal int
		wantReady int
	}{
		{
			name: "all ready",
			data: `{"items":[
				{"metadata":{"name":"node-1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}},
				{"metadata":{"name":"node-2"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}
			]}`,
			wantTotal: 2,
			wantReady: 2,
		},
		{
			name: "one not ready",
			data: `{"items":[
				{"metadata":{"name":"node-1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}},
				{"metadata":{"name":"node-2"},"status":{"conditions":[{"type":"Ready","status":"False"}]}}
			]}`,
			wantTotal: 2,
			wantReady: 1,
		},
		{
			name:      "empty",
			data:      `{"items":[]}`,
			wantTotal: 0,
			wantReady: 0,
		},
		{
			name:      "invalid json",
			data:      `{not json}`,
			wantTotal: 0,
			wantReady: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := parseNodeSummary([]byte(tt.data))
			if summary.Total != tt.wantTotal {
				t.Errorf("Total = %d, want %d", summary.Total, tt.wantTotal)
			}
			if summary.Ready != tt.wantReady {
				t.Errorf("Ready = %d, want %d", summary.Ready, tt.wantReady)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parsePodSummary
// ---------------------------------------------------------------------------

func TestParsePodSummary(t *testing.T) {
	tests := []struct {
		name        string
		data        string
		wantRunning int
		wantPending int
		wantFailed  int
		wantTotal   int
	}{
		{
			name: "mixed phases",
			data: `{"items":[
				{"metadata":{"name":"a"},"status":{"phase":"Running"},"spec":{}},
				{"metadata":{"name":"b"},"status":{"phase":"Pending"},"spec":{}},
				{"metadata":{"name":"c"},"status":{"phase":"Failed"},"spec":{}},
				{"metadata":{"name":"d"},"status":{"phase":"Succeeded"},"spec":{}},
				{"metadata":{"name":"e"},"status":{"phase":"Unknown"},"spec":{}}
			]}`,
			wantTotal:   5,
			wantRunning: 1,
			wantPending: 1,
			wantFailed:  2, // Failed + Unknown
		},
		{
			name:      "invalid json",
			data:      `broken`,
			wantTotal: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := parsePodSummary([]byte(tt.data))
			if s.Total != tt.wantTotal {
				t.Errorf("Total = %d, want %d", s.Total, tt.wantTotal)
			}
			if s.Running != tt.wantRunning {
				t.Errorf("Running = %d, want %d", s.Running, tt.wantRunning)
			}
			if s.Pending != tt.wantPending {
				t.Errorf("Pending = %d, want %d", s.Pending, tt.wantPending)
			}
			if s.Failed != tt.wantFailed {
				t.Errorf("Failed = %d, want %d", s.Failed, tt.wantFailed)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parseProblemPods
// ---------------------------------------------------------------------------

func TestParseProblemPods(t *testing.T) {
	data := `{"items":[
		{"metadata":{"name":"healthy","namespace":"default","creationTimestamp":"2026-01-01T00:00:00Z"},
		 "status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0,"state":{},"image":"img:v1"}]},
		 "spec":{"nodeName":"n1","containers":[{"image":"img:v1"}]}},
		{"metadata":{"name":"crashing","namespace":"default","creationTimestamp":"2026-01-01T00:00:00Z"},
		 "status":{"phase":"Running","containerStatuses":[{"ready":false,"restartCount":47,"state":{"waiting":{"reason":"CrashLoopBackOff"}},"image":"img:v2"}]},
		 "spec":{"nodeName":"n1","containers":[{"image":"img:v2"}]}},
		{"metadata":{"name":"pending","namespace":"kube-system","creationTimestamp":"2026-01-01T00:00:00Z"},
		 "status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False"}]},
		 "spec":{"containers":[{"image":"img:v3"}]}},
		{"metadata":{"name":"done","namespace":"default","creationTimestamp":"2026-01-01T00:00:00Z"},
		 "status":{"phase":"Succeeded"},
		 "spec":{"containers":[]}}
	]}`

	pods := parseProblemPods([]byte(data))
	if len(pods) != 2 {
		t.Fatalf("expected 2 problem pods, got %d", len(pods))
	}

	if pods[0].Name != "crashing" {
		t.Errorf("first pod = %q, want crashing", pods[0].Name)
	}
	if pods[0].Restarts != 47 {
		t.Errorf("restarts = %d, want 47", pods[0].Restarts)
	}
	if pods[0].Reason != "CrashLoopBackOff" {
		t.Errorf("reason = %q, want CrashLoopBackOff", pods[0].Reason)
	}
	if pods[1].Reason != "Unschedulable" {
		t.Errorf("pending reason = %q, want Unschedulable", pods[1].Reason)
	}
}

func TestParseProblemPods_InvalidJSON(t *testing.T) {
	pods := parseProblemPods([]byte(`not json`))
	if pods != nil {
		t.Errorf("expected nil for invalid JSON, got %v", pods)
	}
}

// ---------------------------------------------------------------------------
// parseTopNodes
// ---------------------------------------------------------------------------

func TestParseTopNodes(t *testing.T) {
	data := "node-1   250m   12%   1024Mi   50%\nnode-2   500m   25%   2048Mi   75%\n"
	conditions := map[string]string{"node-2": "MemoryPressure"}

	nodes := parseTopNodes([]byte(data), conditions)
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}

	if nodes[0].Name != "node-1" {
		t.Errorf("node[0].Name = %q", nodes[0].Name)
	}
	if nodes[0].CPUPct != 12 {
		t.Errorf("node[0].CPUPct = %d, want 12", nodes[0].CPUPct)
	}
	if nodes[0].MemPct != 50 {
		t.Errorf("node[0].MemPct = %d, want 50", nodes[0].MemPct)
	}

	if nodes[1].Condition != "MemoryPressure" {
		t.Errorf("node[1].Condition = %q, want MemoryPressure", nodes[1].Condition)
	}
}

func TestParseTopNodes_ShortLine(t *testing.T) {
	data := "node-1   250m\n"
	nodes := parseTopNodes([]byte(data), nil)
	if len(nodes) != 0 {
		t.Errorf("expected 0 nodes for short line, got %d", len(nodes))
	}
}

// ---------------------------------------------------------------------------
// parseWarningEvents
// ---------------------------------------------------------------------------

func TestParseWarningEvents(t *testing.T) {
	data := `{"items":[
		{"metadata":{"name":"e1"},"type":"Warning","reason":"OOMKilled","message":"mem","count":1,
		 "firstTimestamp":"2026-01-01T00:00:00Z","lastTimestamp":"2026-01-01T00:01:00Z",
		 "involvedObject":{"kind":"Pod","name":"app-1","namespace":"default"}}
	]}`

	events := parseWarningEvents([]byte(data))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Reason != "OOMKilled" {
		t.Errorf("reason = %q", events[0].Reason)
	}
	if events[0].Object != "Pod/app-1" {
		t.Errorf("object = %q, want Pod/app-1", events[0].Object)
	}
}

func TestParseWarningEvents_LimitTo15(t *testing.T) {
	items := ""
	for i := 0; i < 20; i++ {
		if i > 0 {
			items += ","
		}
		items += `{"metadata":{"name":"e` + time.Now().String() + `"},"type":"Warning","reason":"Test","message":"m","count":1,"firstTimestamp":"2026-01-01T00:00:00Z","lastTimestamp":"2026-01-01T00:00:00Z","involvedObject":{"kind":"Pod","name":"p","namespace":"default"}}`
	}
	data := `{"items":[` + items + `]}`

	events := parseWarningEvents([]byte(data))
	if len(events) != 15 {
		t.Errorf("expected max 15 events, got %d", len(events))
	}
}

func TestParseWarningEvents_InvalidJSON(t *testing.T) {
	events := parseWarningEvents([]byte(`broken`))
	if events != nil {
		t.Errorf("expected nil for invalid JSON")
	}
}

// ---------------------------------------------------------------------------
// extractChartName
// ---------------------------------------------------------------------------

func TestExtractChartName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"myapp-1.0.0", "myapp"},
		{"web-gateway-3.2.1", "web-gateway"},
		{"chart-with-dashes-0.1.0", "chart-with-dashes"},
		{"no-version", "no-version"},
		{"simple-1", "simple"},
		{"", ""},
		{"web-gateway-latest", "web-gateway"},
		{"myapp-dev", "myapp"},
		{"chart-SNAPSHOT", "chart"},
		{"mychart-0.0.0", "mychart"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := extractChartName(tt.input)
			if got != tt.want {
				t.Errorf("extractChartName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// extractChartVersion
// ---------------------------------------------------------------------------

func TestExtractChartVersion(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"myapp-1.0.0", "1.0.0"},
		{"web-gateway-3.2.1", "3.2.1"},
		{"chart-latest", "latest"},
		{"chart-dev", "dev"},
		{"no-version", ""},
		{"", ""},
		{"simple-1", "1"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := extractChartVersion(tt.input)
			if got != tt.want {
				t.Errorf("extractChartVersion(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// isPlaceholderVersion
// ---------------------------------------------------------------------------

func TestIsPlaceholderVersion(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"latest", true},
		{"dev", true},
		{"SNAPSHOT", true},
		{"0.0.0", true},
		{"", true},
		{"3.2.1", false},
		{"1.0.0", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := isPlaceholderVersion(tt.input)
			if got != tt.want {
				t.Errorf("isPlaceholderVersion(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// computeDeployDrift
// ---------------------------------------------------------------------------

func TestComputeDeployDrift(t *testing.T) {
	releases := []helmRelease{
		{Name: "myapp", Chart: "myapp-1.0.0", AppVersion: "1.0.0"},
		{Name: "backend", Chart: "backend-2.0.0", AppVersion: "latest"},
		{Name: "external", Chart: "external-1.0.0", AppVersion: "1.0.0"},
	}

	chartIndex := map[string]cluster.ChartMapping{
		"myapp":   {ChartName: "myapp", ChartVersion: "1.0.0", RepoName: "myapp-repo"},
		"backend": {ChartName: "backend", ChartVersion: "3.0.0", RepoName: "backend-repo"},
	}

	drifts := computeDeployDrift(releases, chartIndex)
	if len(drifts) != 1 {
		t.Fatalf("expected 1 drift, got %d", len(drifts))
	}
	if drifts[0].ChartName != "backend" {
		t.Errorf("drift chart = %q, want backend", drifts[0].ChartName)
	}
	if drifts[0].DeployedVersion != "2.0.0" {
		t.Errorf("deployed = %q, want 2.0.0", drifts[0].DeployedVersion)
	}
	if drifts[0].RepoVersion != "3.0.0" {
		t.Errorf("repo = %q, want 3.0.0", drifts[0].RepoVersion)
	}
}

func TestComputeDeployDrift_NoMatches(t *testing.T) {
	releases := []helmRelease{{Name: "x", Chart: "x-1.0.0", AppVersion: "1.0.0"}}
	drifts := computeDeployDrift(releases, map[string]cluster.ChartMapping{})
	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts, got %d", len(drifts))
	}
}

func TestComputeDeployDrift_PlaceholderSkipped(t *testing.T) {
	releases := []helmRelease{
		{Name: "app", Chart: "app-latest", AppVersion: "latest"},
		{Name: "svc", Chart: "svc-dev", AppVersion: "dev"},
		{Name: "lib", Chart: "lib-1.0.0", AppVersion: "1.0.0"},
	}
	chartIndex := map[string]cluster.ChartMapping{
		"app": {ChartName: "app", ChartVersion: "2.0.0", RepoName: "app-repo"},
		"svc": {ChartName: "svc", ChartVersion: "1.5.0", RepoName: "svc-repo"},
		"lib": {ChartName: "lib", ChartVersion: "0.0.0", RepoName: "lib-repo"},
	}
	drifts := computeDeployDrift(releases, chartIndex)
	if len(drifts) != 0 {
		t.Errorf("expected 0 drifts when versions are placeholders, got %d", len(drifts))
	}
}

// ---------------------------------------------------------------------------
// formatAge
// ---------------------------------------------------------------------------

func TestFormatAge(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "30s"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{48 * time.Hour, "2d"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatAge(tt.d)
			if got != tt.want {
				t.Errorf("formatAge(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parsePercent
// ---------------------------------------------------------------------------

func TestParsePercent(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"50%", 50},
		{"12", 12},
		{"0%", 0},
		{"abc", 0},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parsePercent(tt.input)
			if got != tt.want {
				t.Errorf("parsePercent(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// isNodeReady
// ---------------------------------------------------------------------------

func TestIsNodeReady(t *testing.T) {
	tests := []struct {
		name string
		node k8sNode
		want bool
	}{
		{
			name: "ready",
			node: k8sNode{Status: k8sStatus{Conditions: []k8sCondition{{Type: "Ready", Status: "True"}}}},
			want: true,
		},
		{
			name: "not ready",
			node: k8sNode{Status: k8sStatus{Conditions: []k8sCondition{{Type: "Ready", Status: "False"}}}},
			want: false,
		},
		{
			name: "no conditions",
			node: k8sNode{},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isNodeReady(tt.node)
			if got != tt.want {
				t.Errorf("isNodeReady() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// parseNodeConditions
// ---------------------------------------------------------------------------

func TestParseNodeConditions(t *testing.T) {
	data := `{"items":[
		{"metadata":{"name":"n1"},"status":{"conditions":[
			{"type":"Ready","status":"True"},
			{"type":"MemoryPressure","status":"True"}
		]}},
		{"metadata":{"name":"n2"},"status":{"conditions":[
			{"type":"Ready","status":"True"}
		]}}
	]}`

	conditions := parseNodeConditions([]byte(data), nil)
	if conditions["n1"] != "MemoryPressure" {
		t.Errorf("n1 condition = %q, want MemoryPressure", conditions["n1"])
	}
	if _, ok := conditions["n2"]; ok {
		t.Error("n2 should not have a condition")
	}
}

func TestParseNodeConditions_WithError(t *testing.T) {
	conditions := parseNodeConditions(nil, nil)
	if len(conditions) != 0 {
		t.Errorf("expected empty map, got %v", conditions)
	}
}

// ---------------------------------------------------------------------------
// toolAvailable
// ---------------------------------------------------------------------------

func TestToolAvailable(t *testing.T) {
	original := lookPathFn
	defer func() { lookPathFn = original }()

	lookPathFn = func(name, _ string) (string, error) {
		if name == cmdKubectl {
			return "/usr/local/bin/kubectl", nil
		}
		return "", fmt.Errorf("not found")
	}

	if !toolAvailable(cmdKubectl) {
		t.Error("expected kubectl to be available")
	}
	if toolAvailable("helm") {
		t.Error("expected helm to not be available")
	}
}

func TestClusterParserRemainingBranches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		fn   func() bool
	}{
		{name: "empty container reason", fn: func() bool { return extractContainerReason(k8sContainerStatus{}) == "" }},
		{name: "pending fallback", fn: func() bool { return extractPendingReason(k8sPod{}) == k8sPhasePending }},
		{name: "version empty", fn: func() bool { return !isVersionToken("") }},
		{name: "version rc", fn: func() bool { return isVersionToken("rc1") }},
		{name: "version false", fn: func() bool { return !isVersionToken("stable") }},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !tt.fn() {
				t.Fatal("predicate returned false")
			}
		})
	}
}

func TestComputeDeployDriftIgnoresMissingAndPlaceholder(t *testing.T) {
	t.Parallel()
	drifts := computeDeployDrift([]helmRelease{{Chart: "missing-1.0.0"}, {Chart: "app-latest"}, {Chart: "app-1.0.0"}}, map[string]cluster.ChartMapping{
		"app": {ChartName: "app", RepoName: "repo", ChartVersion: "0.0.0"},
	})
	if len(drifts) != 0 {
		t.Fatalf("drifts = %d, want 0", len(drifts))
	}
}
