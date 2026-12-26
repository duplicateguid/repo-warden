package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/scanner"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/session"
	"udit.ca/arcanum/internal/terminal"
	"udit.ca/arcanum/internal/updater"
	"udit.ca/arcanum/internal/usage"
)

const (
	errRepoNotFound     = "repository not found"
	errSaveFailed       = "failed to save config"
	errNoScanRoots      = "no scan roots configured — add one in Settings or run 'arc scan <path>'"
	errScanPathPrefix   = "scan path does not exist or is not a directory: "
	errInvalidJSON      = "invalid JSON"
	errGHNotFound       = "gh CLI not found"
	errZellijNotFound   = "zellij not found"
	errNoZellijSessions = "no active zellij sessions"
	errReadRepoState    = "reading the repository state failed: "
)

var (
	fetchReleaseBody = updater.FetchReleaseBody
	forceUpdate      = updater.ForceUpdate
)

func errorBody(msg string) map[string]string {
	return map[string]string{"error": msg}
}

// GitService abstracts git operations for testability.
type GitService interface {
	GetRepoInfo(repoPath string) (*git.RepoInfo, error)
	Fetch(repoPath string) error
	Pull(repoPath string) error
	AmendAndPush(repoPath string, message string, push bool) error
	GetLastCommitMessage(repoPath string) (string, error)
	SyncRepo(repoPath string) (*git.SyncResult, error)
	ListWorktrees(repoPath string) ([]git.WorktreeInfo, error)
	RemoveWorktree(repoPath, worktreePath string, force bool) error
	PruneStaleWorktrees(repoPath string) error
}

// Scanner abstracts directory scanning for testability.
type Scanner interface {
	Scan(root string) ([]string, error)
}

// ConfigSaver persists config changes.
type ConfigSaver func(*config.Config) error

type defaultGitService struct{}

func (defaultGitService) GetRepoInfo(repoPath string) (*git.RepoInfo, error) {
	return git.GetRepoInfo(repoPath)
}

func (defaultGitService) Fetch(repoPath string) error {
	return git.Fetch(repoPath)
}

func (defaultGitService) Pull(repoPath string) error {
	return git.Pull(repoPath)
}

func (defaultGitService) AmendAndPush(repoPath string, message string, push bool) error {
	return git.AmendAndPush(repoPath, message, push)
}

func (defaultGitService) GetLastCommitMessage(repoPath string) (string, error) {
	return git.GetLastCommitMessage(repoPath)
}

func (defaultGitService) SyncRepo(repoPath string) (*git.SyncResult, error) {
	return git.SyncRepo(repoPath)
}

func (defaultGitService) ListWorktrees(repoPath string) ([]git.WorktreeInfo, error) {
	return git.ListWorktrees(repoPath)
}

func (defaultGitService) RemoveWorktree(repoPath, worktreePath string, force bool) error {
	return git.RemoveWorktree(repoPath, worktreePath, force)
}

func (defaultGitService) PruneStaleWorktrees(repoPath string) error {
	return git.PruneStaleWorktrees(repoPath)
}

type defaultScanService struct{}

func (defaultScanService) Scan(root string) ([]string, error) {
	return scanner.Scan(root)
}

type Server struct {
	cfg     *config.Config
	router  chi.Router
	git     GitService
	scanner Scanner
	save    ConfigSaver
	// httpClient is the outbound HTTP client for upstream proxy requests;
	// defaults to http.DefaultClient, overridable in tests.
	httpClient       *http.Client
	logWriter        io.Writer
	version          string
	scheduler        *scheduler.Scheduler
	runeManager      *plugin.Manager
	aspectManager    *plugin.AspectManager
	sessions         *session.Store
	terminals        *terminal.Manager
	docs             *docserver.Manager
	usage            *usage.Store
	zellijReapMinAge time.Duration // min orphan age before reaping (0 => default)

	// Security
	authToken      string
	allowedOrigins []string
	// onUpdateApplied runs after the update endpoint replaced the binary.
	onUpdateApplied func(tag string)
	hostsPinned     bool
	wsUpgrader      websocket.Upgrader
	limiter         *CommandLimiter

	// bgWG tracks fire-and-forget background goroutines (e.g. session
	// persistence) so Close can wait for them to finish, preventing writes to
	// storage directories after shutdown.
	bgWG      sync.WaitGroup
	bgMu      sync.Mutex
	bgClosing bool

	// Security scanning
	securityStore   *security.Store
	securityScanner *security.Scanner
	securityFixer   *security.Fixer

	// copilotModels discovers the model catalogue of the installed Copilot CLI.
	copilotModels *copilotmodels.Lister

	// Event bus for notifications
	eventBus      *notification.EventBus
	notifStore    *notification.Store
	notifHub      *notification.Hub
	notifDigester *notification.Digester

	// cfgMu serializes mutation and persistence of cfg so a background
	// correction (such as the Copilot fix model auto-fix) cannot interleave
	// with a PUT /config save and lose one of the two writes.
	cfgMu sync.Mutex
	// cfgSource reloads config.yaml when another process (the `arc` CLI) has
	// rewritten it. Nil in tests, where the config lives only in memory.
	cfgSource *configSource

	// familiars holds the agent session watcher and the worktree cache.
	familiars *familiarService

	// PR cache
	prCache      []prItem
	prCacheTime  time.Time
	prCacheMu    sync.RWMutex
	prRefreshing bool
}

// ServerOption configures optional overrides for New.
type ServerOption func(*Server)

// WithAuthToken sets the authentication token for the server.
func WithAuthToken(token string) ServerOption {
	return func(s *Server) { s.authToken = token }
}

// WithAllowedOrigins sets the origins accepted by CORS, by the WebSocket
// endpoints and, by host, by the Host check.
func WithAllowedOrigins(origins []string) ServerOption {
	return func(s *Server) { s.allowedOrigins = origins }
}

// WithHostsPinned states that the hosts file of the machine the browser runs on
// maps the dashboard hostname to loopback, so the bare name may be trusted over
// plain HTTP.
func WithHostsPinned(pinned bool) ServerOption {
	return func(s *Server) { s.hostsPinned = pinned }
}

// SetUpdateApplied registers what runs once the update endpoint has replaced
// the binary, with the new version's tag. The daemon uses it to restart itself,
// since the running process keeps serving the old binary until then.
func (s *Server) SetUpdateApplied(fn func(tag string)) {
	s.onUpdateApplied = fn
}

// SetEventBus sets the event bus for publishing notifications.
func (s *Server) SetEventBus(bus *notification.EventBus) {
	s.eventBus = bus
}

// EventBus returns the server's event bus, if set.
func (s *Server) EventBus() *notification.EventBus {
	return s.eventBus
}

func New(cfg *config.Config, logWriter io.Writer, version string, opts ...ServerOption) *Server {
	if logWriter == nil {
		logWriter = os.Stderr
	}
	if version == "" {
		version = "dev"
	}
	aspectsDir := config.AspectsDir()
	// Ensure core aspects are written to disk before discovery.
	if err := codex.EnsureCoreAspects(aspectsDir); err != nil {
		_, _ = fmt.Fprintf(logWriter, "WARNING: failed to ensure core aspects: %v\n", err)
	}
	runesDir := config.RunesDir()
	// Ensure core runes are written to disk before discovery.
	if err := codex.EnsureCoreRunes(runesDir); err != nil {
		_, _ = fmt.Fprintf(logWriter, "WARNING: failed to ensure core runes: %v\n", err)
	}
	s := &Server{
		cfg:           cfg,
		git:           defaultGitService{},
		scanner:       defaultScanService{},
		save:          config.Save,
		cfgSource:     newConfigSource(config.Reload, config.ModTime),
		httpClient:    http.DefaultClient,
		logWriter:     logWriter,
		version:       version,
		runeManager:   plugin.NewManager(runesDir),
		aspectManager: plugin.NewAspectManager(aspectsDir),
		sessions:      session.NewStore(cfg.MaxSessionSizeMB),
		limiter:       NewCommandLimiter(3, 10),
		terminals:     terminal.NewManager(30 * time.Minute),
		docs:          docserver.NewManager(),
		usage:         usage.NewStore(config.ConfigDir()),
	}
	secStore := security.NewStore()
	secScanner := security.NewScanner(secStore, func(format string, args ...any) {
		_, _ = fmt.Fprintf(logWriter, "security: "+format+"\n", args...)
	})
	s.securityStore = secStore
	s.securityScanner = secScanner
	s.securityFixer = security.NewFixer(secScanner, secStore, func(format string, args ...any) {
		_, _ = fmt.Fprintf(logWriter, "security-fix: "+format+"\n", args...)
	})
	s.notifStore = notification.NewStore(config.ConfigDir())
	// Must precede migrateRepoState: notifications carry repository IDs that
	// the migration rewrites, and the store has to exist for that to happen.
	s.migrateRepoState()
	s.copilotModels = copilotmodels.NewLister()
	s.securityFixer.SetAgentProvider(s.resolveFixAgent)
	s.securityFixer.RecoverStaleFixes()

	// Notification system: event bus → store (persistence) + hub (push)
	bus := notification.NewEventBus()
	s.eventBus = bus
	s.notifStore.SubscribeToBus(bus)
	s.notifHub = notification.NewHub()
	s.notifHub.SubscribeToBusWithPreferences(bus, s.notificationPrefs)
	go s.notifHub.Run(context.Background())
	s.notifDigester = notification.NewDigester(bus, s.notificationPrefs)
	s.notifDigester.Start()

	// Wire event bus to security subsystems so they emit notifications.
	s.securityScanner.SetEventBus(bus)
	s.securityFixer.SetEventBus(bus)
	s.initFamiliars(defaultSessionSource(s.logf), s.triggerPRRefresh)

	for _, o := range opts {
		o(s)
	}
	s.setupRoutes()
	return s
}

// NewWithDeps creates a server with injected dependencies (used in tests).
func NewWithDeps(cfg *config.Config, gitSvc GitService, scanSvc Scanner, saver ConfigSaver, opts ...TestOption) *Server {
	to := testOptions{
		version: "dev",
	}
	for _, o := range opts {
		o(&to)
	}
	// Recorded before the defaults are filled in below: once runeDir falls back
	// to the real runes directory it is indistinguishable from an override, and
	// the migration gate further down depends on telling those apart.
	isolated := to.sessionDir != "" && to.securityDir != "" && to.runeDir != ""
	if to.runeDir == "" {
		to.runeDir = config.RunesDir()
	}
	if to.aspectDir == "" {
		to.aspectDir = config.AspectsDir()
	}
	sessions := session.NewStore(cfg.MaxSessionSizeMB)
	if to.sessionDir != "" {
		sessions = session.NewStoreWithDir(to.sessionDir, cfg.MaxSessionSizeMB)
	}
	s := &Server{
		cfg:           cfg,
		git:           gitSvc,
		scanner:       scanSvc,
		save:          saver,
		httpClient:    http.DefaultClient,
		logWriter:     os.Stderr,
		version:       to.version,
		runeManager:   plugin.NewManager(to.runeDir),
		aspectManager: plugin.NewAspectManager(to.aspectDir),
		sessions:      sessions,
		limiter:       NewCommandLimiter(3, 10),
		authToken:     to.authToken,
		terminals:     to.terminals,
		docs:          docserver.NewManager(),
		usage:         usage.NewStore(""),
	}
	var secStore *security.Store
	if to.securityDir != "" {
		secStore = security.NewStoreWithDir(to.securityDir)
	} else {
		secStore = security.NewStore()
	}
	s.securityStore = secStore
	s.securityScanner = security.NewScanner(secStore, nil)
	s.securityFixer = security.NewFixer(s.securityScanner, secStore, nil)
	s.securityFixer.RecoverStaleFixes()
	s.notifStore = notification.NewStore(to.runeDir) // reuse temp dir in tests
	// Must precede migrateRepoState, as in NewServer.
	//
	// The migration renames and deletes state files, and this constructor
	// defaults every store it touches to the developer's real config
	// directory. Running it unconditionally would let `go test` mutate live
	// state and couple tests to a shared filesystem.
	//
	// migrateRepoState is one transaction over all three stores, so every one
	// of them has to be isolated before it may run: a partial override would
	// simply relocate the damage to whichever store still points at the real
	// config directory. Production goes through NewServer, which always
	// migrates.
	if isolated {
		s.migrateRepoState()
	}

	// Notification system for tests
	bus := notification.NewEventBus()
	s.eventBus = bus
	s.notifStore.SubscribeToBus(bus)
	s.notifHub = notification.NewHub()
	s.notifHub.SubscribeToBusWithPreferences(bus, s.notificationPrefs)
	go s.notifHub.Run(context.Background())
	s.notifDigester = notification.NewDigester(bus, s.notificationPrefs)
	s.notifDigester.Start()

	// Wire event bus to security subsystems.
	s.securityScanner.SetEventBus(bus)
	s.securityFixer.SetEventBus(bus)
	if to.sessionSource == nil {
		// Never the developer's own registry.
		to.sessionSource = noSessions{}
	}
	s.initFamiliars(to.sessionSource, nil)

	s.setupRoutes()
	return s
}

// TestOption configures optional overrides for NewWithDeps.
type TestOption func(*testOptions)

type testOptions struct {
	runeDir     string
	aspectDir   string
	sessionDir  string
	securityDir string
	version     string
	authToken   string
	terminals   *terminal.Manager

	sessionSource familiar.Source
}

// WithPluginDirs overrides the rune and aspect directories (useful for test isolation).
func WithPluginDirs(runeDir, aspectDir string) TestOption {
	return func(o *testOptions) {
		o.runeDir = runeDir
		o.aspectDir = aspectDir
	}
}

// WithSessionDir overrides the session storage directory (useful for test isolation).
func WithSessionDir(dir string) TestOption {
	return func(o *testOptions) {
		o.sessionDir = dir
	}
}

// WithSecurityDir overrides the security store directory (useful for test isolation).
func WithSecurityDir(dir string) TestOption {
	return func(o *testOptions) {
		o.securityDir = dir
	}
}

// WithVersion overrides the version string reported by the server.
func WithVersion(v string) TestOption {
	return func(o *testOptions) {
		o.version = v
	}
}

// WithTestAuthToken sets the auth token for test servers.
func WithTestAuthToken(token string) TestOption {
	return func(o *testOptions) {
		o.authToken = token
	}
}

// WithTestTerminals sets the terminal manager for test servers.
func WithTestTerminals(m *terminal.Manager) TestOption {
	return func(o *testOptions) {
		o.terminals = m
	}
}

// WithTestSessionSource sets where test servers read agent sessions from. By
// default they have none.
func WithTestSessionSource(source familiar.Source) TestOption {
	return func(o *testOptions) {
		o.sessionSource = source
	}
}

// SetScheduler attaches a scheduler for auto-refresh functionality.
// If the server has an event bus, it is propagated to the scheduler.
func (s *Server) SetScheduler(sched *scheduler.Scheduler) {
	s.scheduler = sched
	if s.eventBus != nil {
		sched.SetEventBus(s.eventBus)
	}
}

// detectEcosystemsAsync runs ecosystem detection for allPaths in a background
// goroutine and persists the results to config. After detection completes it
// triggers security scans only for updatedPaths (repos whose branch changed).
func (s *Server) detectEcosystemsAsync(allPaths, updatedPaths []string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				_, _ = fmt.Fprintf(s.logWriter, "%s PANIC in ecosystem detection: %v\n",
					time.Now().Format(logTimeLayout), r)
			}
		}()
		_, _ = fmt.Fprintf(s.logWriter, "%s Ecosystem detection: starting for %d repos\n",
			time.Now().Format(logTimeLayout), len(allPaths))

		// Detection walks every repo on disk, so it runs outside the config
		// lock; only the resulting mutation is taken under it.
		detected := make(map[string]git.EcosystemResult, len(allPaths))
		for _, repoPath := range allPaths {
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
			time.Now().Format(logTimeLayout), len(allPaths), changed)

		// Ecosystem detection is background housekeeping the user never acts
		// on, so it is broadcast as a silent signal rather than a notification:
		// the UI needs to know repo tags moved, the user does not.
		notification.PublishIfBus(s.eventBus, notification.New(
			notification.EventEcosystemComplete,
			notification.SeverityInfo,
			fmt.Sprintf("Ecosystem detection complete for %d repos", len(allPaths)),
			notification.AsSilent(),
		))

		// Trigger security scans for updated repos or repos never scanned.
		s.triggerSecurityScans(updatedPaths, allPaths)
	}()
}

// triggerSecurityScans starts background security scans for repos that were
// updated (branch changed) or have never been scanned before.
func (s *Server) triggerSecurityScans(updatedPaths, allPaths []string) {
	updatedSet := make(map[string]bool, len(updatedPaths))
	for _, p := range updatedPaths {
		updatedSet[p] = true
	}

	triggered := 0
	for _, repoPath := range allPaths {
		repoID := git.PathToID(repoPath)
		wasUpdated := updatedSet[repoPath]
		scanStatus := s.securityScanner.Status(repoID)
		neverScanned := scanStatus == security.StatusIdle
		previouslyFailed := scanStatus == security.StatusFailed

		if !wasUpdated && !neverScanned && !previouslyFailed {
			continue
		}

		branch := currentBranch(repoPath)
		reason := "updated"
		if neverScanned {
			reason = "first scan"
		} else if previouslyFailed {
			reason = "retry after failure"
		}
		_, _ = fmt.Fprintf(s.logWriter, "%s Security scan: queuing %s (branch: %s, reason: %s)\n",
			time.Now().Format(logTimeLayout), filepath.Base(repoPath), branch, reason)
		// Rebuild only for repos the sync actually pulled changes for; repos
		// scanned for the first time or retried after a failure reuse
		// existing SBOMs unless they were also updated.
		s.securityScanner.ScanAsync(repoID, repoPath, branch, security.ScanOptions{HasGolem: s.repoHasGolem(repoPath), Rebuild: wasUpdated})
		triggered++
	}
	if triggered > 0 {
		_, _ = fmt.Fprintf(s.logWriter, "%s Security scan: triggered %d scans\n",
			time.Now().Format(logTimeLayout), triggered)
	}
}

// currentBranch returns the current git branch for a repo path.
func currentBranch(repoPath string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoPath
	out, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// Handler returns the HTTP handler (for testing with httptest).
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		_, _ = fmt.Fprintf(s.logWriter, "%s %s %s %s from %s - %d %s\n",
			time.Now().Format(logTimeLayout),
			r.Method, auth.RedactedRequestURI(r), r.Proto,
			r.RemoteAddr, ww.Status(),
			time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) setupRoutes() {
	devOrigin := auth.DevOrigin()
	if devOrigin != "" {
		_, _ = fmt.Fprintf(s.logWriter, "WARNING: %s is set: pages served at %s can read the auth token and open terminals\n",
			auth.DevOriginEnv, devOrigin)
	}
	origins := auth.UsableOrigins(s.allowedOrigins)
	if len(origins) != len(s.allowedOrigins) {
		_, _ = fmt.Fprintln(s.logWriter,
			"WARNING: ignoring empty or \"null\" entries in allowed_origins: any web page can send the null origin")
	}
	wsOrigins := append(slices.Clone(origins), devOrigin)
	s.wsUpgrader = websocket.Upgrader{CheckOrigin: auth.OriginChecker(wsOrigins...)}
	s.notifHub.SetAllowedOrigins(wsOrigins...)

	r := chi.NewRouter()
	r.Use(s.requestLogger)
	r.Use(middleware.Recoverer)
	r.Use(securityHeadersMiddleware)
	r.Use(auth.HostMiddleware(s.cfg.ListenAddress, s.hostsPinned, origins...))
	r.Use(corsMiddleware(origins, devOrigin))

	s.registerAPIRoutes(r)
	s.registerWebSocketRoutes(r)

	// Serve embedded frontend (added in embed_frontend step)
	s.serveFrontend(r)

	s.router = r
}

func (s *Server) registerAPIRoutes(r chi.Router) {
	r.Route("/api", func(r chi.Router) {
		// Health check is always accessible (exempt from auth)
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})

		// All other API routes in a sub-group with optional auth
		r.Group(func(r chi.Router) {
			if s.authToken != "" {
				r.Use(auth.AuthMiddleware(s.authToken))
			}

			r.Get("/repos", s.handleListRepos)
			r.Get("/repos/{id}/status", s.handleRepoStatus)
			r.Post("/repos/{id}/fetch", s.handleRepoFetch)
			r.Post("/repos/{id}/pull", s.handleRepoPull)
			r.Post("/repos/{id}/switch-to-ssh", s.handleSwitchToSSH)
			r.Post("/repos/{id}/refresh-branches", s.handleRepoRefreshBranches)
			r.Post("/repos/{id}/terminal", s.handleRepoTerminal)
			r.Post("/repos/{id}/amend", s.handleRepoAmend)
			r.Get("/repos/{id}/last-commit", s.handleRepoLastCommit)
			r.Get("/repos/{id}/pr", s.handleRepoPR)
			r.Post("/repos/{id}/sync", s.handleRepoSync)
			r.Get("/repos/{id}/worktrees", s.handleListWorktrees)
			r.Delete("/repos/{id}/worktrees", s.refreshingWorktrees(s.handleRemoveWorktree))
			r.Post("/repos/{id}/worktrees/prune", s.refreshingWorktrees(s.handlePruneWorktrees))
			r.Get(routeFamiliars, s.handleListFamiliars)
			r.Post(routeFamiliars+"/{sessionId}/resume", s.handleResumeFamiliar)
			r.Delete("/repos/{id}", s.handleDeleteRepo)
			r.Post("/repos/{id}/docs", s.handleStartDocs)
			r.Get("/docs", s.handleDocsStatus)
			r.Get("/stats", s.handleUsageReport)
			r.Post("/stats/events", s.handleUsageEvent)
			r.Delete("/stats", s.handleUsageReset)
			r.Get("/repos/{id}/golem-stats", s.handleGolemStats)
			r.Get("/repo-labels", s.handleListRepoLabels)
			r.Put("/repos/{id}/label", s.handleUpdateRepoLabel)
			r.Post("/repos/{id}/label/suggest", s.handleSuggestRepoLabel)
			r.Delete("/docs", s.handleStopDocs)
			r.Post("/sync", s.handleSyncAll)
			r.Post("/post-sync", s.handlePostSync)
			r.Post("/scan", s.handleScan)
			r.Get("/config", s.handleGetConfig)
			r.Put("/config", s.handleUpdateConfig)
			r.Get("/copilot/models", s.handleListCopilotModels)

			// PR management (cross-repo)
			r.Get("/prs", s.handleListPRs)
			r.Post("/prs/bulk-action", s.handleBulkPRAction)

			r.Get("/refresh-status", s.handleRefreshStatus)
			r.Post("/refresh", s.handleRefresh)
			r.Get("/version", s.handleVersion)
			r.Get("/version/changelog", s.handleVersionChangelog)
			r.Post("/update", s.handleForceUpdate)

			// Rune plugin management
			r.Get("/runes", s.handleListRunes)
			r.Post("/runes/install", s.handleInstallRune)
			r.Get("/runes/{name}", s.handleGetRune)
			r.Post("/runes/{name}/enable", s.handleEnableRune)
			r.Post("/runes/{name}/disable", s.handleDisableRune)
			r.Delete("/runes/{name}", s.handleRemoveRune)
			r.Post("/runes/{name}/update", s.handleUpdateRune)

			// Cantrip management
			r.Get("/cantrips", s.handleListCantrips)
			r.Post("/cantrips/add", s.handleAddCantrip)
			r.Post("/cantrips/availability", s.handleCantripAvailability)
			r.Post("/cantrips/{name}/check", s.handleCheckCantrip)
			r.Post("/cantrips/{name}/run", s.handleRunCantrip)
			r.Delete("/cantrips/{name}", s.handleRemoveCantrip)

			// Aspect plugin management
			r.Get("/aspects", s.handleListAspects)
			r.Post("/aspects/install", s.handleInstallAspect)
			r.Get("/aspects/{name}", s.handleGetAspect)
			r.Post("/aspects/{name}/enable", s.handleEnableAspect)
			r.Post("/aspects/{name}/disable", s.handleDisableAspect)
			r.Delete("/aspects/{name}", s.handleRemoveAspect)
			r.Post("/aspects/{name}/update", s.handleUpdateAspect)
			r.Get("/aspects/{name}/bundle", s.handleAspectBundle)
			r.Get("/aspects/{name}/assets/*", s.handleAspectAsset)

			// Command runner (for detail pane terminal)
			r.Post("/command/run", s.handleCommandRun)

			// Session persistence (repo terminal/golem history)
			r.Get("/repos/{id}/session", s.handleGetSession)
			r.Get("/repos/{id}/session/recent", s.handleGetRecentSession)
			r.Delete("/repos/{id}/session", s.handleDeleteSession)

			// Security scanning & remediation
			r.Get("/repos/{id}/security", s.handleGetSecurityResults)
			r.Get("/repos/{id}/security/status", s.handleGetSecurityStatus)
			r.Post("/repos/{id}/security/scan", s.handleTriggerSecurityScan)
			r.Post("/repos/{id}/security/fix", s.handleTriggerSecurityFix)
			r.Post("/repos/{id}/security/fix/cancel", s.handleCancelSecurityFix)
			r.Get("/repos/{id}/security/fix/status", s.handleSecurityFixStatus)
			r.Get("/repos/{id}/security/fix/state", s.handleGetSecurityFixState)
			r.Delete("/repos/{id}/security/fix-state", s.handleClearFixState)

			// Golem integration
			r.Get("/golem/clusters", s.handleGolemClusters)

			// Cluster health & management
			r.Get("/cluster/health", s.handleClusterHealth)
			r.Get("/cluster/pods/problems", s.handleClusterPodProblems)
			r.Get("/cluster/nodes/resources", s.handleClusterNodeResources)
			r.Get("/cluster/events", s.handleClusterEvents)
			r.Get("/cluster/charts", s.handleClusterCharts)
			r.Get("/cluster/helm/releases", s.handleClusterHelmReleases)
			r.Get("/cluster/deploys/drift", s.handleClusterDeployDrift)

			// Codex (plugin registry)
			r.Get("/codex", s.handleCodexList)
			r.Get("/codex/search", s.handleCodexSearch)
			r.Post("/codex/refresh", s.handleCodexRefresh)

			// Notifications
			r.Get("/notifications", s.handleListNotifications)
			r.Post("/notifications/read", s.handleMarkRead)
			r.Post("/notifications/read-all", s.handleMarkAllRead)
			r.Delete("/notifications", s.handleDeleteNotifications)
			r.Get("/notifications/unread-count", s.handleUnreadCount)
			r.Get("/notifications/preferences", s.handleGetPreferences)
			r.Put("/notifications/preferences", s.handleUpdatePreferences)
			r.Get("/notifications/metadata", s.handleNotificationMetadata)
			r.Post("/notifications/test", s.handleTestNotification)
		}) // end auth group
	})
}

func (s *Server) registerWebSocketRoutes(r chi.Router) {
	// Terminal WebSocket — auth via query param (outside /api to skip auth middleware)
	r.Get("/ws/terminal", func(w http.ResponseWriter, r *http.Request) {
		if !s.wsAuthorized(w, r) {
			return
		}
		s.handleTerminalWS(w, r)
	})

	// Notification WebSocket — auth via query param
	r.Get("/ws/notifications", func(w http.ResponseWriter, r *http.Request) {
		if !s.wsAuthorized(w, r) {
			return
		}
		if s.notifHub != nil {
			s.notifHub.HandleWebSocket(w, r)
		} else {
			http.Error(w, "notifications not available", http.StatusServiceUnavailable)
		}
	})
}

// wsAuthorized validates the query-param token for WebSocket routes, which
// bypass the /api auth middleware. It writes a 401 and returns false when a
// token is required but missing or incorrect.
func (s *Server) wsAuthorized(w http.ResponseWriter, r *http.Request) bool {
	if s.authToken == "" {
		return true
	}
	if r.URL.Query().Get(auth.TokenQueryParam) != s.authToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func (s *Server) ListenAndServe(addr string) error {
	return http.ListenAndServe(addr, s.router)
}

// Close shuts down server resources (terminal sessions, etc.).
func (s *Server) Close() {
	s.stopFamiliarWatcher()
	if s.terminals != nil {
		s.terminals.CloseAll()
	}
	if s.docs != nil {
		s.docs.Stop()
	}
	if s.notifDigester != nil {
		s.notifDigester.Stop()
	}
	if s.notifHub != nil {
		s.notifHub.Stop()
	}
	// Stop accepting new background work, then wait for in-flight work (e.g.
	// session persistence) to finish so it doesn't write into storage dirs
	// after shutdown.
	s.bgMu.Lock()
	s.bgClosing = true
	s.bgMu.Unlock()
	s.bgWG.Wait()
}

// startBG runs fn in a tracked background goroutine. It becomes a no-op once
// Close has begun, so a handler can never call bgWG.Add concurrently with the
// bgWG.Wait in Close (which would be a WaitGroup misuse).
func (s *Server) startBG(fn func()) {
	s.bgMu.Lock()
	if s.bgClosing {
		s.bgMu.Unlock()
		return
	}
	s.bgWG.Add(1)
	s.bgMu.Unlock()
	go func() {
		defer s.bgWG.Done()
		fn()
	}()
}

func (s *Server) handleListRepos(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	repoPaths, ecoIndex := s.repoSnapshot()

	// Gather per-repo git info concurrently: each GetRepoInfo shells out to
	// several git subprocesses, so a serial loop makes latency the sum of every
	// repo. The fan-out is order-preserving, so results stay in config order.
	repos := parallel.Map(repoPaths, func(_ int, repoPath string) *git.RepoInfo {
		return s.repoInfoForList(repoPath)
	})

	// Post-process serially: attaching security summaries touches shared stores,
	// and this work is cheap relative to the git fan-out above.
	for i, repoPath := range repoPaths {
		info := repos[i]
		eco := ecoIndex[repoPath]
		info.Ecosystems = eco.Ecosystems
		info.EcosystemPaths = eco.Paths
		s.attachSecurityInfo(info)
	}
	writeJSON(w, http.StatusOK, s.summariseRepos(repoPaths, repos))
}

// repoInfoForList returns the git.RepoInfo for a repo path, synthesizing a
// placeholder record when the repo is missing or cannot be inspected. It only
// touches per-repo state, so it is safe to call concurrently across repos.
func (s *Server) repoInfoForList(repoPath string) *git.RepoInfo {
	info, err := s.readRepoInfo(repoPath)
	if err != nil {
		status := git.StatusClean
		if _, statErr := os.Stat(repoPath); os.IsNotExist(statErr) {
			status = git.StatusMissing
		}
		info = &git.RepoInfo{
			ID:     git.PathToID(repoPath),
			Name:   filepath.Base(repoPath),
			Path:   repoPath,
			Branch: "unknown",
			Status: status,
		}
	}
	return info
}

// writeRepoInfo responds with the current state of a repo, or with an error when
// it cannot be read.
func (s *Server) writeRepoInfo(w http.ResponseWriter, repoPath string) {
	info, err := s.readRepoInfo(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	info.Ecosystems, info.EcosystemPaths = s.repoEcosystems(repoPath)

	s.attachSecurityInfo(info)
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleRepoStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	s.writeRepoInfo(w, repoPath)
}

func (s *Server) handleRepoFetch(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if err := s.git.Fetch(repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	s.writeRepoInfo(w, repoPath)
}

func (s *Server) handleRepoPull(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if err := s.git.Pull(repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	s.writeRepoInfo(w, repoPath)
}

func (s *Server) handleSwitchToSSH(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if _, err := git.SwitchOriginToSSH(repoPath); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	s.writeRepoInfo(w, repoPath)
}

func (s *Server) handleRepoRefreshBranches(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	runner := git.DefaultRunner()
	result := refresh.RefreshRepo(repoPath, runner)
	writeJSON(w, http.StatusOK, result)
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

	writeJSON(w, http.StatusOK, map[string]any{
		"found":   len(found.repos),
		"added":   added,
		"removed": removed,
		"repos":   found.repos,
		"missing": found.missing,
	})

	// Detect ecosystems for scanned repos in the background.
	// No sync happened, so no repos were "updated" — skip security scans.
	s.detectEcosystemsAsync(found.repos, nil)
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
	err = s.updateConfig(func() {
		for _, repoPath := range found.repos {
			if s.cfg.AddRepo(repoPath) {
				added++
			}
		}
		for _, sp := range found.scanned {
			removed += len(s.cfg.PruneReposUnder(sp, found.repos))
		}
		if explicit != "" {
			s.cfg.AddScanRoot(explicit)
		}
	})
	return added, removed, err
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"version": s.version})
}

func (s *Server) handleVersionChangelog(w http.ResponseWriter, r *http.Request) {
	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = s.version
	}
	body, err := fetchReleaseBody(tag)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"body": body})
}

func (s *Server) handleForceUpdate(w http.ResponseWriter, _ *http.Request) {
	newTag, err := forceUpdate(s.version)
	if err != nil && !errors.Is(err, updater.ErrUpdateApplied) {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	if newTag == "" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "up_to_date", "version": s.version})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "version": newTag})
	// Off the request goroutine: the hook waits before restarting the daemon,
	// and this response has to reach the client first.
	if s.onUpdateApplied != nil {
		go s.onUpdateApplied(newTag)
	}
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	s.readConfig(func() { writeJSON(w, http.StatusOK, s.cfg) })
}

// updateConfig applies mutate to the live config and persists the result while
// holding cfgMu, so a mutation can never interleave with another writer's save.
func (s *Server) updateConfig(mutate func()) error {
	return s.updateConfigIf(func() bool {
		mutate()
		return true
	})
}

// updateConfigIf is updateConfig for callers that only know inside the critical
// section whether anything actually changed. Returning false skips the save, so
// a sweep that found nothing to update does not rewrite config.yaml. If the
// save fails the previous config is restored, so live state never diverges from
// what was persisted.
func (s *Server) updateConfigIf(mutate func() bool) error {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	// Fold in any edit another process made first, so this save extends it
	// instead of overwriting it with the daemon's older in-memory copy.
	s.reloadConfigIfChangedLocked()
	prev := *s.cfg
	// Clone what mutations edit in place; the copy above shares it.
	prev.AutoSyncExcludedRepos = slices.Clone(s.cfg.AutoSyncExcludedRepos)
	prev.Repos = slices.Clone(s.cfg.Repos)
	prev.Cantrips = maps.Clone(s.cfg.Cantrips)
	if !mutate() {
		return nil
	}
	if err := s.save(s.cfg); err != nil {
		// Persistence failed, so the live config must not keep a state the
		// caller was told was rejected (e.g. an unfrozen repo).
		*s.cfg = prev
		return err
	}
	s.cfgSource.markSeen()
	s.applySessionLimitLocked()
	return nil
}

// applySessionLimitLocked hands the configured session size limit to the
// running store, which otherwise keeps the one it was built with. The caller
// holds cfgMu.
func (s *Server) applySessionLimitLocked() {
	if s.sessions != nil {
		s.sessions.SetMaxSizeMB(s.cfg.MaxSessionSizeMB)
	}
}

// configRejection is a failure raised from inside a config critical section.
// The handler renders it after the lock is released, which keeps validation,
// mutation, and persistence in one atomic step without holding cfgMu across
// response writing.
type configRejection struct {
	status int
	msg    string
}

// mutateConfig runs a check-then-write mutation under cfgMu and persists the
// config when it succeeds. Handlers that must validate against current config
// state (a name that already exists, a key that does not) use it so no other
// writer can save between their check and their write. Like updateConfig it
// folds in external edits first and rolls back when the save fails.
func (s *Server) mutateConfig(mutate func() *configRejection) *configRejection {
	var bad *configRejection
	err := s.updateConfigIf(func() bool {
		bad = mutate()
		return bad == nil
	})
	if bad != nil {
		return bad
	}
	if err != nil {
		return &configRejection{status: http.StatusInternalServerError, msg: errSaveFailed}
	}
	return nil
}

// readConfig runs fn while holding cfgMu, for callers that read config fields a
// concurrent writer may be mutating.
func (s *Server) readConfig(fn func()) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	fn()
}

// RepoPaths returns a copy of the tracked repository paths, read under cfgMu.
// Like the other accessors it must not be called while holding the lock.
func (s *Server) RepoPaths() (paths []string) {
	s.readConfig(func() { paths = s.cfg.RepoPaths() })
	return paths
}

// repoSnapshot returns the tracked paths and their ecosystem metadata as of one
// moment, so a concurrent writer cannot make the two disagree.
func (s *Server) repoSnapshot() (paths []string, index map[string]config.RepoEcosystemInfo) {
	s.readConfig(func() {
		paths = s.cfg.RepoPaths()
		index = s.cfg.RepoEcosystemIndex()
	})
	return paths, index
}

// repoEcosystems returns one repository's ecosystem tags and paths.
func (s *Server) repoEcosystems(repoPath string) (tags []string, paths map[string][]string) {
	s.readConfig(func() {
		tags = s.cfg.RepoEcosystems(repoPath)
		paths = s.cfg.RepoEcosystemPaths(repoPath)
	})
	return tags, paths
}

// IsAutoSyncExcluded reports whether repoID is excluded from bulk sync. It
// reads under cfgMu and releases it before returning, so callers never hold the
// lock across Git operations.
func (s *Server) IsAutoSyncExcluded(repoID string) bool {
	excluded := false
	s.readConfig(func() { excluded = s.cfg.IsAutoSyncExcluded(repoID) })
	return excluded
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	var newCfg config.Config
	if err := json.Unmarshal(bodyBytes, &newCfg); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}

	saveErr := s.updateConfig(func() {
		s.applyNonZeroConfigFields(&newCfg)

		// PRDisplay and RefreshInterval use zero-value types (bool/int), so we
		// check if the key was actually present in the JSON payload to avoid
		// clobbering existing values with defaults on unrelated config updates.
		var raw map[string]json.RawMessage
		if json.Unmarshal(bodyBytes, &raw) == nil {
			s.applyPresentConfigFields(raw, &newCfg)
		}
	})
	if saveErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}

	s.readConfig(func() { writeJSON(w, http.StatusOK, s.cfg) })
}

// applyNonZeroConfigFields copies the non-empty/non-zero fields of newCfg over
// the live config, leaving existing values untouched where newCfg is empty.
func (s *Server) applyNonZeroConfigFields(newCfg *config.Config) {
	if newCfg.ServerPort > 0 {
		s.cfg.ServerPort = newCfg.ServerPort
	}
	if newCfg.ScanRoots != nil {
		s.cfg.ScanRoots = newCfg.ScanRoots
	}
	if newCfg.Repos != nil {
		s.cfg.Repos = newCfg.Repos
	}
	if newCfg.PinnedRepos != nil {
		s.cfg.PinnedRepos = newCfg.PinnedRepos
	}
	if newCfg.AutoSyncExcludedRepos != nil {
		s.cfg.AutoSyncExcludedRepos = newCfg.AutoSyncExcludedRepos
	}
	if newCfg.TerminalEmulator != "" {
		s.cfg.TerminalEmulator = newCfg.TerminalEmulator
	}
	if newCfg.Theme != "" {
		s.cfg.Theme = newCfg.Theme
	}
}

// applyPresentConfigFields applies the config fields whose keys are present in
// the raw JSON payload. This preserves existing values for zero-valued types
// (bool/int) that were not included in the update.
func (s *Server) applyPresentConfigFields(raw map[string]json.RawMessage, newCfg *config.Config) {
	apply := func(key string, fn func()) {
		if _, ok := raw[key]; ok {
			fn()
		}
	}
	apply("pr_display", func() { s.cfg.PRDisplay = newCfg.PRDisplay })
	apply("refresh_interval", func() { s.cfg.RefreshInterval = newCfg.RefreshInterval })
	// Zero disables session persistence, and so would a negative size.
	apply("max_session_size_mb", func() { s.cfg.MaxSessionSizeMB = max(newCfg.MaxSessionSizeMB, 0) })
	apply("cluster_poll_interval", func() { s.cfg.ClusterPollInterval = newCfg.ClusterPollInterval })
	apply("pr_cache_ttl_minutes", func() { s.cfg.PRCacheTTLMinutes = newCfg.PRCacheTTLMinutes })
	apply("pr_expanded_view", func() { s.cfg.PRExpandedView = newCfg.PRExpandedView })
	apply("pr_layout", func() { s.cfg.PRLayout = config.NormalizePRLayout(newCfg.PRLayout) })
	apply("auto_update", func() { s.cfg.AutoUpdate = newCfg.AutoUpdate })
	apply("appearance", func() { s.cfg.Appearance = s.cfg.Appearance.ReplacedBy(newCfg.Appearance) })
	apply("agent_cli", func() { s.applyAgentCLIConfig(newCfg) })
	apply("claude", func() { s.applyClaudeConfig(newCfg) })
	apply("copilot", func() { s.applyCopilotConfig(newCfg) })
}

// applyCopilotConfig stores the submitted Copilot settings, rejecting a model
// identifier that is not shell-safe so a bad value can never be persisted.
func (s *Server) applyCopilotConfig(newCfg *config.Config) {
	model := strings.TrimSpace(newCfg.Copilot.Model)
	if model == "" || !copilotmodels.IsValid(model) {
		model = config.DefaultCopilotModel
	}
	s.cfg.Copilot.Model = model
}

func (s *Server) findRepoByID(id string) string {
	for _, repoPath := range s.RepoPaths() {
		if git.PathToID(repoPath) == id {
			return repoPath
		}
	}
	return ""
}

func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	if err := os.RemoveAll(repoPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("failed to delete directory: "+err.Error()))
		return
	}

	if s.updateConfig(func() { s.cfg.RemoveRepo(repoPath) }) != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errSaveFailed))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"deleted": repoPath})
}

func (s *Server) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	var interval int
	s.readConfig(func() { interval = s.cfg.RefreshInterval })
	resp := map[string]any{
		"enabled":  interval > 0,
		"interval": interval,
	}

	if s.scheduler != nil {
		last := s.scheduler.LastRefreshed()
		resp["running"] = s.scheduler.IsRunning()
		if !last.IsZero() {
			resp["lastRefreshed"] = last.Format(time.RFC3339)
		}
		if result := s.scheduler.LastResult(); result != nil {
			resp["lastResult"] = result
		}
	} else {
		resp["running"] = false
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	repoPaths := s.RepoPaths()
	if len(repoPaths) == 0 {
		writeJSON(w, http.StatusBadRequest, errorBody("no repos tracked"))
		return
	}

	type repoSyncEntry struct {
		RepoID string          `json:"repoId"`
		Name   string          `json:"name"`
		Result *git.SyncResult `json:"result"`
		Error  string          `json:"error,omitempty"`
	}

	results := make([]repoSyncEntry, 0, len(repoPaths))
	var updatedPaths []string
	totalSynced, totalCleaned, totalSkipped, totalErrors := 0, 0, 0, 0

	for _, repoPath := range repoPaths {
		entry := repoSyncEntry{
			RepoID: git.PathToID(repoPath),
			Name:   filepath.Base(repoPath),
		}
		if s.IsAutoSyncExcluded(entry.RepoID) {
			entry.Result = excludedSyncResult()
			totalSkipped++
			results = append(results, entry)
			continue
		}
		result, err := s.git.SyncRepo(repoPath)
		entry.Result = result
		if err != nil {
			entry.Error = err.Error()
			totalErrors++
		} else if result != nil {
			switch result.Status {
			case git.SyncStatusSynced:
				totalSynced++
				updatedPaths = append(updatedPaths, repoPath)
			case git.SyncStatusCleaned:
				totalCleaned++
				updatedPaths = append(updatedPaths, repoPath)
			case git.SyncStatusSkipped:
				totalSkipped++
			case git.SyncStatusFailed:
				totalErrors++
			}
		}
		results = append(results, entry)
	}

	// Update scheduler state so the UI reflects the manual trigger.
	if s.scheduler != nil {
		summary := &refresh.Summary{
			TotalRepos:    len(repoPaths),
			TotalUpdated:  totalSynced + totalCleaned,
			TotalSkipped:  totalSkipped,
			TotalErrors:   totalErrors,
			TotalUpToDate: len(repoPaths) - totalSynced - totalCleaned - totalSkipped - totalErrors,
			FinishedAt:    time.Now(),
		}
		s.scheduler.SetLastResult(summary)
	}

	// Emit notification for manual sync completion.
	sev := notification.SeveritySuccess
	if totalErrors > 0 {
		sev = notification.SeverityWarning
	}
	notification.PublishIfBus(s.eventBus, notification.New(
		notification.EventRefreshComplete,
		sev,
		fmt.Sprintf("Sync complete: %d synced, %d cleaned, %d skipped, %d errors across %d repos",
			totalSynced, totalCleaned, totalSkipped, totalErrors, len(repoPaths)),
	))

	writeJSON(w, http.StatusOK, results)

	// Re-detect ecosystems after sync; only security-scan repos that changed.
	s.detectEcosystemsAsync(repoPaths, updatedPaths)
}

func (s *Server) handleRepoAmend(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	var body struct {
		Push    bool   `json:"push"`
		Message string `json:"message"`
	}
	body.Push = true // default to push
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}

	if err := s.git.AmendAndPush(repoPath, body.Message, body.Push); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	info, err := s.git.GetRepoInfo(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("commit amended, but "+errReadRepoState+err.Error()))
		return
	}
	msg, _ := s.git.GetLastCommitMessage(repoPath)

	type amendResponse struct {
		*git.RepoInfo
		LastCommitMessage string `json:"lastCommitMessage"`
		Pushed            bool   `json:"pushed"`
	}
	writeJSON(w, http.StatusOK, amendResponse{
		RepoInfo:          info,
		LastCommitMessage: msg,
		Pushed:            body.Push,
	})
}

func (s *Server) handleRepoLastCommit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	msg, err := s.git.GetLastCommitMessage(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

func (s *Server) handleRepoPR(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	info, err := s.git.GetRepoInfo(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	if !info.IsGitHub {
		writeJSON(w, http.StatusOK, map[string]interface{}{"pr": nil})
		return
	}

	expandedPath := buildExpandedPath()
	ghPath, err := lookPathFn("gh", expandedPath)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errGHNotFound))
		return
	}

	env := buildCmdEnv(expandedPath)
	branch := r.URL.Query().Get("branch")
	if branch == "" {
		branch = info.Branch
	}
	ctx, cancel := ghReadContext()
	defer cancel()
	pr, err := gh.GetPRForBranch(ctx, repoPath, branch, ghPath, env)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	if pr == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"pr": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"pr": pr})
}

func (s *Server) handleRepoSync(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	result, err := s.git.SyncRepo(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	type syncResponse struct {
		Result *git.SyncResult `json:"result"`
		Repo   *git.RepoInfo   `json:"repo"`
	}
	// The sync itself is done either way, so a failure here must not skip the
	// follow-up detection below.
	if info, infoErr := s.git.GetRepoInfo(repoPath); infoErr != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("sync finished, but "+errReadRepoState+infoErr.Error()))
	} else {
		writeJSON(w, http.StatusOK, syncResponse{Result: result, Repo: info})
	}

	// Only run ecosystem detection + security scans for this single repo if it changed.
	if result != nil && (result.Status == git.SyncStatusSynced || result.Status == git.SyncStatusCleaned) {
		s.detectEcosystemsAsync([]string{repoPath}, []string{repoPath})
	}
}

// excludedSyncResult is the result reported for a repo skipped by a bulk sync
// because it is excluded from auto-sync.
func excludedSyncResult() *git.SyncResult {
	return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: config.AutoSyncExcludedDetail}
}

type repoSyncResult struct {
	RepoID string          `json:"repoId"`
	Name   string          `json:"name"`
	Result *git.SyncResult `json:"result"`
	Error  string          `json:"error,omitempty"`
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	syncPaths := s.RepoPaths()
	results := s.syncAllRepos(syncPaths)

	writeJSON(w, http.StatusOK, results)

	// Re-detect ecosystems after sync; only security-scan repos that changed.
	s.detectEcosystemsAsync(syncPaths, changedSyncPaths(results, syncPaths))
}

// syncAllRepos syncs every configured repo and returns a per-repo result,
// capturing any error inline rather than aborting the whole batch.
func (s *Server) syncAllRepos(syncPaths []string) []repoSyncResult {
	results := make([]repoSyncResult, 0, len(syncPaths))
	for _, repoPath := range syncPaths {
		if id := git.PathToID(repoPath); s.IsAutoSyncExcluded(id) {
			results = append(results, repoSyncResult{
				RepoID: id,
				Name:   filepath.Base(repoPath),
				Result: excludedSyncResult(),
			})
			continue
		}
		info, err := s.git.GetRepoInfo(repoPath)
		if err != nil {
			results = append(results, repoSyncResult{
				RepoID: git.PathToID(repoPath),
				Name:   filepath.Base(repoPath),
				Error:  err.Error(),
			})
			continue
		}

		result, err := s.git.SyncRepo(repoPath)
		entry := repoSyncResult{
			RepoID: info.ID,
			Name:   info.Name,
			Result: result,
		}
		if err != nil {
			entry.Error = err.Error()
		}
		results = append(results, entry)
	}
	return results
}

// changedSyncPaths returns the repo paths whose sync actually changed the
// working tree (synced or cleaned), for triggering follow-up security scans.
func changedSyncPaths(results []repoSyncResult, syncPaths []string) []string {
	var updatedPaths []string
	for _, entry := range results {
		if entry.Result == nil {
			continue
		}
		if entry.Result.Status != git.SyncStatusSynced && entry.Result.Status != git.SyncStatusCleaned {
			continue
		}
		for _, rp := range syncPaths {
			if git.PathToID(rp) == entry.RepoID {
				updatedPaths = append(updatedPaths, rp)
				break
			}
		}
	}
	return updatedPaths
}

func (s *Server) handlePostSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UpdatedRepoIDs []string `json:"updatedRepoIds"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid body"))
		return
	}

	// Resolve updated repo IDs to paths.
	updatedPaths := make([]string, 0, len(req.UpdatedRepoIDs))
	for _, id := range req.UpdatedRepoIDs {
		if p := s.findRepoByID(id); p != "" {
			updatedPaths = append(updatedPaths, p)
		}
	}

	if len(updatedPaths) == 0 {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
		return
	}

	// Detect ecosystems and trigger security scans only for updated repos.
	s.detectEcosystemsAsync(updatedPaths, updatedPaths)

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

// findActiveZellijSession returns the name of the first active Zellij session, or "".
func findActiveZellijSession(zellijPath string, cmdEnv []string) string {
	sessions, err := listZellijSessions(zellijPath, cmdEnv)
	if err != nil {
		return ""
	}
	for _, s := range sessions {
		if !s.exited {
			return s.name
		}
	}
	return ""
}

// zellijPaneTimeout bounds the wait for zellij to confirm a new pane.
const zellijPaneTimeout = 5 * time.Second

// cmdZellij is the name of the Zellij executable.
const cmdZellij = "zellij"

// zellijPaneScript starts the user's shell in the directory given as $1.
const zellijPaneScript = `cd -- "$1" && exec "${SHELL:-bash}"`

// openZellijPane opens a shell at dir as a new pane in the first running
// Zellij session and returns that session's name, or "" when there is no
// running session or Zellij refused the pane.
func openZellijPane(zellijPath, dir string, cmdEnv []string) string {
	return runInZellijPane(zellijPath, cmdEnv, zellijPaneScript, dir)
}

// runInZellijPane runs script in a new pane of the first running Zellij
// session and returns that session's name, or "" when there is no running
// session or Zellij refused the pane. script must be a constant: args reach it
// as "$1", "$2" and so on, each one argument of the process, never as part of
// the script, so nothing in them is expanded or split.
func runInZellijPane(zellijPath string, cmdEnv []string, script string, args ...string) string {
	session := findActiveZellijSession(zellijPath, cmdEnv)
	if session == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), zellijPaneTimeout)
	defer cancel()
	argv := append([]string{"--session", session, "action", "new-pane", "--", "bash", "-c", script, "bash"}, args...)
	cmd := exec.CommandContext(ctx, zellijPath, argv...)
	cmd.Env = cmdEnv
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("terminal: zellij pane in session %q failed: %v: %s", session, err, strings.TrimSpace(string(out)))
		return ""
	}
	return session
}

// zellijEnvPrefix marks the variables Zellij sets inside its own panes.
const zellijEnvPrefix = "ZELLIJ"

// withoutZellijEnv drops the variables Zellij sets inside a pane. A server
// started from a pane inherits them, and they make every later zellij call
// treat that pane's session as the current one, even long after it exited.
func withoutZellijEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		if !strings.HasPrefix(entry, zellijEnvPrefix) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// handleRepoTerminal opens a terminal in a repository, or in the worktree of
// it that the request names.
func (s *Server) handleRepoTerminal(w http.ResponseWriter, r *http.Request) {
	repo := s.findRepoByID(chi.URLParam(r, "id"))
	if repo == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	// From here on repoPath is the directory to open: the repository, or a
	// worktree out of its own list.
	repoPath, status, msg := s.terminalDir(repo, r)
	if msg != "" {
		writeJSON(w, status, errorBody(msg))
		return
	}

	expandedPath := buildExpandedPath()
	cmdEnv := buildCmdEnv(expandedPath)

	zellijPath, zellijErr := lookPathFn(cmdZellij, expandedPath)

	// Tier 1: Zellij pane in an active session. A pane that could not be
	// opened falls through to a terminal window instead of reporting success.
	if zellijErr == nil {
		if session := openZellijPane(zellijPath, repoPath, cmdEnv); session != "" {
			writeJSON(w, http.StatusOK, map[string]string{"method": familiar.ResumeMethodZellij, "session": session})
			return
		}
	}

	// Tier 2 & 3: Terminal emulator (with or without Zellij).
	var termEmu string
	s.readConfig(func() { termEmu = s.cfg.TerminalEmulator })
	if termEmu == "" {
		termEmu = "ghostty"
	}

	termPath, err := lookPathFn(termEmu, expandedPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(fmt.Sprintf("terminal emulator %q not found in PATH", termEmu)))
		return
	}

	var cmd *exec.Cmd
	method := "terminal-emulator"
	if zellijErr == nil {
		// Tier 2: Terminal emulator launching Zellij.
		cmd = exec.Command(termPath, "--working-directory="+repoPath, "-e", zellijPath)
		method = "terminal-emulator-zellij"
	} else {
		// Tier 3: Terminal emulator standalone.
		cmd = exec.Command(termPath, "--working-directory="+repoPath)
	}
	cmd.Env = cmdEnv
	if err := cmd.Start(); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody("failed to open terminal: "+err.Error()))
		return
	}
	go cmd.Wait()

	writeJSON(w, http.StatusOK, map[string]string{"method": method, "terminal": termEmu})
}

// buildExpandedPath returns a PATH that includes common user-local directories
// in addition to the system PATH, so executables can be found when running as a
// systemd service with a minimal environment.
func buildExpandedPath() string {
	// os.UserHomeDir falls back to USERPROFILE on Windows, where HOME is
	// normally unset. Reading HOME directly would silently drop every extra
	// directory, including the ~/bin that commonly holds gol and grype.
	home, err := userHomeDirFn()
	if err != nil {
		home = os.Getenv("HOME")
	}
	return expandedPathFrom(home, os.Getenv("PATH"), isExistingDir)
}

// userHomeDirFn is the home directory lookup. Tests swap it to exercise the
// failure path deterministically on any host.
var userHomeDirFn = os.UserHomeDir

// isExistingDir reports whether name is an existing directory.
func isExistingDir(name string) bool {
	fi, err := os.Stat(name)
	return err == nil && fi.IsDir()
}

// expandedPathFrom is the testable core of buildExpandedPath.
func expandedPathFrom(home, basePath string, isDir func(string) bool) string {
	var extraDirs []string
	if home != "" {
		extraDirs = []string{
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, "bin"),
		}
	}
	extraDirs = append(extraDirs, "/snap/bin", "/usr/local/bin")

	var dirs []string
	for _, d := range extraDirs {
		if isDir(d) {
			dirs = append(dirs, d)
		}
	}
	if basePath != "" {
		dirs = append(dirs, basePath)
	}
	// PATH entries are separated by ";" on Windows, where ":" would also
	// collide with the drive letter in every absolute path.
	return strings.Join(dirs, string(os.PathListSeparator))
}

// lookPathFn is the function used to find executables. Tests can swap it to
// prevent real binary discovery and side-effects.
var lookPathFn = lookPathExpandedImpl

// defaultPathExt mirrors the Windows default when PATHEXT is unset.
const defaultPathExt = `.COM;.EXE;.BAT;.CMD`

// lookPathExpandedImpl finds an executable by name, searching the given PATH string.
func lookPathExpandedImpl(name, pathEnv string) (string, error) {
	return lookPathExpanded(name, pathEnv, runtime.GOOS, os.Getenv("PATHEXT"), isExecutableFile)
}

// isExecutableFile reports whether name is an existing non-directory file.
func isExecutableFile(name string) bool {
	fi, err := os.Stat(name)
	return err == nil && !fi.IsDir()
}

// pathExtensions returns the suffixes to try for a bare command name. POSIX
// hosts try the name as given; Windows must also apply PATHEXT, since native
// installs expose gh.exe, kubectl.exe and friends rather than extensionless
// files.
func pathExtensions(goos, pathext string) []string {
	if goos != "windows" {
		return []string{""}
	}
	if strings.TrimSpace(pathext) == "" {
		pathext = defaultPathExt
	}
	// The empty suffix comes first so a name that already carries its
	// extension still matches.
	exts := []string{""}
	for _, ext := range strings.Split(pathext, ";") {
		ext = strings.TrimSpace(ext)
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		exts = append(exts, ext)
	}
	return exts
}

// lookPathExpanded is the testable core of lookPathExpandedImpl.
func lookPathExpanded(name, pathEnv, goos, pathext string, isFile func(string) bool) (string, error) {
	exts := pathExtensions(goos, pathext)
	for _, dir := range filepath.SplitList(pathEnv) {
		for _, ext := range exts {
			p := filepath.Join(dir, name+ext)
			if isFile(p) {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("%s not found", name)
}

// buildCmdEnv returns an environment for child processes that includes the
// expanded PATH plus session-critical variables (XDG_RUNTIME_DIR, DISPLAY) that
// systemd services don't inherit but GUI apps and Zellij need.
func buildCmdEnv(expandedPath string) []string {
	env := withoutZellijEnv(os.Environ())
	env = append(env, "PATH="+expandedPath)

	home := os.Getenv("HOME")
	if home == "" {
		return env
	}

	// Detect the owning user's UID for XDG_RUNTIME_DIR.
	uid := ""
	if u, err := user.Lookup(filepath.Base(home)); err == nil {
		uid = u.Uid
	} else if u, err := user.Current(); err == nil {
		uid = u.Uid
	}

	ensure := func(key, fallback string) {
		for _, e := range env {
			if strings.HasPrefix(e, key+"=") {
				return // already set
			}
		}
		if fallback != "" {
			env = append(env, key+"="+fallback)
		}
	}

	if uid != "" {
		ensure("XDG_RUNTIME_DIR", "/run/user/"+uid)
	}
	ensure("DISPLAY", ":0")
	ensure("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/"+uid+"/bus")

	return env
}

// serveFrontend serves the embedded frontend assets or falls back to a message.
func (s *Server) serveFrontend(r chi.Router) {
	if frontendFS != nil {
		fileServer := http.FileServer(http.FS(frontendFS))
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			// Try to serve the file directly
			path := strings.TrimPrefix(r.URL.Path, "/")
			if path == "" {
				path = fileIndexHTML
			}

			// For index.html, inject auth token
			if path == fileIndexHTML || r.URL.Path == "/" {
				s.serveIndexWithToken(w)
				return
			}

			// Check if file exists in the embedded FS
			if f, err := frontendFS.Open(path); err == nil {
				f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}

			// SPA fallback: serve index.html for unmatched routes
			s.serveIndexWithToken(w)
		})
	} else {
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(headerContentType, "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `<!DOCTYPE html><html><body>
				<h1>Arcanum Dashboard</h1>
				<p>Frontend not embedded. Run <code>pnpm build</code> and rebuild the Go binary.</p>
				<p>For development, run <code>pnpm dev</code> separately and use the Vite dev server.</p>
			</body></html>`)
		})
	}
}

// serveIndexWithToken reads index.html from the embedded FS and injects the
// auth token as a meta tag before serving. The token changes on every daemon
// start, so the document must never be reused from a browser cache: a tab
// restored after a reboot would otherwise carry the previous daemon's token.
func (s *Server) serveIndexWithToken(w http.ResponseWriter) {
	data, err := fs.ReadFile(frontendFS, fileIndexHTML)
	if err != nil {
		http.Error(w, "index.html not found", http.StatusInternalServerError)
		return
	}

	html := string(data)
	if s.authToken != "" {
		tokenMeta := fmt.Sprintf(`<meta name="arc-auth-token" content="%s"></head>`, s.authToken)
		html = strings.Replace(html, "</head>", tokenMeta, 1)
	}

	w.Header().Set(headerContentType, "text/html; charset=utf-8")
	w.Header().Set(headerCacheControl, cacheControlNoStore)
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, html)
}

// frontendFS is set by embed.go when the frontend is built and embedded.
var frontendFS fs.FS

// SetFrontendFS allows setting the frontend filesystem (called from embed.go).
func SetFrontendFS(f fs.FS) {
	frontendFS = f
}

// corsMiddleware sends CORS headers to the configured origins and to devOrigin,
// which is empty unless development mode was opted in to.
func corsMiddleware(allowedOrigins []string, devOrigin string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool)
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	if devOrigin != "" {
		allowed[devOrigin] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if len(allowed) > 0 {
				// The headers below depend on Origin, so a cache must too.
				w.Header().Add("Vary", "Origin")
			}
			if origin != "" && allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set(headerContentType, mimeApplicationJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
