package security

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// buildCommand regenerates build artifacts including the SBOMs that the
	// security scan consumes. --skip-validation is intentional: validation is
	// run separately and would double the build time here.
	buildCommand = "gol build --skip-validation --generate-sbom"

	// scanCommand runs the grype-backed security validation.
	scanCommand = "gol validate security"

	// defaultBuildTimeout bounds the build step. Container image builds routinely
	// exceed five minutes, so this is deliberately generous.
	defaultBuildTimeout = 20 * time.Minute

	// defaultScanTimeout bounds the security scan step.
	defaultScanTimeout = 5 * time.Minute
)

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

// atPriority is command as a scan is to run it: a background one at low
// priority, where the platform has that.
func (s *Scanner) atPriority(command string, background bool) string {
	if background && s.capabilities.LowPriority() {
		return lowPriorityPrefix + command
	}
	return command
}

// Warnings about the SBOMs that a scan reads.
const (
	warnStaleSBOMs   = "stale SBOMs could not be removed; results may cover code that is not checked out"
	warnPartialSBOMs = "the SBOMs it had written could not be removed; results may cover only part of the code"
)

// buildOutcome is what a scan needs to know about the build before it.
type buildOutcome struct {
	// warning is a condition to show on the result, empty when all is well.
	warning string
	// incomplete is set when the build failed, or did not run to its end, at its
	// time limit or because the scan was cancelled. Its SBOMs are removed, so
	// the scan reads the files instead, and its count does not compare with one
	// that was made from SBOMs.
	incomplete bool
}

// runBuild executes the SBOM-generating build, first clearing any SBOMs left
// over from a previous version; background has it run at low priority. Failure is
// non-fatal: the scan continues and grype falls back to a raw filesystem scan.
//
// A build that failed or was stopped may have written some of its SBOMs and not
// the rest. They are removed: left in place, this scan would read them as all
// there are, and the next would skip its build because SBOMs are present.
func (s *Scanner) runBuild(ctx context.Context, repoID, repoPath string, background bool) buildOutcome {
	outcome := buildOutcome{}
	if !s.clearSBOMDir(repoPath) {
		outcome.warning = warnStaleSBOMs
	}
	_, buildErr := runCommand(ctx, repoPath, s.atPriority(buildCommand, background), s.buildTimeout)
	if buildErr == nil {
		s.log("build succeeded for %s", repoID)
		return outcome
	}

	what := "build failed (" + buildErr.Error() + ")"
	if boundedexec.Interrupted(buildErr) {
		what = "build " + buildErr.Error()
	}
	outcome.incomplete = true
	outcome.warning = joinMessages(outcome.warning, what+"; without its SBOMs the scan reads the files instead")
	if !s.clearSBOMDir(repoPath) {
		outcome.warning = joinMessages(outcome.warning, warnPartialSBOMs)
	}
	s.log("BUILD FAILED for %s (non-fatal, its partial SBOMs were removed): %v", repoID, buildErr)
	return outcome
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
	defer s.removeJob(repoID)
	s.ensureJob(repoID)

	// Step 1: build (gated; failure is non-fatal)
	buildWarning := ""
	if s.shouldBuild(repoID, repoPath, opts) {
		buildWarning = s.runBuild(ctx, repoID, repoPath, opts.Background).warning
		if ctx.Err() != nil {
			return s.saveFailedResult(repoID, repoPath, branch, start, cancelled(ctx, "scan cancelled during build"), "")
		}
	}

	// Step 2: scan, always against a cleared SARIF directory.
	s.setJobStatus(repoID, StatusScanning)
	sarifTrusted := s.clearSARIFDir(repoPath)
	s.log("running security scan on %s", repoID)
	scanOut, scanErr := runCommand(ctx, repoPath, s.atPriority(scanCommand, opts.Background), s.scanTimeout)

	if ctx.Err() != nil {
		return s.saveFailedResult(repoID, repoPath, branch, start, cancelled(ctx, "scan cancelled"), scanOut)
	}
	// What a scan had found when it was stopped is not its result: shown as one,
	// it would hide the findings it did not get to. What it said is kept, since
	// it shows where the scan was.
	if boundedexec.Interrupted(scanErr) {
		return s.saveFailedResult(repoID, repoPath, branch, start,
			joinMessages(buildWarning, "scan "+scanErr.Error()), scanOut)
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
			fmt.Sprintf("parse error: %v", parseErr), outcome.stdout)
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
	s.keepLastCompleted(result)

	if err := s.store.Save(result); err != nil {
		s.log("failed to save scan result for %s: %v", repoID, err)
		return result, fmt.Errorf("saving scan result: %w", err)
	}

	s.emitScanCompleteEvent(result)
	return result, nil
}

// keepLastCompleted has a failed result, before it replaces the stored one,
// keep what the last completed scan found.
func (s *Scanner) keepLastCompleted(result *ScanResult) {
	if result.Status == StatusFailed {
		result.LastCompletedTotal = s.lastCompletedTotal(result.RepoID)
	}
}

// lastCompletedTotal is how many vulnerabilities the last completed scan of
// repoID found, according to its stored result.
func (s *Scanner) lastCompletedTotal(repoID string) int {
	last, err := s.store.Get(repoID)
	if err != nil {
		s.log("could not read the last scan of %s: %v", repoID, err)
	}
	return last.completedTotal()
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

// saveFailedResult persists a failed scan result and returns it. rawOutput is
// what the scan command said before it failed, empty if it did not run.
// Nothing is saved or published of a scan that discard names: a background one
// that was stopped to make way or by the end of the service has not failed.
func (s *Scanner) saveFailedResult(
	repoID, repoPath, branch string,
	start time.Time,
	errMsg, rawOutput string,
) (*ScanResult, error) {
	if s.discard(repoID) {
		return nil, errPreempted
	}
	result := &ScanResult{
		RepoID:          repoID,
		RepoPath:        repoPath,
		Branch:          branch,
		ScannedAt:       time.Now(),
		Duration:        time.Since(start).Round(time.Millisecond).String(),
		Vulnerabilities: []Vulnerability{},
		RawOutput:       rawOutput,
		Error:           errMsg,
		Status:          StatusFailed,
	}
	s.keepLastCompleted(result)
	if err := s.store.Save(result); err != nil {
		s.log("failed to save failed result for %s: %v", repoID, err)
	}

	s.emitScanFailedEvent(repoID, repoPath, errMsg)
	return result, fmt.Errorf("scan failed: %s", errMsg)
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
