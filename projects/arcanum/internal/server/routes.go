package server

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/auth"
)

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
			r.Use(s.refuseWhileDraining)

			r.Get("/repos", s.handleListRepos)
			r.Get("/repos/{id}/status", s.handleRepoStatus)
			r.Post("/repos/{id}/fetch", s.handleRepoFetch)
			r.Post("/repos/{id}/pull", s.handleRepoPull)
			r.Post("/repos/{id}/switch-to-ssh", s.handleSwitchToSSH)
			r.Post("/repos/{id}/refresh-branches", s.handleRepoRefreshBranches)
			r.Post("/repos/{id}/terminal", s.handleRepoTerminal)
			r.Post("/repos/{id}/open-in-editor", s.handleRepoOpenInEditor)
			r.Post("/repos/{id}/amend", s.handleRepoAmend)
			r.Get("/repos/{id}/last-commit", s.handleRepoLastCommit)
			r.Get("/repos/{id}/pr", s.handleRepoPR)
			r.Post("/repos/{id}/sync", s.handleRepoSync)
			r.Get(routeRebaseAssist, s.handleGetRebaseAssist)
			r.Delete(routeRebaseAssist, s.handleCancelRebaseAssist)
			r.Get("/repos/{id}/worktrees", s.handleListWorktrees)
			r.Delete("/repos/{id}/worktrees", s.refreshingWorktrees(s.handleRemoveWorktree))
			r.Post("/repos/{id}/worktrees/prune", s.refreshingWorktrees(s.handlePruneWorktrees))
			r.Post("/repos/{id}/worktrees/open-in-editor", s.handleWorktreeOpenInEditor)
			r.Get(routeFamiliars, s.handleListFamiliars)
			r.Post(routeFamiliars+"/refresh", s.handleRefreshFamiliars)
			r.Post(routeFamiliars+"/{sessionId}/resume", s.handleResumeFamiliar)
			r.Get(routeInstructions, s.handleGetInstructions)
			r.Post(routeInstructions+"/refresh", s.handleRefreshInstructions)
			r.Get(routeInstructionsSetup, s.handleGetInstructionsSetup)
			r.Post(routeSetupPreview, s.handlePreviewSetup)
			r.Post(routeSetupInstall, s.handleInstallSetup)
			r.Delete(routeSetupInstall, s.handleCancelSetup)
			r.Get(routeSetupStatus, s.handleSetupStatus)
			r.Get(routeInstructionFile, s.handleGetInstructionFile)
			r.Post(routeInstructionFile+"/open", s.handleOpenInstructionFile)
			r.Post(routeInstructionFix, s.handleFixInstructionFinding)
			r.Post(routeInstructionPasses, s.handleStartPass)
			r.Get(routeInstructionPassCurrent, s.handleCurrentPass)
			r.Post(routeInstructionPassCurrent+"/cancel", s.handleCancelPass)
			r.Post(routeAgentSessions, s.handleStartAgentSession)
			r.Post(routeAgentSessions+"/{jobId}/resume", s.handleResumeAgentSession)
			r.Get(routeInstructionProposals, s.handleListProposals)
			r.Get(routeInstructionProposal, s.handleGetProposal)
			r.Post(routeInstructionProposal+"/apply", s.handleApplyProposal)
			r.Post(routeInstructionProposal+"/discard", s.handleDiscardProposal)
			r.Post(routeInstructionProposal+"/undo", s.handleUndoProposal)
			r.Delete(routeInstructionDropped, s.handleDismissDropped)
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
			r.Get("/prs/badges", s.handlePRBadges)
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

			// Background jobs
			r.Get(routeJobs, s.handleListJobs)
			r.Get(routeJobs+"/runtime", s.handleJobRuntime)
			r.Get(routeJob, s.handleGetJob)
			r.Delete(routeJob, s.handleDeleteJob)
			r.Get(routeJob+"/output", s.handleJobOutput)
			r.Post(routeJob+"/cancel", s.handleCancelJob)
			r.Post(routeJob+"/changed", s.handleJobChanged)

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
	r.Get("/ws/terminal/agent", func(w http.ResponseWriter, r *http.Request) {
		if !s.wsAuthorized(w, r) {
			return
		}
		s.handleAgentTerminalWS(w, r)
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
