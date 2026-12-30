package security

import (
	"fmt"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/platform"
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
	// Background is for a scan that nobody waits for. It is run only while no
	// other scan waits, and while it runs, a scan of any repository that is not
	// one stops it, saving nothing, and has it queued again. A scan that is asked
	// for both ways is not a background one. It notifies only when it finds more
	// vulnerabilities than the last completed scan did; otherwise its events are
	// silent. Its commands run at low priority where the platform has that.
	Background bool
}

// Scanner manages background security scans for repositories.
type Scanner struct {
	store    *Store
	mu       sync.Mutex
	running  map[string]*scanJob
	log      func(format string, args ...any)
	eventBus *notification.EventBus
	work     *background.Group // runs the queue; its context ends the scans
	// capabilities says whether a background scan can run at low priority.
	capabilities platform.Capabilities

	// The queue has two lanes, and runs one scan at a time. Both are guarded by mu.
	first      []*scanRequest // what the user and syncs asked for
	background []*scanRequest // taken only while first is empty
	wake       chan struct{}  // holds a token when a lane may have gained a request

	buildTimeout time.Duration
	scanTimeout  time.Duration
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
		work:    background.NewGroup(),
		wake:    make(chan struct{}, 1),

		capabilities: platform.Current(),

		buildTimeout: defaultBuildTimeout,
		scanTimeout:  defaultScanTimeout,
	}
	sc.work.Go(sc.processQueue)
	return sc
}

// Stop stops the scan that is running, drops those that are queued and starts no
// more. It does not wait: the channel it returns is closed once the scan has
// ended. The scan is recorded as failed, unless it is a background one: nothing
// of that is saved or published, so the last result stays.
func (s *Scanner) Stop() (ended <-chan struct{}) {
	s.work.Stop(errRestarting)
	s.dropQueued()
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
	defer s.mu.Unlock()
	if job, ok := s.running[repoID]; ok {
		job.stop(nil)
	}
}

// publishScanEvent publishes what a scan came to, having found that many
// vulnerabilities. It is silent for a background scan that found no more than
// the last completed scan.
func (s *Scanner) publishScanEvent(bus *notification.EventBus, found int, event notification.Notification) {
	s.mu.Lock()
	job, ok := s.running[event.RepoID]
	event.Silent = ok && job.quiet(found)
	s.mu.Unlock()

	notification.PublishIfBus(bus, event)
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
	s.publishScanEvent(bus, result.Summary.Total, notification.New(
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
	s.publishScanEvent(bus, 0, notification.New(
		notification.EventSecurityScanFailed,
		notification.SeverityError,
		fmt.Sprintf("Security scan failed for %s", repoName),
		notification.WithDetail(errMsg),
		notification.WithRepoID(repoID),
		notification.WithMetadata("tab", securityName),
	))
}
