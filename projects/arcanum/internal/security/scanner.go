package security

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"udit.ca/arcanum/internal/notification"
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

	buildTimeout time.Duration
	scanTimeout  time.Duration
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

		buildTimeout: defaultBuildTimeout,
		scanTimeout:  defaultScanTimeout,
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
					fmt.Sprintf("internal error (panic): %v", r), "")
			}()
		}
	}()
	_, _ = s.Scan(context.Background(), req.repoID, req.repoPath, req.branch, req.opts)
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
