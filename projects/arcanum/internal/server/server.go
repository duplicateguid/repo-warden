package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/instructions/pass"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/session"
	"udit.ca/arcanum/internal/shellenv"
	"udit.ca/arcanum/internal/syncstate"
	"udit.ca/arcanum/internal/terminal"
	"udit.ca/arcanum/internal/usage"
)

// lookPathFn is the function used to find executables. Tests can swap it to
// prevent real binary discovery and side-effects.
var lookPathFn = shellenv.LookPath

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
	capabilities     platform.Capabilities // what this operating system supports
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

	// locks holds a repository for whatever moves its HEAD or rewrites a
	// branch: requests here, and the scheduler's syncs.
	locks *repolock.Locks

	// work runs the background goroutines, so that Close can wait for them and
	// nothing writes to the storage directories after it. Its context ends with
	// Stop: requests and what they start run under it. See lifecycle.go.
	work *background.Group
	// draining is set once no more changes are taken.
	draining  atomic.Bool
	closeOnce sync.Once

	// Security scanning
	securityStore   *security.Store
	syncStates      *syncstate.Store
	securityScanner *security.Scanner
	securityFixer   *security.Fixer
	// fixMu is held while a fix is started as a job or otherwise, and while the
	// saved fix of a job that has ended is settled. See fix_jobs.go.
	fixMu sync.Mutex
	// assist hands rebases that syncs leave stopped to an agent. See
	// rebase_assist.go.
	assist rebaseAssist

	// copilotModels discovers the model catalogue of the installed Copilot CLI.
	copilotModels *copilotmodels.Lister

	// jobs starts and watches background jobs, which run outside this process.
	jobs *jobs.Manager

	// Event bus for notifications
	eventBus      *notification.EventBus
	notifStore    *notification.Store
	notifHub      *notification.Hub
	notifDigester *notification.Digester
	// notifUnsubscribe detaches the store and hub from eventBus on Close.
	notifUnsubscribe []func()

	// cfgMu serializes mutation and persistence of cfg so a background
	// correction (such as the Copilot fix model auto-fix) cannot interleave
	// with a PUT /config save and lose one of the two writes.
	cfgMu sync.Mutex
	// cfgSource reloads config.yaml when another process (the `arc` CLI) has
	// rewritten it. Nil in tests, where the config lives only in memory.
	cfgSource *configSource

	// familiars holds the agent session watcher and the worktree cache.
	familiars *familiarService
	// instructions holds the last report of the agents' instruction files.
	instructions *instructionsCache
	// proposals holds the proposed changes to them.
	proposals *proposal.Store
	// passes has an agent make them, one at a time.
	passes *pass.Runner
	// agents are the repositories marked as having an agent session: see agentRepoIDs.
	agents agentSessions

	// PR cache
	prCache     []prItem
	prCacheTime time.Time
	// prCacheAsked is when the fetch of prCache began.
	prCacheAsked time.Time
	prCacheMu    sync.RWMutex
	prRefreshing bool

	// badges holds what gh said about branches that prCache does not cover.
	badges badgeCache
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

// serverDeps holds what New and NewWithDeps set differently.
type serverDeps struct {
	cfg       *config.Config
	git       GitService
	scanner   Scanner
	save      ConfigSaver
	cfgSource *configSource // nil when the config lives only in memory
	logWriter io.Writer
	version   string

	capabilities platform.Capabilities

	runesDir         string
	aspectsDir       string
	usageDir         string // empty keeps usage in memory
	notificationsDir string

	sessions      *session.Store
	terminals     *terminal.Manager
	securityStore *security.Store
	syncStates    *syncstate.Store
	proposals     *proposal.Store
	// securityScanLog and securityFixLog may be nil to log nothing.
	securityScanLog func(format string, args ...any)
	securityFixLog  func(format string, args ...any)

	jobStore *jobs.Store
	jobQueue jobs.Queue
}

// newServer does the wiring shared by New and NewWithDeps. The caller still has
// to set up the familiars and the routes, which depend on its own options.
func newServer(d serverDeps) *Server {
	s := &Server{
		cfg:           d.cfg,
		git:           d.git,
		scanner:       d.scanner,
		save:          d.save,
		cfgSource:     d.cfgSource,
		httpClient:    http.DefaultClient,
		logWriter:     d.logWriter,
		version:       d.version,
		capabilities:  d.capabilities,
		runeManager:   plugin.NewManager(d.runesDir),
		aspectManager: plugin.NewAspectManager(d.aspectsDir),
		sessions:      d.sessions,
		limiter:       NewCommandLimiter(jobs.MaxCommandsPerRepo, jobs.MaxCommands),
		locks:         repolock.New(),
		work:          background.NewGroup(),
		terminals:     d.terminals,
		docs:          docserver.NewManager(),
		usage:         usage.NewStore(d.usageDir, usage.WithLogger(prefixedLog(d.logWriter, "usage: "))),
		securityStore: d.securityStore,
		syncStates:    d.syncStates,
		notifStore:    notification.NewStore(d.notificationsDir),
		instructions:  newInstructionsCache(),
		proposals:     d.proposals,
	}
	s.passes = s.newPassRunner()
	s.securityScanner = security.NewScanner(d.securityStore, d.securityScanLog)
	s.securityFixer = security.NewFixer(s.securityScanner, d.securityStore, d.securityFixLog)
	s.notifStore.SetLogger(prefixedLog(d.logWriter, "notifications: "))
	s.syncStates.SetLogger(prefixedLog(d.logWriter, "sync state: "))
	s.jobs = jobs.NewManager(d.jobStore, d.jobQueue, s.tracksRepo, prefixedLog(d.logWriter, "jobs: "))

	s.jobs.UseCantrips(s.findCantrip)
	s.securityFixer.SetStopJob(s.stopFixJob)
	s.securityFixer.RecoverStaleFixes(s.isJob)
	s.jobs.SwitchedBy(s.jobsEnabled)

	// Notification system: event bus → store (persistence) + hub (push)
	bus := s.startNotifications()

	s.jobs.SaveEnded(s.saveEndedJob)
	s.jobs.OnEnd(s.publishJobEnded)
	// Wire event bus to security subsystems so they emit notifications.
	s.securityScanner.SetEventBus(bus)
	s.securityFixer.SetEventBus(bus)
	return s
}

// prefixedLog returns a logger that writes one line per call to w.
func prefixedLog(w io.Writer, prefix string) func(format string, args ...any) {
	return func(format string, args ...any) {
		_, _ = fmt.Fprintf(w, prefix+format+"\n", args...)
	}
}

// New creates the server the daemon runs, backed by the user's own files.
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
	s := newServer(serverDeps{
		cfg:              cfg,
		git:              defaultGitService{},
		scanner:          defaultScanService{},
		save:             config.Save,
		cfgSource:        newConfigSource(config.Reload, config.ModTime),
		logWriter:        logWriter,
		version:          version,
		capabilities:     platform.Current(),
		runesDir:         runesDir,
		aspectsDir:       aspectsDir,
		usageDir:         config.ConfigDir(),
		notificationsDir: config.ConfigDir(),
		sessions:         session.NewStore(cfg.MaxSessionSizeMB),
		terminals:        terminal.NewManager(30 * time.Minute),
		securityStore:    security.NewStore(),
		syncStates:       syncstate.NewStore(),
		proposals:        proposal.NewStore(),
		securityScanLog:  prefixedLog(logWriter, "security: "),
		securityFixLog:   prefixedLog(logWriter, "security-fix: "),
		jobStore:         jobs.NewStore(),
		jobQueue:         defaultJobQueue(),
	})
	s.copilotModels = copilotmodels.NewLister()
	s.securityFixer.SetAgentProvider(s.resolveFixAgent)
	s.initFamiliars(defaultSessionSource(s.logf), familiar.DefaultLineageDirs(), s.triggerPRRefresh)
	s.initRebaseAssist(config.ConfigDir())

	for _, o := range opts {
		o(s)
	}
	s.setupRoutes()
	return s
}

// NewWithDeps creates a server with injected dependencies (used in tests).
func NewWithDeps(cfg *config.Config, gitSvc GitService, scanSvc Scanner, saver ConfigSaver, opts ...TestOption) *Server {
	to := testOptions{
		version:      "dev",
		capabilities: platform.Current(),
	}
	for _, o := range opts {
		o(&to)
	}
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
	secStore := security.NewStore()
	if to.securityDir != "" {
		secStore = security.NewStoreWithDir(to.securityDir)
	}
	syncStates := syncstate.NewStore()
	if to.syncStateDir != "" {
		syncStates = syncstate.NewStoreWithDir(to.syncStateDir)
	}
	if to.jobQueue == nil {
		to.jobQueue = defaultJobQueue()
	}
	jobStore := jobs.NewStore()
	if to.jobsDir != "" {
		jobStore = jobs.NewStoreWithDir(to.jobsDir)
	}
	s := newServer(serverDeps{
		cfg:              cfg,
		git:              gitSvc,
		scanner:          scanSvc,
		save:             saver,
		logWriter:        os.Stderr,
		version:          to.version,
		capabilities:     to.capabilities,
		runesDir:         to.runeDir,
		aspectsDir:       to.aspectDir,
		notificationsDir: to.runeDir, // reuse temp dir in tests
		sessions:         sessions,
		terminals:        to.terminals,
		securityStore:    secStore,
		syncStates:       syncStates,
		jobStore:         jobStore,
		jobQueue:         to.jobQueue,
		proposals:        proposal.NewStoreWithDir(filepath.Join(to.runeDir, "instruction-proposals")), // reuse temp dir in tests
	})
	s.authToken = to.authToken
	if to.sessionSource == nil {
		// Never the developer's own registry.
		to.sessionSource = noSessions{}
	}
	s.initFamiliars(to.sessionSource, to.lineageDirs, nil)
	s.initRebaseAssist(to.runeDir) // reuse temp dir in tests

	s.setupRoutes()
	return s
}

// SetScheduler attaches a scheduler for auto-refresh functionality, before it
// starts. It shares the server's repository locks and, if there is one, its event
// bus. Each scheduled run is followed by a scan of the repositories it changed and
// by the automatic worktree prune.
func (s *Server) SetScheduler(sched *scheduler.Scheduler) {
	s.scheduler = sched
	sched.SetLocks(s.locks)
	sched.SetSyncStates(s.syncStates)
	sched.SetSync(s.scheduledSync)
	sched.SetAfterSync(s.afterScheduledSync)
	if s.eventBus != nil {
		sched.SetEventBus(s.eventBus)
	}
}

// afterScheduledSync does for a scheduled run what follows a sync from the
// dashboard, and then prunes worktrees if that is on.
func (s *Server) afterScheduledSync(ctx context.Context, synced scheduler.Synced) {
	if len(synced.Changed) > 0 {
		s.followSyncs(synced.Changed, synced.Changed)
	}
	s.autoPruneWorktrees(ctx, synced.OK, synced.Failed)
}

// Handler returns the HTTP handler (for testing with httptest).
func (s *Server) Handler() http.Handler {
	return s.router
}

// startNotifications wires the event bus to the store (persistence), the hub
// (push) and the digester, and returns the bus.
func (s *Server) startNotifications() *notification.EventBus {
	bus := notification.NewEventBus()
	s.eventBus = bus
	s.notifHub = notification.NewHub()
	s.notifUnsubscribe = []func(){
		s.notifStore.SubscribeToBus(bus),
		s.notifHub.SubscribeToBusWithPreferences(bus, s.notificationPrefs),
	}
	go s.notifHub.Run(context.Background())
	s.notifDigester = notification.NewDigester(bus, s.notificationPrefs)
	s.notifDigester.Start()
	return bus
}
