package server

import (
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/terminal"
)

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

// TestOption configures optional overrides for NewWithDeps.
type TestOption func(*testOptions)

type testOptions struct {
	runeDir      string
	aspectDir    string
	sessionDir   string
	securityDir  string
	syncStateDir string
	version      string
	authToken    string
	terminals    *terminal.Manager

	capabilities  platform.Capabilities
	sessionSource familiar.Source
	lineageDirs   familiar.LineageDirs

	jobsDir  string
	jobQueue jobs.Queue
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

// WithSyncStateDir overrides the directory of the blocked repositories' records
// (useful for test isolation).
func WithSyncStateDir(dir string) TestOption {
	return func(o *testOptions) {
		o.syncStateDir = dir
	}
}

// WithVersion overrides the version string reported by the server.
func WithVersion(v string) TestOption {
	return func(o *testOptions) {
		o.version = v
	}
}

// WithCapabilities makes the server behave as on another platform, for example
// platform.For(platform.Darwin). The default is the platform the test runs on.
func WithCapabilities(c platform.Capabilities) TestOption {
	return func(o *testOptions) {
		o.capabilities = c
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

// WithTestLineageDirs sets where test servers read session lineage from. By
// default they read none.
func WithTestLineageDirs(dirs familiar.LineageDirs) TestOption {
	return func(o *testOptions) {
		o.lineageDirs = dirs
	}
}

// WithTestJobs sets where test servers keep jobs, and what runs their tasks. By
// default the latter is the pueue of the machine, which tests do not have.
func WithTestJobs(dir string, queue jobs.Queue) TestOption {
	return func(o *testOptions) {
		o.jobsDir = dir
		o.jobQueue = queue
	}
}
