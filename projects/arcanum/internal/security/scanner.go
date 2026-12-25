package security

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	// buildCommand regenerates build artifacts including the SBOMs that the
	// security scan consumes. --skip-validation is intentional: validation is
	// run separately and would double the build time here.
	buildCommand = "gol build --skip-validation --generate-sbom"

	// scanCommand runs the grype-backed security validation.
	scanCommand = "gol validate security"

	// buildTimeout bounds the build step. Container image builds routinely
	// exceed five minutes, so this is deliberately generous.
	buildTimeout = 20 * time.Minute

	// scanTimeout bounds the security scan step.
	scanTimeout = 5 * time.Minute
)

// ScanOptions controls how a security scan is executed.
type ScanOptions struct {
	// HasGolem reports whether the repo is a golem-ecosystem repo and can
	// therefore be built with the golem CLI.
	HasGolem bool
	// Rebuild forces the build step to run even when SBOMs already exist,
	// which is what callers want after a sync has pulled new commits.
	Rebuild bool
}

// Scanner manages background security scans for repositories.
type Scanner struct {
	store    *Store
	mu       sync.Mutex
	running  map[string]*scanJob
	log      func(format string, args ...any)
	eventBus *notification.EventBus
	queue    chan scanRequest // serialises scans to one-at-a-time
}

type scanJob struct {
	status    ScanStatus
	cancel    context.CancelFunc
	startedAt time.Time
}

// scanRequest is an item in the scan queue.
type scanRequest struct {
	repoID   string
	repoPath string
	branch   string
	opts     ScanOptions
}

// NewScanner creates a Scanner backed by the given store.
// If logFn is nil a no-op logger is used.
func NewScanner(store *Store, logFn func(string, ...any)) *Scanner {
	if logFn == nil {
		logFn = func(string, ...any) {
			// No-op logger: callers may omit logging by passing a nil logFn.
		}
	}
	sc := &Scanner{
		store:   store,
		running: make(map[string]*scanJob),
		log:     logFn,
		queue:   make(chan scanRequest, 100),
	}
	go sc.processQueue()
	return sc
}

// SetEventBus sets the event bus for publishing scan notifications.
func (s *Scanner) SetEventBus(bus *notification.EventBus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eventBus = bus
}

// Status returns the current scan status for a repo.
// It checks running jobs first, then falls back to the store, and defaults to idle.
func (s *Scanner) Status(repoID string) ScanStatus {
	s.mu.Lock()
	if job, ok := s.running[repoID]; ok {
		st := job.status
		s.mu.Unlock()
		return st
	}
	s.mu.Unlock()

	_, status, err := s.store.GetSummary(repoID)
	if err != nil || status == nil {
		return StatusIdle
	}
	return *status
}

// Cancel cancels a running scan for the given repo, if one exists.
func (s *Scanner) Cancel(repoID string) {
	s.mu.Lock()
	job, ok := s.running[repoID]
	s.mu.Unlock()

	if ok && job.cancel != nil {
		job.cancel()
	}
}

// ScanAsync enqueues a background security scan for a repo.
// Scans run one-at-a-time to avoid CPU saturation.
// If a scan is already running or queued for repoID, the call is a no-op.
func (s *Scanner) ScanAsync(repoID, repoPath, branch string, opts ScanOptions) {
	s.mu.Lock()
	_, running := s.running[repoID]
	if running {
		s.mu.Unlock()
		s.log("scan already running for %s, skipping", repoID)
		return
	}
	s.running[repoID] = &scanJob{status: StatusBuilding, startedAt: time.Now()}
	s.mu.Unlock()

	// A queued scan is not news — the completion is. Logging it is enough.
	s.log("queuing security scan for %s (branch: %s)", repoID, branch)

	s.queue <- scanRequest{repoID: repoID, repoPath: repoPath, branch: branch, opts: opts}
}

// processQueue drains the scan queue one item at a time.
// It recovers from panics to prevent the daemon from crashing.
func (s *Scanner) processQueue() {
	for req := range s.queue {
		s.runScan(req)
	}
}

// runScan executes a single scan request with panic recovery.
func (s *Scanner) runScan(req scanRequest) {
	defer func() {
		if r := recover(); r != nil {
			s.log("PANIC in security scan for %s: %v\n%s", req.repoID, r, debug.Stack())
			s.removeJob(req.repoID)
			// Best-effort: persist a failed result so the UI can show the error.
			func() {
				defer func() { _ = recover() }()
				_, _ = s.saveFailedResult(req.repoID, req.repoPath, req.branch, time.Now(),
					fmt.Sprintf("internal error (panic): %v", r))
			}()
		}
	}()
	_, _ = s.Scan(context.Background(), req.repoID, req.repoPath, req.branch, req.opts)
}

// HasGolem reports whether repoPath is a golem-managed repo, i.e. it has a
// version.yaml marker at its root and can therefore be built with the golem
// CLI. This is the single definition shared by the scanner, the fixer and the
// HTTP handlers, and it deliberately matches git.GetInfo, which is what the UI
// uses to decide whether to offer the "Rebuild SBOMs" toggle. Deriving it from
// configured ecosystem tags instead would let the UI promise a rebuild that the
// backend then silently refuses to perform.
func HasGolem(repoPath string) bool {
	_, err := os.Stat(filepath.Join(repoPath, versionFileName))
	return err == nil
}

// sbomsPresent reports whether the repo already has generated SBOMs, i.e.
// <repoPath>/artifacts/sboms exists and contains at least one entry.
func sbomsPresent(repoPath string) bool {
	entries, err := os.ReadDir(filepath.Join(repoPath, artifactsDirName, sbomsDirName))
	if err != nil {
		return false
	}
	return len(entries) > 0
}

// clearDirContents removes everything inside dir, leaving the directory itself
// in place. label names the directory in log messages so callers stay
// diagnosable. Never fatal: every failure is logged via logf, but the returned
// ok flag reports whether the directory is genuinely empty afterwards so
// callers can refuse to trust whatever survived. A missing directory counts as
// success. Returns the number of entries it tried to remove and that flag.
func clearDirContents(dir, label string, logf func(string, ...any)) (removed int, ok bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, true
		}
		logf("could not read "+label+" %s (continuing): %v", dir, err)
		return 0, false
	}
	ok = true
	for _, entry := range entries {
		if rmErr := os.RemoveAll(filepath.Join(dir, entry.Name())); rmErr != nil {
			logf("could not remove stale "+label+" entry %s (continuing): %v", entry.Name(), rmErr)
			ok = false
		}
	}
	return len(entries), ok
}

// clearSARIFDir removes the contents of the repo's security SARIF directory so
// that a failed or renamed run cannot leave a stale report behind to be
// re-parsed as if it were fresh. It never fails the scan, but it reports
// whether the directory was actually emptied: when it was not, any surviving
// report is stale and callers must not parse the SARIF directory for that run.
func (s *Scanner) clearSARIFDir(repoPath string) bool {
	n, ok := clearDirContents(sarifDir(repoPath), "SARIF dir", s.log)
	s.log("cleared %d stale SARIF entrie(s) for %s", n, repoPath)
	if !ok {
		s.log("WARNING: stale SARIF reports remain for %s; SARIF parsing disabled for this run", repoPath)
	}
	return ok
}

// clearSBOMDir removes the contents of the repo's SBOM directory immediately
// before a rebuild. golem names each SBOM after the repo version, so without
// this a version bump leaves the previous version's SBOMs behind and the scan
// reports on code that is no longer checked out. It never fails the scan: if
// the build then fails, the empty directory makes grype fall back to a
// filesystem scan, which is preferable to scanning stale SBOMs. It reports
// whether the directory was actually emptied so callers can surface the fact
// that grype may have scanned code that is not checked out.
func (s *Scanner) clearSBOMDir(repoPath string) bool {
	n, ok := clearDirContents(filepath.Join(repoPath, artifactsDirName, sbomsDirName), "SBOM dir", s.log)
	s.log("cleared %d stale SBOM(s) for %s before rebuild", n, repoPath)
	if !ok {
		s.log("WARNING: stale SBOMs remain for %s; the scan may report on code that is not checked out", repoPath)
	}
	return ok
}

// shouldBuild decides whether the build step runs. Non-golem repos can never
// build. Golem repos build when the caller forces a rebuild (new commits were
// pulled) or when no SBOMs exist yet, so a repo that has never been built still
// gets SBOMs on its first scan while an unchanged repo skips the slow build.
func (s *Scanner) shouldBuild(repoID, repoPath string, opts ScanOptions) bool {
	if !opts.HasGolem {
		s.log("skipping build for %s (not a golem repo)", repoID)
		return false
	}
	if opts.Rebuild {
		s.log("building %s (rebuild requested: repo was updated)", repoID)
		return true
	}
	if !sbomsPresent(repoPath) {
		s.log("building %s (no SBOMs present yet)", repoID)
		return true
	}
	s.log("skipping build for %s (SBOMs already present and no rebuild requested)", repoID)
	return false
}

// runBuild executes the SBOM-generating build, first clearing any SBOMs left
// over from a previous version. Failure is non-fatal: the scan continues and
// grype falls back to a raw filesystem scan. It returns a human-readable
// warning (empty when all is well) when stale SBOMs could not be removed, so
// callers can surface that the scan may cover code that is not checked out.
func (s *Scanner) runBuild(ctx context.Context, repoID, repoPath string) string {
	warning := ""
	if !s.clearSBOMDir(repoPath) {
		warning = "stale SBOMs could not be removed; results may cover code that is not checked out"
	}
	_, buildErr := runCommand(ctx, repoPath, buildCommand, buildTimeout)
	if buildErr != nil {
		s.log("BUILD FAILED for %s (non-fatal, scan continues without fresh SBOMs): %v", repoID, buildErr)
		return warning
	}
	s.log("build succeeded for %s", repoID)
	return warning
}

// Scan runs a synchronous security scan: optionally build, then grype, parse, store.
// The build step (gol build --skip-validation --generate-sbom) regenerates the
// SBOMs the scan consumes; it runs only for golem repos, and only when a rebuild
// was requested or no SBOMs exist yet. The SARIF output directory is always
// cleared immediately before scanning so stale reports cannot be re-parsed; if it
// could not be cleared, SARIF parsing is skipped for this run and the fresh scan
// stdout is parsed instead, because stdout cannot be stale.
func (s *Scanner) Scan(
	ctx context.Context,
	repoID, repoPath, branch string,
	opts ScanOptions,
) (*ScanResult, error) {
	start := time.Now()
	s.ensureJob(repoID)
	defer s.removeJob(repoID)

	// Step 1: build (gated; failure is non-fatal)
	buildWarning := ""
	if s.shouldBuild(repoID, repoPath, opts) {
		buildWarning = s.runBuild(ctx, repoID, repoPath)
		if ctx.Err() != nil {
			return s.saveFailedResult(repoID, repoPath, branch, start, "scan cancelled during build")
		}
	}

	// Step 2: scan, always against a cleared SARIF directory.
	s.setJobStatus(repoID, StatusScanning)
	sarifTrusted := s.clearSARIFDir(repoPath)
	s.log("running security scan on %s", repoID)
	scanOut, scanErr := runCommand(ctx, repoPath, scanCommand, scanTimeout)

	if ctx.Err() != nil {
		return s.saveFailedResult(repoID, repoPath, branch, start, "scan cancelled")
	}

	// If the command exited cleanly but the output indicates failure, synthesize an error.
	if scanErr == nil && containsErrorPattern(scanOut) {
		scanErr = fmt.Errorf("scan command reported errors (exit 0)")
		s.log("detected error pattern in scan output for %s despite exit 0", repoID)
	}

	// Step 3: parse and persist
	return s.buildAndSaveResult(repoID, repoPath, branch, start,
		scanOutcome{stdout: scanOut, err: scanErr, sarifTrusted: sarifTrusted, warning: buildWarning})
}

// ensureJob registers a job if one does not already exist (ScanAsync pre-registers).
func (s *Scanner) ensureJob(repoID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.running[repoID]
	if !exists {
		s.running[repoID] = &scanJob{status: StatusBuilding, startedAt: time.Now()}
	}
}

// removeJob deletes the repo entry from the running map.
func (s *Scanner) removeJob(repoID string) {
	s.mu.Lock()
	delete(s.running, repoID)
	s.mu.Unlock()
}

// setJobStatus updates the status field of a running job.
func (s *Scanner) setJobStatus(repoID string, status ScanStatus) {
	s.mu.Lock()
	if job, ok := s.running[repoID]; ok {
		job.status = status
	}
	s.mu.Unlock()
}

// scanOutcome carries everything the scan step learned about a single run into
// the parse-and-persist step.
type scanOutcome struct {
	// stdout is the trimmed combined output of the scan command.
	stdout string
	// err is the scan error, if any.
	err error
	// sarifTrusted reports whether the SARIF directory was successfully
	// cleared before the scan. When false, anything in it may be stale and
	// only stdout may be parsed.
	sarifTrusted bool
	// warning is a non-fatal condition (e.g. stale SBOMs) that must be
	// surfaced on the result even when the scan itself succeeded.
	warning string
}

// buildAndSaveResult parses scan output, computes summary, and persists the result.
// It prefers SARIF files (written by golem) over plain-text stdout parsing, unless
// the outcome says the SARIF directory could not be cleared, in which case only
// stdout is parsed.
func (s *Scanner) buildAndSaveResult(
	repoID, repoPath, branch string,
	start time.Time,
	outcome scanOutcome,
) (*ScanResult, error) {
	vulns, parseErr := s.parseResults(repoPath, outcome.stdout, outcome.sarifTrusted)
	if parseErr != nil {
		return s.saveFailedResult(repoID, repoPath, branch, start,
			fmt.Sprintf("parse error: %v", parseErr))
	}

	status := StatusComplete
	errMsg := outcome.warning
	if outcome.err != nil {
		errMsg = joinMessages(outcome.warning, outcome.err.Error())
		if len(vulns) == 0 {
			status = StatusFailed
		}
	}

	result := &ScanResult{
		RepoID:          repoID,
		RepoPath:        repoPath,
		Branch:          branch,
		ScannedAt:       time.Now(),
		Duration:        time.Since(start).Round(time.Millisecond).String(),
		Vulnerabilities: vulns,
		RawOutput:       outcome.stdout,
		Error:           errMsg,
		Status:          status,
	}
	result.ComputeSummary()

	if err := s.store.Save(result); err != nil {
		s.log("failed to save scan result for %s: %v", repoID, err)
		return result, fmt.Errorf("saving scan result: %w", err)
	}

	s.emitScanCompleteEvent(result)
	return result, nil
}

// joinMessages joins the non-empty messages with "; ".
func joinMessages(msgs ...string) string {
	kept := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m != "" {
			kept = append(kept, m)
		}
	}
	return strings.Join(kept, "; ")
}

// parseResults attempts SARIF parsing first, then falls back to plain-text.
// gol validate security writes SARIF to artifacts/sarif/security/, one file
// per scanned target, so every report is merged rather than only the newest.
// sarifTrusted must be false when the SARIF directory could not be cleared
// before the scan: surviving reports are then indistinguishable from fresh ones,
// so the SARIF path is skipped entirely and the scan's own stdout — which cannot
// be stale — is parsed instead.
func (s *Scanner) parseResults(repoPath, stdout string, sarifTrusted bool) ([]Vulnerability, error) {
	if !sarifTrusted {
		s.log("skipping SARIF parsing for %s (stale reports could not be cleared), parsing scan output instead", repoPath)
		return ParseGrypeOutput(stdout)
	}
	paths := FindSARIFFiles(repoPath)
	if len(paths) > 0 {
		s.log("parsing %d SARIF report(s) for %s", len(paths), repoPath)
		vulns, err := ParseSARIFFiles(paths)
		if err == nil {
			return vulns, nil
		}
		s.log("SARIF parse failed, falling back to stdout: %v", err)
	}
	return ParseGrypeOutput(stdout)
}

// saveFailedResult persists a failed scan result and returns it.
func (s *Scanner) saveFailedResult(
	repoID, repoPath, branch string,
	start time.Time,
	errMsg string,
) (*ScanResult, error) {
	result := &ScanResult{
		RepoID:          repoID,
		RepoPath:        repoPath,
		Branch:          branch,
		ScannedAt:       time.Now(),
		Duration:        time.Since(start).Round(time.Millisecond).String(),
		Vulnerabilities: []Vulnerability{},
		RawOutput:       "",
		Error:           errMsg,
		Status:          StatusFailed,
	}
	if err := s.store.Save(result); err != nil {
		s.log("failed to save failed result for %s: %v", repoID, err)
	}

	s.emitScanFailedEvent(repoID, repoPath, errMsg)
	return result, fmt.Errorf("scan failed: %s", errMsg)
}

// emitScanCompleteEvent publishes a scan-complete notification with severity
// based on whether critical or high vulnerabilities were found.
func (s *Scanner) emitScanCompleteEvent(result *ScanResult) {
	s.mu.Lock()
	bus := s.eventBus
	s.mu.Unlock()

	severity := notification.SeverityInfo
	if result.Summary.Critical > 0 || result.Summary.High > 0 {
		severity = notification.SeverityWarning
	}

	repoName := filepath.Base(result.RepoPath)
	notification.PublishIfBus(bus, notification.New(
		notification.EventSecurityScanComplete,
		severity,
		fmt.Sprintf("Security scan complete for %s: %d vulnerabilities", repoName, result.Summary.Total),
		notification.WithRepoID(result.RepoID),
		notification.WithMetadata("total", strconv.Itoa(result.Summary.Total)),
		notification.WithMetadata("critical", strconv.Itoa(result.Summary.Critical)),
		notification.WithMetadata("high", strconv.Itoa(result.Summary.High)),
		notification.WithMetadata("medium", strconv.Itoa(result.Summary.Medium)),
		notification.WithMetadata("low", strconv.Itoa(result.Summary.Low)),
		notification.WithMetadata("tab", securityName),
	))
}

// emitScanFailedEvent publishes a scan-failed notification.
func (s *Scanner) emitScanFailedEvent(repoID, repoPath, errMsg string) {
	s.mu.Lock()
	bus := s.eventBus
	s.mu.Unlock()

	repoName := filepath.Base(repoPath)
	notification.PublishIfBus(bus, notification.New(
		notification.EventSecurityScanFailed,
		notification.SeverityError,
		fmt.Sprintf("Security scan failed for %s", repoName),
		notification.WithDetail(errMsg),
		notification.WithRepoID(repoID),
		notification.WithMetadata("tab", securityName),
	))
}

// containsErrorPattern checks whether scan output contains error indicators
// that suggest the scan did not succeed, even if the command exited with code 0.
func containsErrorPattern(output string) bool {
	lower := strings.ToLower(output)
	patterns := []string{
		"error: security scan failed",
		"error response from daemon",
		"no route to host",
		"connection refused",
		"permission denied",
		"command not found",
	}
	for _, p := range patterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// shellPath returns the shell used to run build/scan commands. On Windows a
// bare "bash" resolves to WSL's bash (System32 precedes Git on PATH), which
// cannot see the Windows filesystem layout and fails with execvpe(/bin/bash).
// Git Bash is located explicitly instead.
func shellPath() string { return shellenv.Path() }

// shellArgs builds the shell arguments. A login shell is skipped on Windows so
// the inherited PATH (which carries gol, grype and docker) survives instead
// of being rebuilt by a POSIX-oriented .bash_profile.
func shellArgs(command string) []string { return shellenv.Args(command) }

// shellQuote renders s as a single POSIX shell word.
//
// Commands here are built as strings and handed to a shell, and on Windows the
// shell is Git Bash while the paths are native. Interpolating one raw is not a
// spaces problem, it is a total loss: Bash reads every backslash as an escape,
// so C:\Users\jane\repo arrives as C:Usersjanerepo and the command fails
// against a path that never existed.
//
// Single quotes are used because they suppress every expansion; the only byte
// they cannot carry is a single quote itself, which is closed, escaped and
// reopened.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runCommand executes a shell command with a timeout. POSIX hosts use a login
// shell so the user's profile is sourced; Windows deliberately does not, so the
// inherited PATH carrying gol, grype and docker survives.
func runCommand(ctx context.Context, dir, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, shellPath(), shellArgs(command)...)
	cmd.Dir = dir
	cmd.Env = os.Environ()

	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
