package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"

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

// deployDrift represents a version mismatch between a chart and its repo.
type deployDrift struct {
	ChartName       string `json:"chartName"`
	RepoName        string `json:"repoName"`
	DeployedVersion string `json:"deployedVersion"`
	RepoVersion     string `json:"repoVersion"`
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

// runKubectl executes a kubectl command and returns its stdout.
func runKubectl(kubeCtx string, args ...string) ([]byte, error) {
	allArgs := append([]string{"--context", kubeCtx}, args...)
	cmd := exec.Command(cmdKubectl, allArgs...)
	cmd.Env = shellenv.CommandEnv(shellenv.ExpandedPath())
	return cmd.Output()
}

// runHelm executes a helm command and returns its stdout.
func runHelm(kubeCtx string, args ...string) ([]byte, error) {
	allArgs := append([]string{"--kube-context", kubeCtx}, args...)
	cmd := exec.Command("helm", allArgs...)
	cmd.Env = shellenv.CommandEnv(shellenv.ExpandedPath())
	return cmd.Output()
}

// toolAvailable checks whether a CLI tool can be found on the expanded PATH.
func toolAvailable(name string) bool {
	_, err := lookPathFn(name, shellenv.ExpandedPath())
	return err == nil
}

// --- Handlers ---

func (s *Server) handleClusterHealth(w http.ResponseWriter, _ *http.Request) {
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

	resp := clusterHealthResponse{Available: true}

	// Node health
	nodeData, err := runKubectl(kubeCtx, "get", jsonKeyNodes, "-o", "json")
	if err == nil {
		resp.Nodes = parseNodeSummary(nodeData)
	}

	// Pod health
	podData, err := runKubectl(kubeCtx, "get", "pods", "-A", "-o", "json")
	if err == nil {
		resp.Pods = parsePodSummary(podData)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleClusterPodProblems(w http.ResponseWriter, _ *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, map[string]any{
			jsonKeyAvailable: false,
			jsonKeyError:     errKubectlNotFound,
			"pods":           []problemPod{},
		})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	data, err := runKubectl(kubeCtx, "get", "pods", "-A", "-o", "json")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("kubectl get pods failed: "+err.Error()))
		return
	}

	pods := parseProblemPods(data)
	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyAvailable: true,
		"pods":           pods,
	})
}

func (s *Server) handleClusterNodeResources(w http.ResponseWriter, _ *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, map[string]any{
			jsonKeyAvailable: false,
			jsonKeyError:     errKubectlNotFound,
			jsonKeyNodes:     []nodeResources{},
		})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	// Get resource usage from kubectl top nodes
	topData, err := runKubectl(kubeCtx, "top", jsonKeyNodes, "--no-headers")
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			jsonKeyAvailable: true,
			jsonKeyNodes:     []nodeResources{},
			jsonKeyError:     "kubectl top nodes failed (metrics-server may not be installed)",
		})
		return
	}

	// Get node conditions
	nodeData, err := runKubectl(kubeCtx, "get", jsonKeyNodes, "-o", "json")
	conditions := parseNodeConditions(nodeData, err)

	nodes := parseTopNodes(topData, conditions)
	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyAvailable: true,
		jsonKeyNodes:     nodes,
	})
}

func (s *Server) handleClusterEvents(w http.ResponseWriter, _ *http.Request) {
	if !toolAvailable(cmdKubectl) {
		writeJSON(w, http.StatusOK, map[string]any{
			jsonKeyAvailable: false,
			jsonKeyError:     errKubectlNotFound,
			jsonKeyEvents:    []warningEvent{},
		})
		return
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	data, err := runKubectl(kubeCtx, "get", jsonKeyEvents, "-A",
		"--field-selector", "type=Warning",
		"--sort-by", ".lastTimestamp",
		"-o", "json")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("kubectl get events failed: "+err.Error()))
		return
	}

	events := parseWarningEvents(data)
	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyAvailable: true,
		jsonKeyEvents:    events,
	})
}

// golemVersionResolver returns a VersionResolver that calls
// `gol repo-version` inside each repo directory.
// Falls back to Chart.yaml version when golem is unavailable.
func golemVersionResolver() cluster.VersionResolver {
	return func(repoPath string) string {
		cmd := exec.Command(cmdGol, "repo-version")
		cmd.Dir = repoPath
		cmd.Env = shellenv.CommandEnv(shellenv.ExpandedPath())
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
}

func (s *Server) handleClusterCharts(w http.ResponseWriter, _ *http.Request) {
	repoPaths := s.RepoPaths()

	mappings, err := cluster.ScanCharts(repoPaths, golemVersionResolver())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"charts": mappings,
	})
}

// fetchHelmReleases performs the guard + fetch shared by the helm-backed cluster
// endpoints: it checks helm availability (writing a 200 "unavailable" body with
// the caller's emptyKey/emptyVal payload), resolves the active kube context, runs
// `helm list -A -o json`, and unmarshals the result. On any failure it writes the
// response and returns ok=false so the caller can simply return.
func (s *Server) fetchHelmReleases(
	w http.ResponseWriter, emptyKey string, emptyVal any,
) ([]helmRelease, bool) {
	if !toolAvailable("helm") {
		writeJSON(w, http.StatusOK, map[string]any{
			jsonKeyAvailable: false,
			jsonKeyError:     "helm not found in PATH",
			emptyKey:         emptyVal,
		})
		return nil, false
	}

	kubeCtx, err := s.activeKubeContext()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return nil, false
	}

	data, err := runHelm(kubeCtx, "list", "-A", "-o", "json")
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

func (s *Server) handleClusterHelmReleases(w http.ResponseWriter, _ *http.Request) {
	releases, ok := s.fetchHelmReleases(w, "releases", []helmRelease{})
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyAvailable: true,
		"releases":       releases,
	})
}

func (s *Server) handleClusterDeployDrift(w http.ResponseWriter, _ *http.Request) {
	releases, ok := s.fetchHelmReleases(w, "drifts", []deployDrift{})
	if !ok {
		return
	}

	// Get chart mappings — resolve versions via gol repo-version so
	// the comparison uses the real build version, not just Chart.yaml.
	repoPaths := s.RepoPaths()
	mappings, err := cluster.ScanCharts(repoPaths, golemVersionResolver())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	chartIndex := cluster.BuildChartIndex(mappings)

	// Compare deployed vs. source versions
	drifts := computeDeployDrift(releases, chartIndex)

	writeJSON(w, http.StatusOK, map[string]any{
		jsonKeyAvailable: true,
		"drifts":         drifts,
	})
}
