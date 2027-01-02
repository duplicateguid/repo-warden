package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/server"
)

// foregroundServeConfig bundles the parameters serveForeground needs. They are
// grouped into a struct rather than passed positionally because the list had
// grown long enough that call sites became order-sensitive and unreadable.
type foregroundServeConfig struct {
	cfg              *config.Config
	addr             string
	port             int
	authToken        string
	tls              foregroundTLSConfig
	logWriter        io.Writer
	runningAsService bool
	bareListener     net.Listener
	hostsPinned      bool
}

// readHeaderTimeout bounds how long a client may take to send its request
// headers, so that one that never does cannot hold a connection for good.
const readHeaderTimeout = 10 * time.Second

// serveForeground runs the daemon until a signal, the end of parent or a
// failure, and returns once it has wound down. See lifecycle for how.
func serveForeground(parent context.Context, opts foregroundServeConfig) error {
	stopping, hurry, release := watchStopSignals(parent)
	defer release()
	ctx, fail := context.WithCancelCause(stopping)
	defer fail(nil)

	srv := newForegroundServer(opts.cfg, opts.authToken, opts.logWriter,
		server.WithHostsPinned(opts.hostsPinned))
	sched := scheduler.New(git.DefaultRunner(), opts.logWriter)
	srv.SetScheduler(sched)
	life := newLifecycle(opts, srv, hurry, fail)
	srv.SetUpdateApplied(func(tag string) { life.restartAfterUpdate(ctx, tag) })
	updateDone := startForegroundBackgroundWork(ctx, opts.cfg, sched, life)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", opts.addr, opts.port),
		Handler:           srv.Handler(),
		BaseContext:       srv.BaseContext,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	// The rebases that an agent had when a daemon last ended are rolled back by
	// the one that has the port: a second daemon must leave them alone. The same
	// goes for the jobs that nobody looks after.
	bound := func() {
		srv.RecoverRebases()
		srv.WatchJobs()
	}
	runForegroundHTTPServer(ctx, fail, httpServer, opts, bound,
		func() { life.shutdown(httpServer, updateDone) })
	return failure(ctx)
}

// newLifecycle is the lifecycle of the daemon that serves srv, with the
// capabilities of this platform.
func newLifecycle(
	opts foregroundServeConfig,
	srv *server.Server,
	hurry context.Context,
	fail context.CancelCauseFunc,
) *lifecycle {
	return &lifecycle{
		srv: srv, logWriter: opts.logWriter, isService: opts.runningAsService,
		capabilities: platform.Current(), hurry: hurry, fail: fail,
	}
}

// failure is the error that ended ctx, nil if it was a signal.
func failure(ctx context.Context) error {
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		return cause
	}
	return nil
}

// runForegroundHTTPServer serves until ctx ends, then calls shutdown, which has
// to shut httpServer down, and returns once that is done and no listener is left.
// The configured port not being served is a failure, which ends ctx. bound is
// called once the port is had, and not at all when it cannot be.
func runForegroundHTTPServer(
	ctx context.Context,
	fail context.CancelCauseFunc,
	httpServer *http.Server,
	opts foregroundServeConfig,
	bound func(),
	shutdown func(),
) {
	var listeners sync.WaitGroup
	listeners.Go(func() {
		if err := listenAndServe(httpServer, opts.tls, bound); !errors.Is(err, http.ErrServerClosed) {
			fail(err)
		}
	})
	listeners.Go(func() { servePrivilegedListener(httpServer, opts.bareListener, opts.tls, opts.logWriter) })
	<-ctx.Done()
	shutdown()
	listeners.Wait()
}

// listenAndServe binds the address of httpServer, calls bound and serves.
func listenAndServe(httpServer *http.Server, tlsConfig foregroundTLSConfig, bound func()) error {
	ln, err := net.Listen("tcp", httpServer.Addr)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	bound()
	if tlsConfig.enabled {
		return httpServer.ServeTLS(ln, tlsConfig.certFile, tlsConfig.keyFile)
	}
	return httpServer.Serve(ln)
}

// servePrivilegedListener additionally serves the already-bound low-port
// listener, so a bare http(s)://arcanum URL works without any port suffix, and
// returns when the server is shut down. The configured high port keeps listening
// either way, so existing bookmarks and API clients are unaffected, and a failure
// here is only logged. A nil listener means the bare URL is unavailable and only
// the configured port is served.
func servePrivilegedListener(httpServer *http.Server, ln net.Listener, tlsConfig foregroundTLSConfig, logWriter io.Writer) {
	if ln == nil {
		return
	}
	var err error
	if tlsConfig.enabled {
		err = httpServer.ServeTLS(ln, tlsConfig.certFile, tlsConfig.keyFile)
	} else {
		err = httpServer.Serve(ln)
	}
	if !errors.Is(err, http.ErrServerClosed) {
		_, _ = fmt.Fprintf(logWriter, "The bare URL is no longer served: %v\n", err)
	}
}

func newForegroundServer(cfg *config.Config, authToken string, logWriter io.Writer, extra ...server.ServerOption) *server.Server {
	opts := []server.ServerOption{
		server.WithAuthToken(authToken),
		server.WithAllowedOrigins(cfg.AllowedOrigins),
	}
	return server.New(cfg, logWriter, Version, append(opts, extra...)...)
}
