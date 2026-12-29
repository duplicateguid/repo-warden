package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/shellenv"
)

// golemCluster represents a cluster entry in golem config.
type golemCluster struct {
	Name        string   `json:"name"`
	KubeContext string   `json:"kubeContext"`
	Registries  []string `json:"registries"`
}

// golemClusterState is a state `gol cluster status` reports.
type golemClusterState string

const (
	golemStateAligned         golemClusterState = "aligned"
	golemStateDrifted         golemClusterState = "drifted"
	golemStateUnknown         golemClusterState = "unknown"
	golemStateNotApplicable   golemClusterState = "not-applicable"
	golemStateNoActiveCluster golemClusterState = "no-active-cluster"
	// golemStateUnavailable is reported when `gol cluster status` cannot run or
	// prints no JSON (for example, the cluster plugin is missing).
	golemStateUnavailable golemClusterState = "unavailable"
)

// golemClusterStatus reports whether golem's active-cluster and the kubectl
// current-context agree, as reported by `gol cluster status --json`.
type golemClusterStatus struct {
	State           golemClusterState `json:"state"`
	CurrentContext  string            `json:"currentContext"`
	ExpectedContext string            `json:"expectedContext"`
	Remedy          string            `json:"remedy"`
}

// golemClustersResponse is the JSON payload for GET /api/golem/clusters.
type golemClustersResponse struct {
	Active   string             `json:"active"`
	Clusters []golemCluster     `json:"clusters"`
	Status   golemClusterStatus `json:"status"`
}

// golemConfigFile mirrors the relevant parts of golem's config.yaml.
type golemConfigFile struct {
	ActiveCluster string                        `yaml:"active-cluster"`
	Clusters      map[string]golemConfigCluster `yaml:"clusters"`
}

type golemConfigCluster struct {
	KubeContext string   `yaml:"kube-context"`
	Registries  []string `yaml:"registries"`
}

const (
	// golemStatusTimeout bounds `gol cluster status`, so a stalled gol cannot
	// block the cluster list.
	golemStatusTimeout = 8 * time.Second
	// golemStatusWaitDelay bounds the wait for stdout to close after gol exits
	// or is killed, since a child such as kubectl can keep the pipe open.
	golemStatusWaitDelay = time.Second
)

// golemStatusOutput mirrors the keys of `gol cluster status --json` we use.
type golemStatusOutput struct {
	State           golemClusterState `json:"state"`
	CurrentContext  string            `json:"current_context"`
	ExpectedContext string            `json:"expected_context"`
	Remedy          string            `json:"remedy"`
}

// golemStatusRunFn runs `gol cluster status --json` and returns its stdout.
// It is a package variable so tests can stub the CLI.
var golemStatusRunFn = runGolemClusterStatus

// runGolemClusterStatus runs the status command. gol exits 1 for drifted,
// unknown and no-active-cluster while still printing JSON on stdout, so the
// exit error is ignored whenever stdout is non-empty. A run cut short by the
// timeout or by ctx is an error whatever it printed.
func runGolemClusterStatus(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, golemStatusTimeout)
	defer cancel()

	expandedPath := shellenv.ExpandedPath()
	golPath, err := lookPathFn(cmdGol, expandedPath)
	if err != nil {
		return nil, err
	}
	cmd := boundedexec.Command(ctx, golPath, "cluster", "status", "--json").KillGroup()
	cmd.Env = shellenv.CommandEnv(expandedPath)
	cmd.WaitDelay = golemStatusWaitDelay
	out, err := cmd.Output()
	if boundedexec.Interrupted(err) {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	return nil, err
}

// golemStatus maps the status command's output onto the API shape, reporting
// unavailable on any run or parse failure.
func golemStatus(ctx context.Context) golemClusterStatus {
	unavailable := golemClusterStatus{State: golemStateUnavailable}
	out, err := golemStatusRunFn(ctx)
	if err != nil {
		return unavailable
	}
	var parsed golemStatusOutput
	if err := json.Unmarshal(out, &parsed); err != nil || parsed.State == "" {
		return unavailable
	}
	return golemClusterStatus(parsed)
}

// golemConfigPathsFn resolves the golem config search path. It is a package
// variable so tests can point the lookup at a fixture directory; the real
// implementation consults the user's config directories, whose presence would otherwise make the result depend on the host the tests run on.
var golemConfigPathsFn = golemConfigPaths

// Names of the golem config directory, file and the variables that select it.
const (
	golemConfigDirEnv   = "GOLEM_CONFIG_DIR"
	xdgConfigHomeEnv    = "XDG_CONFIG_HOME"
	golemConfigName     = "golem"
	golemConfigFileName = "config.yaml"
	golemHomeDirName    = ".golem"
	xdgDefaultDirName   = ".config"
)

// golemConfigPaths returns the candidate golem config files in priority order:
// GOLEM_CONFIG_DIR, then $XDG_CONFIG_HOME/golem (when absolute), then
// ~/.config/golem, then ~/.golem. These are the directories gol can use, but
// gol picks a single one, whereas arcanum reads the first file that exists
// along the whole chain.
func golemConfigPaths() []string {
	var dirs []string
	if dir := strings.TrimSpace(os.Getenv(golemConfigDirEnv)); dir != "" {
		dirs = append(dirs, dir)
	}
	if xdg := os.Getenv(xdgConfigHomeEnv); filepath.IsAbs(xdg) {
		dirs = append(dirs, filepath.Join(xdg, golemConfigName))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs,
			filepath.Join(home, xdgDefaultDirName, golemConfigName),
			filepath.Join(home, golemHomeDirName))
	}
	paths := make([]string, len(dirs))
	for i, dir := range dirs {
		paths[i] = filepath.Join(dir, golemConfigFileName)
	}
	return paths
}

// parseGolemConfig reads and parses the golem configuration file.
func parseGolemConfig() (*golemConfigFile, error) {
	for _, p := range golemConfigPathsFn() {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg golemConfigFile
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parsing %s: %w", p, err)
		}
		return &cfg, nil
	}
	return nil, fmt.Errorf("golem config not found in %v", golemConfigPathsFn())
}

func (s *Server) handleGolemClusters(w http.ResponseWriter, r *http.Request) {
	cfg, err := parseGolemConfig()
	if err != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(errorBody(err.Error()))
		return
	}

	resp := golemClustersResponse{
		Active:   cfg.ActiveCluster,
		Clusters: make([]golemCluster, 0, len(cfg.Clusters)),
	}

	for name, c := range cfg.Clusters {
		registries := c.Registries
		if registries == nil {
			registries = []string{} // serialise as [], not null
		}
		resp.Clusters = append(resp.Clusters, golemCluster{
			Name:        name,
			KubeContext: c.KubeContext,
			Registries:  registries,
		})
	}
	sort.Slice(resp.Clusters, func(i, j int) bool { return resp.Clusters[i].Name < resp.Clusters[j].Name })
	resp.Status = golemStatus(r.Context())

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(resp)
}
