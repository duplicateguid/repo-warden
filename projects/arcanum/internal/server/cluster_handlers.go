package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/cluster"
	"udit.ca/arcanum/internal/shellenv"
)

// --- Types ---

// clusterHealthResponse is the JSON payload for GET /api/cluster/health.
type clusterHealthResponse struct {
	Available bool               `json:"available"`
	Error     string             `json:"error,omitempty"`
	Nodes     clusterNodeSummary `json:"nodes"`
	Pods      clusterPodSummary  `json:"pods"`
}

type clusterNodeSummary struct {
	Total int `json:"total"`
	Ready int `json:"ready"`
}

type clusterPodSummary struct {
	Running int `json:"running"`
	Pending int `json:"pending"`
	Failed  int `json:"failed"`
	Total   int `json:"total"`
}

// problemPod represents a non-healthy pod.
type problemPod struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	Restarts  int    `json:"restarts"`
	Image     string `json:"image"`
	Node      string `json:"node"`
	Age       string `json:"age"`
}

// problemPodsResponse is the JSON payload for GET /api/cluster/pods/problems.
type problemPodsResponse struct {
	Available bool         `json:"available"`
	Error     string       `json:"error,omitempty"`
	Pods      []problemPod `json:"pods"`
}

// nodeResources represents resource usage for one node.
type nodeResources struct {
	Name      string `json:"name"`
	CPUUsage  string `json:"cpuUsage"`
	CPUTotal  string `json:"cpuTotal"`
	CPUPct    int    `json:"cpuPct"`
	MemUsage  string `json:"memUsage"`
	MemTotal  string `json:"memTotal"`
	MemPct    int    `json:"memPct"`
	Condition string `json:"condition"`
}

// nodeResourcesResponse is the JSON payload for GET /api/cluster/nodes/resources.
type nodeResourcesResponse struct {
	Available bool            `json:"available"`
	Error     string          `json:"error,omitempty"`
	Nodes     []nodeResources `json:"nodes"`
}

// warningEvent represents a Kubernetes warning event.
type warningEvent struct {
	Type      string `json:"type"`
	Reason    string `json:"reason"`
	Object    string `json:"object"`
	Message   string `json:"message"`
	Count     int    `json:"count"`
	FirstSeen string `json:"firstSeen"`
	LastSeen  string `json:"lastSeen"`
	Namespace string `json:"namespace"`
}

// clusterEventsResponse is the JSON payload for GET /api/cluster/events.
type clusterEventsResponse struct {
	Available bool           `json:"available"`
	Error     string         `json:"error,omitempty"`
	Events    []warningEvent `json:"events"`
}

// helmRelease represents a Helm release from `helm list`.
type helmRelease struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Revision   string `json:"revision"`
	Updated    string `json:"updated"`
	Status     string `json:"status"`
	Chart      string `json:"chart"`
	AppVersion string `json:"app_version"`
}

// helmReleasesResponse is the JSON payload for GET /api/cluster/helm/releases.
type helmReleasesResponse struct {
	Available bool          `json:"available"`
	Error     string        `json:"error,omitempty"`
	Releases  []helmRelease `json:"releases"`
}

// deployDrift represents a version mismatch between a chart and its repo.
type deployDrift struct {
	ChartName       string `json:"chartName"`
	RepoName        string `json:"repoName"`
	DeployedVersion string `json:"deployedVersion"`
	RepoVersion     string `json:"repoVersion"`
}

// deployDriftResponse is the JSON payload for GET /api/cluster/deploys/drift.
type deployDriftResponse struct {
	Available bool          `json:"available"`
	Error     string        `json:"error,omitempty"`
	Drifts    []deployDrift `json:"drifts"`
}

// clusterChartsResponse is the JSON payload for GET /api/cluster/charts.
type clusterChartsResponse struct {
	Charts []cluster.ChartMapping `json:"charts"`
}

// --- Helpers ---

// activeKubeContext reads the kube-context from golem config for kubectl/helm calls.
func (s *Server) activeKubeContext() (string, error) {
	cfg, err := parseGolemConfig()
	if err != nil {
		return "", err
	}
	active, ok := cfg.Clusters[cfg.ActiveCluster]
	if !ok {
		return "", fmt.Errorf("active cluster %q not found in golem config", cfg.ActiveCluster)
	}
	return active.KubeContext, nil
}

// Time limits of the cluster endpoints. They are variables only for tests.
var (
	// clusterTimeout is what all kubectl or helm calls of one request have
	// together. Without it, a cluster that cannot be reached holds the request
	// for as long as they go on trying.
	clusterTimeout = 30 * time.Second
	// repoVersionTimeout bounds one gol repo-version, which only reads files,
	// and chartVersionsTimeout all of them for one request.
	repoVersionTimeout   = 10 * time.Second
	chartVersionsTimeout = time.Minute
)

// clusterContext is what the kubectl and helm calls of a request run under. It
// also ends with the request, since they only read.
func clusterContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), clusterTimeout)
}

// runKubectl executes a kubectl command and returns its stdout.
func runKubectl(ctx context.Context, kubeCtx string, args ...string) ([]byte, error) {
	return runClusterTool(ctx, cmdKubectl, append([]string{"--context", kubeCtx}, args...)...)
}

// runHelm executes a helm command and returns its stdout.
func runHelm(ctx context.Context, kubeCtx string, args ...string) ([]byte, error) {
	return runClusterTool(ctx, cmdHelm, append([]string{"--kube-context", kubeCtx}, args...)...)
}

// runClusterTool runs kubectl or helm under a clusterContext, together with the
// credential plugin that the kube config may name. When the time ran out, the
// error says so in words for the user.
func runClusterTool(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := boundedexec.Command(ctx, name, args...).KillGroup()
	cmd.Env = shellenv.CommandEnv(shellenv.ExpandedPath())
	out, err := cmd.Output()
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("no answer from the cluster within %s: %w", clusterTimeout, err)
	}
	return out, err
}

// toolAvailable checks whether a CLI tool can be found on the expanded PATH.
func toolAvailable(name string) bool {
	_, err := lookPathFn(name, shellenv.ExpandedPath())
	return err == nil
}

// --- Handlers ---

func (s *Server) handleClusterHealth(w http.ResponseWriter, r *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, clusterHealthResponse{
			Available: false,
			Error:     errKubectlNotFound,
		})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusOK, clusterHealthResponse{
			Available: false,
			Error:     err.Error(),
		})
		return
	}

	ctx, cancel := clusterContext(r)
	defer cancel()
	resp, err := clusterHealth(ctx, kubeCtx)
	if err != nil {
		resp = clusterHealthResponse{Available: false, Error: err.Error()}
	}
	writeJSON(w, http.StatusOK, resp)
}

// clusterHealth counts the cluster's nodes and pods. A count that kubectl fails
// to read is zero, but one that it was stopped at is an error: a cluster that
// does not answer would otherwise look like one with nothing wrong.
func clusterHealth(ctx context.Context, kubeCtx string) (clusterHealthResponse, error) {
	resp := clusterHealthResponse{Available: true}

	nodeData, err := runKubectl(ctx, kubeCtx, "get", jsonKeyNodes, "-o", "json")
	if boundedexec.Interrupted(err) {
		return clusterHealthResponse{}, err
	}
	if err == nil {
		resp.Nodes = parseNodeSummary(nodeData)
	}

	podData, err := runKubectl(ctx, kubeCtx, "get", "pods", "-A", "-o", "json")
	if boundedexec.Interrupted(err) {
		return clusterHealthResponse{}, err
	}
	if err == nil {
		resp.Pods = parsePodSummary(podData)
	}
	return resp, nil
}

func (s *Server) handleClusterPodProblems(w http.ResponseWriter, r *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, problemPodsResponse{Error: errKubectlNotFound, Pods: []problemPod{}})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	ctx, cancel := clusterContext(r)
	defer cancel()
	data, err := runKubectl(ctx, kubeCtx, "get", "pods", "-A", "-o", "json")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("kubectl get pods failed: "+err.Error()))
		return
	}

	pods := parseProblemPods(data)
	writeJSON(w, http.StatusOK, problemPodsResponse{Available: true, Pods: orEmpty(pods)})
}

func (s *Server) handleClusterNodeResources(w http.ResponseWriter, r *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, nodeResourcesResponse{Error: errKubectlNotFound, Nodes: []nodeResources{}})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	ctx, cancel := clusterContext(r)
	defer cancel()
	// Get resource usage from kubectl top nodes
	topData, err := runKubectl(ctx, kubeCtx, "top", jsonKeyNodes, "--no-headers")
	if err != nil {
		writeJSON(w, http.StatusOK, nodeResourcesResponse{Available: true, Error: topNodesFailure(err), Nodes: []nodeResources{}})
		return
	}

	// Get node conditions
	nodeData, err := runKubectl(ctx, kubeCtx, "get", jsonKeyNodes, "-o", "json")
	conditions := parseNodeConditions(nodeData, err)

	nodes := parseTopNodes(topData, conditions)
	writeJSON(w, http.StatusOK, nodeResourcesResponse{Available: true, Nodes: orEmpty(nodes)})
}

// topNodesFailure says why there is no resource use. Metrics-server is the usual
// cause, but not when kubectl got no answer.
func topNodesFailure(err error) string {
	if boundedexec.Interrupted(err) {
		return "kubectl top nodes failed: " + err.Error()
	}
	return "kubectl top nodes failed (metrics-server may not be installed)"
}

func (s *Server) handleClusterEvents(w http.ResponseWriter, r *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, clusterEventsResponse{Error: errKubectlNotFound, Events: []warningEvent{}})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	ctx, cancel := clusterContext(r)
	defer cancel()
	data, err := runKubectl(ctx, kubeCtx, "get", jsonKeyEvents, "-A",
		"--field-selector", "type=Warning",
		"--sort-by", ".lastTimestamp",
		"-o", "json")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("kubectl get events failed: "+err.Error()))
		return
	}

	events := parseWarningEvents(data)
	writeJSON(w, http.StatusOK, clusterEventsResponse{Available: true, Events: orEmpty(events)})
}

// repoVersion returns what `gol repo-version` prints in repoPath, and "" when it
// fails, as without golem. It returns an error only when it was stopped.
func repoVersion(ctx context.Context, repoPath string) (string, error) {
	limited, cancel := context.WithTimeout(ctx, repoVersionTimeout)
	defer cancel()
	cmd := boundedexec.Command(limited, cmdGol, "repo-version").KillGroup()
	cmd.Dir = repoPath
	cmd.Env = shellenv.CommandEnv(shellenv.ExpandedPath())
	out, err := cmd.Output()
	if boundedexec.Interrupted(err) {
		return "", boundedexec.StoppedAfter(ctx, repoVersionTimeout, err)
	}
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}

// scanCharts finds the charts of the tracked repositories, with the versions
// that gol gives for them. Those that it has not given when the time is up are
// marked as unknown.
func (s *Server) scanCharts(r *http.Request) ([]cluster.ChartMapping, error) {
	ctx, cancel := context.WithTimeout(r.Context(), chartVersionsTimeout)
	defer cancel()
	return cluster.ScanCharts(s.RepoPaths(), func(repoPath string) (string, error) {
		return repoVersion(ctx, repoPath)
	})
}

func (s *Server) handleClusterCharts(w http.ResponseWriter, r *http.Request) {
	mappings, err := s.scanCharts(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, clusterChartsResponse{Charts: orEmpty(mappings)})
}

// fetchHelmReleases performs the guard + fetch shared by the helm-backed cluster
// endpoints: it checks helm availability (writing the caller's unavailable body
// with a 200 when there is none), resolves the active kube context, runs
// `helm list -A -o json`, and unmarshals the result. On any failure it writes the
// response and returns ok=false so the caller can simply return.
func (s *Server) fetchHelmReleases(
	w http.ResponseWriter, r *http.Request, unavailable any,
) ([]helmRelease, bool) {
	if !toolAvailable(cmdHelm) {
		writeJSON(w, http.StatusOK, unavailable)
		return nil, false
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return nil, false
	}

	ctx, cancel := clusterContext(r)
	defer cancel()
	data, err := runHelm(ctx, kubeCtx, "list", "-A", "-o", "json")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("helm list failed: "+err.Error()))
		return nil, false
	}

	var releases []helmRelease
	if err := json.Unmarshal(data, &releases); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("parsing helm output: "+err.Error()))
		return nil, false
	}

	return releases, true
}

func (s *Server) handleClusterHelmReleases(w http.ResponseWriter, r *http.Request) {
	releases, ok := s.fetchHelmReleases(w, r, helmReleasesResponse{Error: errHelmNotFound, Releases: []helmRelease{}})
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, helmReleasesResponse{Available: true, Releases: orEmpty(releases)})
}

func (s *Server) handleClusterDeployDrift(w http.ResponseWriter, r *http.Request) {
	releases, ok := s.fetchHelmReleases(w, r, deployDriftResponse{Error: errHelmNotFound, Drifts: []deployDrift{}})
	if !ok {
		return
	}

	// Get chart mappings — resolve versions via gol repo-version so
	// the comparison uses the real build version, not just Chart.yaml.
	mappings, err := s.scanCharts(r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	chartIndex := cluster.BuildChartIndex(mappings)

	// Compare deployed vs. source versions
	drifts := computeDeployDrift(releases, chartIndex)

	writeJSON(w, http.StatusOK, deployDriftResponse{Available: true, Drifts: orEmpty(drifts)})
}
