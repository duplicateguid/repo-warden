package cantrip

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/config"

	"udit.ca/arcanum/internal/shellenv"
)

// DefaultTimeout is the default execution timeout for a cantrip.
const DefaultTimeout = 60 * time.Second

// Result holds the outcome of running a cantrip against a single repo.
type Result struct {
	Name     string        `json:"name"`
	Repo     string        `json:"repo"`
	Output   string        `json:"output"`
	ExitCode int           `json:"exitCode"`
	Duration time.Duration `json:"duration"`
	Error    string        `json:"error,omitempty"`
}

// buildCantripCmd constructs the process that runs a cantrip. The shell comes
// from shellenv: POSIX hosts get a login shell, Windows deliberately does not
// so the inherited PATH survives.
func buildCantripCmd(ctx context.Context, dir, command string, env []string) *exec.Cmd {
	c := exec.CommandContext(ctx, shellenv.Path(), shellenv.Args(command)...)
	c.Dir = dir
	if len(env) > 0 {
		c.Env = env
	}
	return c
}

// runShellFn is replaceable for testing.
var runShellFn = func(ctx context.Context, dir, cmd string, env []string) (string, int, error) {
	c := buildCantripCmd(ctx, dir, cmd, env)
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return out.String(), -1, err
		}
	}
	return out.String(), exitCode, nil
}

// CheckCondition evaluates a cantrip's condition for a given repo path.
// Returns true if the condition passes (exit 0) or is empty, and false if it
// cannot be expanded safely.
func CheckCondition(condition, repoPath string, env []string) bool {
	holds, err := evaluateCondition(condition, repoPath, env)
	return err == nil && holds
}

func evaluateCondition(condition, repoPath string, env []string) (bool, error) {
	if condition == "" {
		return true, nil
	}
	expanded, err := expandForRepo(condition, repoPath, env)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, code, _ := runShellFn(ctx, repoPath, expanded, env)
	return code == 0, nil
}

// MatchesRepo checks if a repo matches the cantrip's repo glob filter.
// Returns true if the filter is empty or the repo name matches the glob.
func MatchesRepo(repoGlob, repoPath string) bool {
	if repoGlob == "" {
		return true
	}
	name := filepath.Base(repoPath)
	matched, err := filepath.Match(repoGlob, name)
	if err != nil {
		return false
	}
	return matched
}

// executeDetached launches a command without waiting for it to exit.
// It returns immediately with exit code 0 and output "launched in background".
func executeDetached(name, command, workDir string, env []string) Result {
	cmd := buildCantripCmd(context.Background(), workDir, command, env)
	cmd.Stdout = nil
	cmd.Stderr = nil

	start := time.Now()
	err := cmd.Start()
	dur := time.Since(start)

	r := Result{
		Name:     name,
		Repo:     workDir,
		Output:   "launched in background",
		ExitCode: 0,
		Duration: dur,
	}
	if err != nil {
		r.Error = err.Error()
		r.ExitCode = -1
	}
	return r
}

// refusedResult reports a cantrip that was not started in dir.
func refusedResult(name, dir string, err error) Result {
	return Result{Name: name, Repo: dir, ExitCode: -1, Error: err.Error()}
}

// executeInDir runs a single cantrip command in the given working directory.
func executeInDir(name string, c config.Cantrip, workDir string, env []string) Result {
	expanded, err := expandForRepo(c.Run, workDir, env)
	if err != nil {
		return refusedResult(name, workDir, err)
	}

	if c.Detach {
		return executeDetached(name, expanded, workDir, env)
	}

	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	start := time.Now()
	output, exitCode, err := runShellFn(ctx, workDir, expanded, env)
	dur := time.Since(start)
	cancel()

	r := Result{
		Name:     name,
		Repo:     workDir,
		Output:   output,
		ExitCode: exitCode,
		Duration: dur,
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

// Execute runs a cantrip against the given repos.
// For scope "all", it runs against every repo (filtered by condition and repo glob).
// For scope "single", repos should contain exactly one path.
// If env is non-nil it is passed to each child process so that daemon-spawned
// commands inherit the correct user PATH and session variables.
func Execute(name string, c config.Cantrip, repos []string, env []string) []Result {
	return ExecuteWithEcoPaths(name, c, repos, env, nil)
}

// ExecuteWithEcoPaths runs a cantrip against the given repos, optionally
// resolving the working directory from ecosystem-specific subpaths.
// When c.Ecosystem is set and ecoPaths contains matching entries, the cantrip
// runs once per subpath (joined with the repo root). Otherwise it falls back
// to the repo root.
func ExecuteWithEcoPaths(name string, c config.Cantrip, repos []string, env []string, ecoPaths map[string][]string) []Result {
	var results []Result
	for _, repo := range repos {
		results = append(results, executeInRepo(name, c, repo, env, ecoPaths)...)
	}
	return results
}

// executeInRepo runs c in each of repo's working directories. It returns nil
// when c does not apply to repo, and one failed result when c is refused.
func executeInRepo(name string, c config.Cantrip, repo string, env []string, ecoPaths map[string][]string) []Result {
	if !MatchesRepo(c.Repos, repo) {
		return nil
	}
	if err := ValidateCantrip(c); err != nil {
		return []Result{refusedResult(name, repo, err)}
	}
	holds, err := evaluateCondition(c.Condition, repo, env)
	if err != nil {
		return []Result{refusedResult(name, repo, err)}
	}
	if !holds {
		return nil
	}

	var results []Result
	for _, workDir := range cantripWorkDirs(repo, c.Ecosystem, ecoPaths) {
		results = append(results, executeInDir(name, c, workDir, env))
	}
	return results
}

func cantripWorkDirs(repo, ecosystem string, ecoPaths map[string][]string) []string {
	subpaths := ecoSubpaths(ecosystem, ecoPaths)
	if len(subpaths) == 0 {
		return []string{repo}
	}

	workDirs := make([]string, 0, len(subpaths))
	for _, subpath := range subpaths {
		workDirs = append(workDirs, filepath.Join(repo, subpath))
	}
	return workDirs
}

// ecoSubpaths returns the subpaths for a cantrip's ecosystem, or nil when
// the cantrip has no ecosystem tag or no paths are configured.
func ecoSubpaths(ecosystem string, ecoPaths map[string][]string) []string {
	if ecosystem == "" || ecoPaths == nil {
		return nil
	}
	paths := ecoPaths[ecosystem]
	if len(paths) == 0 {
		return nil
	}
	return paths
}

// Available returns a map of cantrip name → available (bool) for a given repo.
func Available(cantrips map[string]config.Cantrip, repoPath string, env []string) map[string]bool {
	avail := make(map[string]bool, len(cantrips))
	for name, c := range cantrips {
		avail[name] = MatchesRepo(c.Repos, repoPath) && CheckCondition(c.Condition, repoPath, env)
	}
	return avail
}

// ErrNotFound is returned when a cantrip name is not in config.
type ErrNotFound struct {
	Name string
}

func (e *ErrNotFound) Error() string {
	return fmt.Sprintf("cantrip %q not found", e.Name)
}
