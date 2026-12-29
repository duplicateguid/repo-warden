package security

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"udit.ca/arcanum/internal/background"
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
	// Repeat has a scan that is under way be followed by this one, instead of
	// this one being dropped. It is for a repository that has just changed: the
	// scan under way may have read what was there before.
	Repeat bool
}

// Scanner manages background security scans for repositories.
type Scanner struct {
	store    *Store
	mu       sync.Mutex
	running  map[string]*scanJob
	log      func(format string, args ...any)
	eventBus *notification.EventBus
	queue    chan *scanRequest // serialises scans to one-at-a-time
	work     *background.Group // runs the queue; its context ends the scans

	buildTimeout time.Duration
	scanTimeout  time.Duration
}

type scanJob struct {
	status    ScanStatus
	cancel    context.CancelFunc
	startedAt time.Time
	// request is what the scan was asked for. Until begun is set, the scan waits
	// for its turn and more can be asked of it.
	request *scanRequest
	begun   bool
	// next is the scan to queue once this one has ended, if any.
	next *scanRequest
}

// scanRequest is an item in the scan queue.
type scanRequest struct {
	repoID   string
	repoPath string
	branch   string
	opts     ScanOptions
}

// absorb has the scan do what a newer request for the same repository asks for as
// well.
func (r *scanRequest) absorb(newer *scanRequest) {
	opts := newer.opts
	opts.Rebuild = opts.Rebuild || r.opts.Rebuild
	opts.Repeat = opts.Repeat || r.opts.Repeat
	r.branch, r.opts = newer.branch, opts
}

func newScanJob(request *scanRequest) *scanJob {
	return &scanJob{status: StatusBuilding, startedAt: time.Now(), request: request}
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
		queue:   make(chan *scanRequest, 100),
		work:    background.NewGroup(),

		buildTimeout: defaultBuildTimeout,
		scanTimeout:  defaultScanTimeout,
	}
	sc.work.Go(sc.processQueue)
	return sc
}

// Stop stops the scan that is running, drops those that are queued and starts no
// more. It does not wait: the channel it returns is closed once the scan has
// ended. The scan is recorded as failed.
func (s *Scanner) Stop() (ended <-chan struct{}) {
	s.work.Stop(errRestarting)
	return s.work.Close()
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
// A scan of repoID that is still queued does what this one asks for as well. If
// one is running, the call is a no-op; but see ScanOptions.Repeat. It is one too
// if the scanner was stopped.
func (s *Scanner) ScanAsync(repoID, repoPath, branch string, opts ScanOptions) {
	if s.work.Context().Err() != nil {
		s.log("not scanning %s: %v", repoID, errRestarting)
		return
	}
	request := &scanRequest{repoID: repoID, repoPath: repoPath, branch: branch, opts: opts}
	if outcome := s.register(request); outcome != "" {
		s.log("scan already "+outcome, repoID)
		return
	}
	// A queued scan is not news — the completion is. Logging it is enough.
	s.log("queuing security scan for %s (branch: %s)", repoID, branch)
	s.enqueue(request)
}

// What becomes of a request for a repository that has a scan already.
const (
	scanJoined   = "queued for %s, joining it"
	scanRepeated = "running for %s, scanning it again after that"
	scanSkipped  = "running for %s, skipping"
)

// register makes request the job of its repository. If there is a job already, it
// returns what becomes of request instead.
func (s *Scanner) register(request *scanRequest) (outcome string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, exists := s.running[request.repoID]
	switch {
	case !exists:
		s.running[request.repoID] = newScanJob(request)
		return ""
	case !job.begun:
		job.request.absorb(request)
		return scanJoined
	case job.next != nil:
		job.next.absorb(request)
		return scanRepeated
	case request.opts.Repeat:
		job.next = request
		return scanRepeated
	}
	return scanSkipped
}

// enqueue puts a request that has a job in the queue, unless the scanner is
// stopped first.
func (s *Scanner) enqueue(request *scanRequest) {
	stopped := s.work.Context()
	if stopped.Err() == nil {
		select {
		case s.queue <- request:
			return
		case <-stopped.Done(): // nobody takes from the queue any more, and it can be full
		}
	}
	s.removeJob(request.repoID)
}

// processQueue drains the scan queue one item at a time, until ctx ends or the
// queue is closed.
// It recovers from panics to prevent the daemon from crashing.
func (s *Scanner) processQueue(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req, open := <-s.queue:
			if !open || ctx.Err() != nil {
				return
			}
			s.runScan(ctx, req)
		}
	}
}

// runScan executes a single scan request with panic recovery.
func (s *Scanner) runScan(ctx context.Context, request *scanRequest) {
	req := s.begin(request)
	defer func() {
		if r := recover(); r != nil {
			s.log("PANIC in security scan for %s: %v\n%s", req.repoID, r, debug.Stack())
			// Best-effort: persist a failed result so the UI can show the error.
			func() {
				defer func() { _ = recover() }()
				_, _ = s.saveFailedResult(req.repoID, req.repoPath, req.branch, time.Now(),
					fmt.Sprintf("internal error (panic): %v", r), "")
			}()
		}
	}()
	_, _ = s.Scan(ctx, req.repoID, req.repoPath, req.branch, req.opts)
}

// begin returns what a queued scan is to do. From then on it is running, and a
// newer request no longer joins it.
func (s *Scanner) begin(request *scanRequest) scanRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, exists := s.running[request.repoID]; exists {
		job.begun = true
	}
	return *request
}

// ensureJob registers a running job if one does not already exist, for a scan
// that did not come from the queue.
func (s *Scanner) ensureJob(repoID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.running[repoID]; !exists {
		s.running[repoID] = &scanJob{status: StatusBuilding, startedAt: time.Now(), begun: true}
	}
}

// removeJob ends the job of a repository. The scan that was to follow takes its
// place at once, so that a request that comes now joins that one.
func (s *Scanner) removeJob(repoID string) {
	next := s.replaceJob(repoID)
	if next == nil {
		return
	}
	// Not here: the queue can be full, and this can be what empties it.
	if !s.work.Go(func(context.Context) { s.enqueue(next) }) {
		s.replaceJob(repoID)
	}
}

// replaceJob puts the job that was to follow in the place of the one that ended,
// and returns its request, or nil if there was none.
func (s *Scanner) replaceJob(repoID string) (next *scanRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, exists := s.running[repoID]
	if !exists || job.next == nil {
		delete(s.running, repoID)
		return nil
	}
	s.running[repoID] = newScanJob(job.next)
	return job.next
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
