package security

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"
)

// errPreempted is why a background scan was stopped for one that cannot wait.
var errPreempted = errors.New("stopped to make way for another scan")

// scanJob is the scan of one repository: queued, or running.
type scanJob struct {
	status    ScanStatus
	startedAt time.Time
	// cancel ends the scan while it runs from the queue, and is nil otherwise.
	cancel context.CancelCauseFunc
	// request is what the scan was asked for. Until begun is set, the scan waits
	// for its turn and more can be asked of it.
	request *scanRequest
	begun   bool
	// next is the scan to queue once this one has ended, if any.
	next *scanRequest
	// preempted is set when this background scan is stopped to make way, and
	// discarded when it then saved nothing, so that it has to run again. One that
	// the stop of the scanner cut off is discarded too, and does not run again.
	preempted, discarded bool
	// baseline is how many vulnerabilities the last completed scan had found when
	// this background scan began.
	baseline int
	// ended is closed once the repository has no scan left.
	ended chan struct{}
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
	opts.Background = opts.Background && r.opts.Background
	r.branch, r.opts = newer.branch, opts
}

func newScanJob(request *scanRequest) *scanJob {
	return &scanJob{status: StatusBuilding, startedAt: time.Now(), request: request, ended: make(chan struct{})}
}

// stop ends the scan of the job, if it runs from the queue and has not been
// stopped already.
func (j *scanJob) stop(cause error) {
	if j.cancel != nil {
		j.cancel(cause)
		j.cancel = nil
	}
}

// quiet reports whether a scan that found that many vulnerabilities is no news.
func (j *scanJob) quiet(found int) bool {
	return j.request != nil && j.request.opts.Background && found <= j.baseline
}

// followUp is what is left to queue once the scan of the job has ended: the scan
// that was to follow, or this one again if it was stopped to make way.
func (j *scanJob) followUp() *scanRequest {
	switch {
	case j.next != nil:
		return j.next
	case j.discarded:
		return j.request
	}
	return nil
}

// ScanAsync enqueues a security scan for a repo.
// Scans run one-at-a-time to avoid CPU saturation, those of
// ScanOptions.Background after all others.
// A scan of repoID that is still queued does what this one asks for as well. If
// one is running, the call is a no-op; but see ScanOptions.Repeat, and a running
// background scan is replaced by this one. It is a no-op too if the scanner was
// stopped.
func (s *Scanner) ScanAsync(repoID, repoPath, branch string, opts ScanOptions) {
	s.submit(&scanRequest{repoID: repoID, repoPath: repoPath, branch: branch, opts: opts})
}

// ScanBackground enqueues a scan as ScanAsync does with ScanOptions.Background
// set. The channel it returns is closed once repoID has no scan queued or
// running: this scan, or the one that does its work, has ended, or was dropped
// because the scanner stopped.
func (s *Scanner) ScanBackground(repoID, repoPath, branch string, opts ScanOptions) (ended <-chan struct{}) {
	opts.Background = true
	return s.submit(&scanRequest{repoID: repoID, repoPath: repoPath, branch: branch, opts: opts})
}

// What becomes of a request that does not get a job of its own.
const (
	scanRefused   = "refused"
	scanJoined    = "queued for %s, joining it"
	scanRepeated  = "running for %s, scanning it again after that"
	scanSkipped   = "running for %s, skipping"
	scanTakenOver = "running in the background for %s, scanning it again in front"
)

// submit queues request, and logs what becomes of it. It returns the ended
// channel of the job that has it.
func (s *Scanner) submit(request *scanRequest) (ended <-chan struct{}) {
	// Read before the request is queued: from then on it can change.
	repoID, branch := request.repoID, request.branch
	outcome, preempted, ended := s.add(request)
	if preempted != "" {
		s.log("stopping the background scan of %s to make way", preempted)
	}
	switch outcome {
	case scanRefused:
		s.log("not scanning %s: %v", repoID, errRestarting)
	case "":
		// A queued scan is not news — the completion is. Logging it is enough.
		s.log("queuing security scan for %s (branch: %s)", repoID, branch)
	default:
		s.log("scan already "+outcome, repoID)
	}
	return ended
}

// add registers request, unless the scanner is stopped, and stops a background
// scan that is in its way. preempted names the repository of that scan.
func (s *Scanner) add(request *scanRequest) (outcome, preempted string, ended <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.work.Context().Err() != nil {
		nothing := make(chan struct{})
		close(nothing)
		return scanRefused, "", nothing
	}
	if !request.opts.Background {
		preempted = s.preemptBackground()
	}
	outcome = s.register(request)
	return outcome, preempted, s.running[request.repoID].ended
}

// register makes request part of the job of its repository, and returns what
// becomes of it: "" if it has a job of its own, now queued. The caller holds mu.
func (s *Scanner) register(request *scanRequest) (outcome string) {
	job, exists := s.running[request.repoID]
	switch {
	case !exists:
		s.running[request.repoID] = newScanJob(request)
		s.push(request)
		return ""
	case !job.begun:
		s.join(job.request, request)
		return scanJoined
	case job.next != nil:
		job.next.absorb(request)
		return scanRepeated
	case job.request.opts.Background && !request.opts.Background:
		// The background scan is being stopped. This one does its work too.
		taken := *job.request
		taken.absorb(request)
		job.next = &taken
		return scanTakenOver
	case request.opts.Repeat:
		job.next = request
		return scanRepeated
	}
	return scanSkipped
}

// join has a queued request do what newer asks for as well, and moves it to the
// first lane if newer cannot wait. The caller holds mu.
func (s *Scanner) join(queued, newer *scanRequest) {
	wasBackground := queued.opts.Background
	queued.absorb(newer)
	if wasBackground && !queued.opts.Background {
		s.background = slices.DeleteFunc(s.background, func(r *scanRequest) bool { return r == queued })
		s.push(queued)
	}
}

// push puts a request at the end of its lane. The caller holds mu.
func (s *Scanner) push(request *scanRequest) {
	if request.opts.Background {
		s.background = append(s.background, request)
	} else {
		s.first = append(s.first, request)
	}
	select {
	case s.wake <- struct{}{}:
	default: // the queue has not yet taken the last token, and will look again
	}
}

// preemptBackground stops the background scan that is running, if there is one,
// and returns its repository. The caller holds mu.
func (s *Scanner) preemptBackground() (repoID string) {
	for id, job := range s.running {
		if job.cancel != nil && job.request.opts.Background {
			job.preempted = true
			job.stop(errPreempted)
			repoID = id
		}
	}
	return repoID
}

// discard reports whether nothing is to be saved or published of the running
// scan of repoID, which has not completed: it was stopped to make way, and its
// job is queued again when it ends, or it is a background scan and the service
// is ending.
func (s *Scanner) discard(repoID string) bool {
	restarting := errors.Is(context.Cause(s.work.Context()), errRestarting)
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.running[repoID]
	if !ok {
		return false
	}
	job.discarded = job.preempted || restarting && job.request.opts.Background
	return job.discarded
}

// dropQueued ends the jobs of the scans that have not begun. It is for a stop.
func (s *Scanner) dropQueued() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for repoID, job := range s.running {
		if !job.begun {
			delete(s.running, repoID)
			close(job.ended)
		}
	}
	s.first, s.background = nil, nil
}

// processQueue runs the queued scans one at a time, until ctx ends.
// It recovers from panics to prevent the daemon from crashing.
func (s *Scanner) processQueue(ctx context.Context) {
	for ctx.Err() == nil {
		run, ok := s.take(ctx)
		if !ok {
			select {
			case <-ctx.Done():
			case <-s.wake:
			}
			continue
		}
		s.runScan(run.ctx, run.request)
		run.cancel(nil)
	}
}

// scanRun is a scan that has been taken from the queue.
type scanRun struct {
	request scanRequest
	// ctx is the context of the scan, and cancel ends it.
	ctx    context.Context
	cancel context.CancelCauseFunc
}

// take removes the next request from the lanes, the first lane before the other,
// and marks its job as running. ok is false if there is nothing to do.
func (s *Scanner) take(ctx context.Context) (run scanRun, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lane := &s.first
	if len(*lane) == 0 {
		lane = &s.background
	}
	if len(*lane) == 0 || ctx.Err() != nil {
		return scanRun{}, false
	}
	run.request = *(*lane)[0]
	*lane = (*lane)[1:]

	run.ctx, run.cancel = context.WithCancelCause(ctx)
	if job, exists := s.running[run.request.repoID]; exists {
		job.begun, job.cancel = true, run.cancel
	}
	return run, true
}

// runScan executes a single scan request with panic recovery.
func (s *Scanner) runScan(ctx context.Context, req scanRequest) {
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
	if req.opts.Background {
		s.noteBaseline(req.repoID)
	}
	_, _ = s.Scan(ctx, req.repoID, req.repoPath, req.branch, req.opts)
}

// noteBaseline remembers what the last completed scan of repoID found, which a
// background scan has to find more than to be news.
func (s *Scanner) noteBaseline(repoID string) {
	baseline := s.lastCompletedTotal(repoID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.running[repoID]; ok {
		job.baseline = baseline
	}
}

// ensureJob registers a running job if one does not already exist, for a scan
// that did not come from the queue.
func (s *Scanner) ensureJob(repoID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.running[repoID]; !exists {
		job := newScanJob(&scanRequest{repoID: repoID})
		job.begun = true
		s.running[repoID] = job
	}
}

// removeJob ends the job of a repository, or queues what is left of it. That is
// done at once, so that a request that comes now joins it. Nothing is queued once
// the scanner is stopped.
func (s *Scanner) removeJob(repoID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.running[repoID]
	if !ok {
		return
	}
	request := job.followUp()
	if request == nil || s.work.Context().Err() != nil {
		delete(s.running, repoID)
		close(job.ended)
		return
	}
	following := newScanJob(request)
	following.ended = job.ended
	s.running[repoID] = following
	s.push(request)
}

// setJobStatus updates the status field of a running job.
func (s *Scanner) setJobStatus(repoID string, status ScanStatus) {
	s.mu.Lock()
	if job, ok := s.running[repoID]; ok {
		job.status = status
	}
	s.mu.Unlock()
}
