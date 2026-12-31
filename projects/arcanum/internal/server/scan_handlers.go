package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/scanner"
	"udit.ca/arcanum/internal/security"
)

// followSyncs does what is due after syncs, in the background: it detects the
// ecosystems of the repositories in detect again, and then scans those in
// changed, the ones in which a sync changed something. A repository that did not
// change is not scanned, whatever its last scan came to.
func (s *Server) followSyncs(detect, changed []string) {
	s.detectEcosystemsAsync(detect, func(ctx context.Context) { s.scanChanged(ctx, changed) })
}

// detectEcosystemsAsync runs ecosystem detection for repoPaths in a background
// goroutine, persists the results to config and then calls next, unless the
// server is stopped first.
func (s *Server) detectEcosystemsAsync(repoPaths []string, next func(ctx context.Context)) {
	s.startBG(func(ctx context.Context) {
		defer func() {
			if r := recover(); r != nil {
				_, _ = fmt.Fprintf(s.logWriter, "%s PANIC in ecosystem detection: %v\n",
					time.Now().Format(logTimeLayout), r)
			}
		}()
		if ctx.Err() != nil {
			return
		}
		_, _ = fmt.Fprintf(s.logWriter, "%s Ecosystem detection: starting for %d repos\n",
			time.Now().Format(logTimeLayout), len(repoPaths))

		// Detection walks every repo on disk, so it runs outside the config
		// lock; only the resulting mutation is taken under it.
		detected := make(map[string]git.EcosystemResult, len(repoPaths))
		for _, repoPath := range repoPaths {
			if ctx.Err() != nil {
				return // the server is stopping
			}
			detected[repoPath] = git.DetectEcosystemsDeep(repoPath)
		}
		changed := false
		saveErr := s.updateConfigIf(func() bool {
			for repoPath, result := range detected {
				if s.cfg.SetRepoEcosystems(repoPath, result.Tags, result.Paths) {
					changed = true
				}
			}
			return changed
		})
		if saveErr != nil {
			_, _ = fmt.Fprintf(s.logWriter, "%s Ecosystem detection: save failed: %v\n",
				time.Now().Format(logTimeLayout), saveErr)
		}

		_, _ = fmt.Fprintf(s.logWriter, "%s Ecosystem detection: complete for %d repos (changed=%v)\n",
			time.Now().Format(logTimeLayout), len(repoPaths), changed)

		// Ecosystem detection is background housekeeping the user never acts
		// on, so it is broadcast as a silent signal rather than a notification:
		// the UI needs to know repo tags moved, the user does not.
		notification.PublishIfBus(s.eventBus, notification.New(
			notification.EventEcosystemComplete,
			notification.SeverityInfo,
			fmt.Sprintf("Ecosystem detection complete for %d repos", len(repoPaths)),
			notification.AsSilent(),
		))

		next(ctx)
	})
}

// scanChanged queues a scan of each of repoPaths, which a sync has changed. Their
// SBOMs are of the code before, so those are built again.
func (s *Server) scanChanged(ctx context.Context, repoPaths []string) {
	for _, repoPath := range repoPaths {
		s.queueScan(ctx, repoPath, "changed by a sync", security.ScanOptions{Rebuild: true, Repeat: true})
	}
}

// scanUnscanned queues a scan of those of repoPaths that have never been scanned,
// or whose last scan failed. SBOMs that are there already are used.
func (s *Server) scanUnscanned(ctx context.Context, repoPaths []string) {
	for _, repoPath := range repoPaths {
		switch s.securityScanner.Status(git.PathToID(repoPath)) {
		case security.StatusIdle:
			s.queueScan(ctx, repoPath, "first scan", security.ScanOptions{})
		case security.StatusFailed:
			s.queueScan(ctx, repoPath, "retry after failure", security.ScanOptions{})
		case security.StatusBuilding, security.StatusScanning, security.StatusComplete:
		}
	}
}

// queueScan queues a scan of one repository, and logs why.
func (s *Server) queueScan(ctx context.Context, repoPath, reason string, opts security.ScanOptions) {
	branch := currentBranch(ctx, repoPath)
	_, _ = fmt.Fprintf(s.logWriter, "%s Security scan: queuing %s (branch: %s, reason: %s)\n",
		time.Now().Format(logTimeLayout), filepath.Base(repoPath), branch, reason)
	opts.HasGolem = s.repoHasGolem(repoPath)
	s.securityScanner.ScanAsync(git.PathToID(repoPath), repoPath, branch, opts)
}

// currentBranch returns the current git branch for a repo path.
func currentBranch(ctx context.Context, repoPath string) string {
	branch, err := git.GetCurrentBranch(ctx, repoPath)
	if err != nil {
		return "unknown"
	}
	return branch
}

// scanResponse is the JSON payload for POST /api/scan.
type scanResponse struct {
	Found   int      `json:"found"`
	Added   int      `json:"added"`
	Removed int      `json:"removed"`
	Repos   []string `json:"repos"`
	// Missing are the registered scan roots that no longer exist on disk and
	// were skipped.
	Missing []string `json:"missing"`
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	// Body is optional — empty body means scan all registered roots.
	_ = json.NewDecoder(r.Body).Decode(&req)
	// The path never went through a shell, so expand "~" here. The result is
	// absolute and cleaned. Any existing directory may be scanned.
	explicit := config.ExpandPath(req.Path)
	if explicit != "" && (!filepath.IsAbs(explicit) || !isExistingDir(explicit)) {
		writeJSON(w, http.StatusBadRequest, errorBody(errScanPathPrefix+explicit))
		return
	}

	s.reloadConfigIfChanged()
	scanPaths := s.scanTargets(explicit)
	if len(scanPaths) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody(errNoScanRoots))
		return
	}

	found, err := s.collectRepos(scanPaths)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if rejection := scanRejection(explicit, scanPaths, found.missing); rejection != "" {
		writeJSON(w, http.StatusBadRequest, errorBody(rejection))
		return
	}

	added, removed, err := s.registerScanResults(found, explicit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}
	s.requestInstructions(s.RepoPaths())

	writeJSON(w, http.StatusOK, scanResponse{
		Found:   len(found.repos),
		Added:   added,
		Removed: removed,
		Repos:   found.repos,
		Missing: found.missing,
	})

	// No sync happened, so only repositories without a scan get one.
	s.detectEcosystemsAsync(found.repos, func(ctx context.Context) { s.scanUnscanned(ctx, found.repos) })
}

// scanRejection returns the reason a scan must be refused outright, or "" when
// it can be registered. An explicitly requested path that is unavailable is
// always an error: silently registering it would leave a dead scan root behind
// (a typo such as /home/Git for /home/me/Git). A rescan of the registered
// roots only fails when none of them could be read; a partial result is
// reported through the response's "missing" list instead.
func scanRejection(explicit string, scanPaths, missing []string) string {
	if len(missing) == 0 {
		return ""
	}
	if explicit != "" {
		return errScanPathPrefix + explicit
	}
	if len(missing) == len(scanPaths) {
		return "none of the configured scan roots exist: " + strings.Join(missing, ", ")
	}
	return ""
}

// scanTargets resolves which roots a scan covers: the explicitly requested path
// when one was given, otherwise every registered scan root. An empty result
// means there is nothing to scan.
func (s *Server) scanTargets(explicit string) []string {
	if explicit != "" {
		return []string{explicit}
	}
	var roots []string
	s.readConfig(func() { roots = append(roots, s.cfg.ScanRoots...) })
	return roots
}

// scanOutcome is what walking a set of scan targets produced.
type scanOutcome struct {
	repos   []string // every repo found, across all readable targets
	scanned []string // targets that were walked successfully
	missing []string // targets that do not exist or are not directories
}

// collectRepos walks every scan target and returns the repos found across all
// of them. An unavailable target is recorded rather than fatal, so one dead
// root cannot block rescanning the others; any other failure aborts so a
// partial result is never registered.
func (s *Server) collectRepos(scanPaths []string) (scanOutcome, error) {
	out := scanOutcome{repos: []string{}, missing: []string{}}
	for _, sp := range scanPaths {
		repos, err := s.scanner.Scan(sp)
		if errors.Is(err, scanner.ErrRootUnavailable) {
			out.missing = append(out.missing, sp)
			continue
		}
		if err != nil {
			return scanOutcome{}, err
		}
		out.scanned = append(out.scanned, sp)
		out.repos = append(out.repos, repos...)
	}
	return out, nil
}

// registerScanResults records the scan outcome in one config critical section:
// new repos are added, repos that vanished from under a scanned root are
// pruned, and an explicitly scanned path is remembered as a root. Roots that
// could not be read are never pruned against: "unavailable" is not "empty".
func (s *Server) registerScanResults(found scanOutcome, explicit string) (added, removed int, err error) {
	var pruned []string
	err = s.updateConfig(func() {
		for _, repoPath := range found.repos {
			if s.cfg.AddRepo(repoPath) {
				added++
			}
		}
		for _, sp := range found.scanned {
			pruned = append(pruned, s.cfg.PruneReposUnder(sp, found.repos)...)
		}
		if explicit != "" {
			s.cfg.AddScanRoot(explicit)
		}
	})
	if err == nil {
		s.syncStates.Forget(pruned...)
	}
	return added, len(pruned), err
}

// isExistingDir reports whether name is an existing directory.
func isExistingDir(name string) bool {
	fi, err := os.Stat(name)
	return err == nil && fi.IsDir()
}
