package cantrip

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/shellenv"
)

// DefaultTimeout is the default execution timeout for a cantrip.
const DefaultTimeout = 60 * time.Second

// conditionTimeout is how long a condition may take before it counts as failed.
const conditionTimeout = 5 * time.Second

// runTimeout is DefaultTimeout. It is a variable only for tests.
var runTimeout = DefaultTimeout

// Result holds the outcome of running a cantrip against a single repo.
type Result struct {
	Name     string        `json:"name"`
	Repo     string        `json:"repo"`
	Output   string        `json:"output"`
	ExitCode int           `json:"exitCode"`
	Duration time.Duration `json:"duration"`
	Error    string        `json:"error,omitempty"`
}

// serviceKey marks a context made by ForService.
type serviceKey struct{}

// ForService marks ctx as that of a service: a caller with no terminal to give,
// which stops its cantrips when it stops. A cantrip run under it has a session
// of its own, and when ctx ends it is asked to stop with all that it started,
// which is waited for. Without the mark a cantrip keeps the terminal of the
// caller, and the end of ctx does not stop it: see commandContext.
func ForService(ctx context.Context) context.Context {
	return context.WithValue(ctx, serviceKey{}, true)
}

func forService(ctx context.Context) bool { return ctx.Value(serviceKey{}) != nil }

// commandContext is what the processes of a cantrip run under, with their time
// limit. Those of a service end with ctx. At a terminal the signal that ends ctx
// reaches the cantrip by itself, so that it can ask for a passphrase and clean
// up in a trap: killing its shell would leave the trap no time.
func commandContext(ctx context.Context) context.Context {
	if forService(ctx) {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

// buildCantripCmd constructs the process that runs a cantrip. The shell comes
// from shellenv: POSIX hosts get a login shell, Windows deliberately does not
// so the inherited PATH survives.
func buildCantripCmd(ctx context.Context, dir, command string, env []string) *boundedexec.Cmd {
	c := boundedexec.Command(ctx, shellenv.Path(), shellenv.Args(command)...)
	if forService(ctx) {
		c.TerminateFirst().KillGroup()
	}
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

// stoppedError says that a cantrip was not run, or not to its end, because ctx
// ended.
func stoppedError(ctx context.Context) error {
	return fmt.Errorf("stopped: %w", context.Cause(ctx))
}

// CheckCondition evaluates a cantrip's condition for a given repo path.
// Returns true if the condition passes (exit 0) or is empty, and false if it
// cannot be expanded safely or ctx has ended.
func CheckCondition(ctx context.Context, condition, repoPath string, env []string) bool {
	holds, err := evaluateCondition(ctx, condition, repoPath, env)
	return err == nil && holds
}

func evaluateCondition(ctx context.Context, condition, repoPath string, env []string) (bool, error) {
	holds := true
	if condition != "" {
		expanded, err := expandForRepo(ctx, condition, repoPath, env)
		if err != nil {
			return false, err
		}
		// No condition starts once ctx has ended.
		if ctx.Err() == nil {
			limited, cancel := context.WithTimeout(commandContext(ctx), conditionTimeout)
			defer cancel()
			_, code, _ := runShellFn(limited, repoPath, expanded, env)
			holds = code == 0
		}
	}
	// A condition that did not run, or that a stop cut off, has given no answer.
	if ctx.Err() != nil {
		return false, stoppedError(ctx)
	}
	return holds, nil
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

// executeDetached launches a command without waiting for it to exit. The
// command is not stopped with the caller: it is meant to stay open.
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
		return r
	}
	// Reaps the process, so that it does not stay a zombie. Deliberately not the
	// server's startBG: a stop must not wait for a program that is to stay open.
	go func() { _ = cmd.Wait() }()
	return r
}

// refusedResult reports a cantrip that was not started in dir.
func refusedResult(name, dir string, err error) Result {
	return Result{Name: name, Repo: dir, ExitCode: -1, Error: err.Error()}
}

// runError says why a cantrip that did not end by itself was stopped. ctx is what
// it ran under, without its time limit.
func runError(ctx context.Context, err error) error {
	if ctx.Err() != nil && boundedexec.Interrupted(err) {
		return stoppedError(ctx)
	}
	return boundedexec.StoppedAfter(ctx, runTimeout, err)
}

// executeInDir runs a single cantrip command in the given working directory.
func executeInDir(ctx context.Context, name string, c config.Cantrip, workDir string, env []string) Result {
	expanded, err := expandForRepo(ctx, c.Run, workDir, env)
	if err != nil {
		return refusedResult(name, workDir, err)
	}
	// Checked after the expansion, which leaves out a branch that it could not
	// read once ctx had ended.
	if ctx.Err() != nil {
		return refusedResult(name, workDir, stoppedError(ctx))
	}

	if c.Detach {
		return executeDetached(name, expanded, workDir, env)
	}

	running := commandContext(ctx)
	limited, cancel := context.WithTimeout(running, runTimeout)
	defer cancel()
	start := time.Now()
	output, exitCode, err := runShellFn(limited, workDir, expanded, env)
	dur := time.Since(start)

	r := Result{
		Name:     name,
		Repo:     workDir,
		Output:   output,
		ExitCode: exitCode,
		Duration: dur,
	}
	if err != nil {
		r.Error = runError(running, err).Error()
	}
	return r
}

// Execute runs a cantrip against the given repos.
// For scope "all", it runs against every repo (filtered by condition and repo glob).
// For scope "single", repos should contain exactly one path.
// If env is non-nil it is passed to each child process so that daemon-spawned
// commands inherit the correct user PATH and session variables.
// When ctx ends, no other cantrip is started. The one under way is stopped only
// under ForService. A detached cantrip that has started stays.
func Execute(ctx context.Context, name string, c config.Cantrip, repos []string, env []string) []Result {
	return ExecuteWithEcoPaths(ctx, name, c, repos, env, nil)
}

// ExecuteWithEcoPaths runs a cantrip against the given repos, optionally
// resolving the working directory from ecosystem-specific subpaths.
// When c.Ecosystem is set and ecoPaths contains matching entries, the cantrip
// runs once per subpath (joined with the repo root). Otherwise it falls back
// to the repo root.
func ExecuteWithEcoPaths(ctx context.Context, name string, c config.Cantrip, repos []string, env []string, ecoPaths map[string][]string) []Result {
	var results []Result
	for _, repo := range repos {
		results = append(results, executeInRepo(ctx, name, c, repo, env, ecoPaths)...)
	}
	return results
}

// applies reports whether c is to run in repo, after the checks that hold before
// it does. It fails for a cantrip that is refused.
func applies(ctx context.Context, c config.Cantrip, repo string, env []string) (bool, error) {
	if !MatchesRepo(c.Repos, repo) {
		return false, nil
	}
	if err := ValidateCantrip(c); err != nil {
		return false, err
	}
	return evaluateCondition(ctx, c.Condition, repo, env)
}

// Prepare makes the checks of Execute for c in repo, for a caller that runs the
// cantrip itself, and returns its command line there. ok is false, without an
// error, when c does not apply to repo. A condition is evaluated, under ctx.
func Prepare(ctx context.Context, c config.Cantrip, repo string, env []string) (command string, ok bool, err error) {
	if ok, err = applies(ctx, c, repo, env); err != nil || !ok {
		return "", false, err
	}
	if command, err = expandForRepo(ctx, c.Run, repo, env); err != nil {
		return "", false, err
	}
	if ctx.Err() != nil {
		return "", false, stoppedError(ctx)
	}
	return command, true, nil
}

// executeInRepo runs c in each of repo's working directories. It returns nil
// when c does not apply to repo, and one failed result when c is refused.
func executeInRepo(ctx context.Context, name string, c config.Cantrip, repo string, env []string, ecoPaths map[string][]string) []Result {
	ok, err := applies(ctx, c, repo, env)
	if err != nil {
		return []Result{refusedResult(name, repo, err)}
	}
	if !ok {
		return nil
	}

	var results []Result
	for _, workDir := range cantripWorkDirs(repo, c.Ecosystem, ecoPaths) {
		results = append(results, executeInDir(ctx, name, c, workDir, env))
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
func Available(ctx context.Context, cantrips map[string]config.Cantrip, repoPath string, env []string) map[string]bool {
	avail := make(map[string]bool, len(cantrips))
	for name, c := range cantrips {
		avail[name] = MatchesRepo(c.Repos, repoPath) && CheckCondition(ctx, c.Condition, repoPath, env)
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
