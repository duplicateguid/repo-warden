package server

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
)

const (
	// dailyScanFirstLook is how long after its start the daily scan first looks
	// for repositories that are due, and dailyScanEvery how long after one look
	// it takes the next.
	dailyScanFirstLook = time.Minute
	dailyScanEvery     = time.Hour
	// dailyScanAge is how old a stored scan result is when it is due for another.
	dailyScanAge = 24 * time.Hour
)

// backgroundScanner is what the daily scan needs of a security.Scanner.
type backgroundScanner interface {
	Status(repoID string) security.ScanStatus
	ScanBackground(repoID, repoPath, branch string, opts security.ScanOptions) (ended <-chan struct{})
}

// dueRepo is a repository that is due for a scan.
type dueRepo struct {
	path      string
	scannedAt time.Time // zero if it has no stored result
}

// StartDailyScan has the server scan the tracked repositories whose last scan is
// more than a day old, or that have none, while daily_scan is on. It looks for
// them shortly after the start and then every hour, and queues one background
// scan at a time, the oldest first, until the server is stopped.
func (s *Server) StartDailyScan() {
	s.startBG(func(ctx context.Context) {
		s.runDailyScan(ctx, s.securityScanner, dailyScanFirstLook, dailyScanEvery)
	})
}

// runDailyScan looks for due repositories after first, and then again every
// time that every has passed since the last look ended, until ctx ends.
func (s *Server) runDailyScan(ctx context.Context, scanner backgroundScanner, first, every time.Duration) {
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.scanDueRepos(ctx, scanner)
		timer.Reset(every)
	}
}

// scanDueRepos scans the repositories that are due now, one after another.
func (s *Server) scanDueRepos(ctx context.Context, scanner backgroundScanner) {
	if !s.dailyScanOn(ctx) {
		return
	}
	for _, repoPath := range s.dueRepos() {
		// Scans take long: the setting can have changed since the last one.
		if !s.dailyScanOn(ctx) {
			return
		}
		s.scanIfStillDue(ctx, scanner, repoPath)
	}
}

// dailyScanOn reports whether the daily scan may queue a scan now: daily_scan is
// on, and the server is neither stopped nor about to be.
func (s *Server) dailyScanOn(ctx context.Context) (on bool) {
	if ctx.Err() != nil || s.draining.Load() {
		return false
	}
	s.reloadConfigIfChanged()
	s.readConfig(func() { on = s.cfg.DailyScan })
	return on
}

// dueRepos returns the tracked repositories that are due for a scan: those never
// scanned first, then by the age of their last scan, the oldest first.
func (s *Server) dueRepos() []string {
	var due []dueRepo
	for _, repoPath := range s.RepoPaths() {
		if scannedAt, ok := s.scanDue(git.PathToID(repoPath)); ok {
			due = append(due, dueRepo{path: repoPath, scannedAt: scannedAt})
		}
	}
	slices.SortStableFunc(due, func(a, b dueRepo) int { return a.scannedAt.Compare(b.scannedAt) })

	paths := make([]string, len(due))
	for i, repo := range due {
		paths[i] = repo.path
	}
	return paths
}

// scanDue reports whether the repository is due for a scan, and when its stored
// result is from. A failed scan counts as one: it is not tried again for a day.
// A result that cannot be read is due, so that a scan replaces it.
func (s *Server) scanDue(repoID string) (scannedAt time.Time, due bool) {
	result, err := s.securityStore.Get(repoID)
	if err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "%s Daily scan: %v\n", time.Now().Format(logTimeLayout), err)
		return time.Time{}, true
	}
	if result == nil {
		return time.Time{}, true
	}
	return result.ScannedAt, time.Since(result.ScannedAt) > dailyScanAge
}

// scanIfStillDue scans a repository in the background and waits for that to end,
// or for ctx to. It does nothing if the repository is no longer tracked or due,
// or has a scan queued or running already. Nor does it if the directory is not
// there, as one on a drive that is not mounted, or if an agent is at work on a
// rebase in it: its last result stays.
func (s *Server) scanIfStillDue(ctx context.Context, scanner backgroundScanner, repoPath string) {
	repoID := git.PathToID(repoPath)
	if _, due := s.scanDue(repoID); !due || !slices.Contains(s.RepoPaths(), repoPath) || !isExistingDir(repoPath) || s.agentAt(repoPath) {
		return
	}
	switch scanner.Status(repoID) {
	case security.StatusBuilding, security.StatusScanning:
		return
	case security.StatusIdle, security.StatusComplete, security.StatusFailed:
	}

	branch := currentBranch(ctx, repoPath)
	if ctx.Err() != nil {
		return
	}
	_, _ = fmt.Fprintf(s.logWriter, "%s Daily scan: queuing %s (branch: %s)\n",
		time.Now().Format(logTimeLayout), filepath.Base(repoPath), branch)
	ended := scanner.ScanBackground(repoID, repoPath, branch,
		security.ScanOptions{HasGolem: s.repoHasGolem(repoPath)})
	select {
	case <-ended:
	case <-ctx.Done():
	}
}
