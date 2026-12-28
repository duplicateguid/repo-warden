package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"syscall"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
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

func serveForeground(opts foregroundServeConfig) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := newForegroundServer(opts.cfg, opts.authToken, opts.logWriter,
		server.WithHostsPinned(opts.hostsPinned))
	sched := scheduler.New(git.DefaultRunner(), opts.logWriter)
	srv.SetScheduler(sched)
	srv.SetUpdateApplied(func(tag string) {
		restartAfterUpdate(ctx, srv, opts.logWriter, opts.runningAsService, tag)
	})
	updateDone := startForegroundBackgroundWork(
		ctx, opts.cfg, srv, sched, opts.logWriter, opts.runningAsService)

	httpServer := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", opts.addr, opts.port),
		Handler: srv.Handler(),
	}
	defer srv.Close()
	startPrivilegedListener(httpServer, opts.bareListener, opts.tls)
	return runForegroundHTTPServer(ctx, httpServer, sched, opts.tls, updateDone)
}

// startPrivilegedListener additionally serves the already-bound low-port
// listener, so a bare http(s)://arcanum URL works without any port suffix. The
// configured high port keeps listening either way, so existing bookmarks and
// API clients are unaffected. A nil listener means the bare URL is unavailable
// and only the configured port is served.
func startPrivilegedListener(httpServer *http.Server, ln net.Listener, tlsConfig foregroundTLSConfig) {
	if ln == nil {
		return
	}
	go func() {
		if tlsConfig.enabled {
			_ = httpServer.ServeTLS(ln, tlsConfig.certFile, tlsConfig.keyFile)
			return
		}
		_ = httpServer.Serve(ln)
	}()
}

func newForegroundServer(cfg *config.Config, authToken string, logWriter io.Writer, extra ...server.ServerOption) *server.Server {
	opts := []server.ServerOption{
		server.WithAuthToken(authToken),
		server.WithAllowedOrigins(cfg.AllowedOrigins),
	}
	return server.New(cfg, logWriter, Version, append(opts, extra...)...)
}

func runForegroundHTTPServer(
	ctx context.Context,
	httpServer *http.Server,
	sched *scheduler.Scheduler,
	tlsConfig foregroundTLSConfig,
	updateDone <-chan struct{},
) error {
	go func() {
		<-ctx.Done()
		sched.Stop()
		<-updateDone
		// ctx is already cancelled here, so detach cancellation (keeping any
		// values) to let the server drain in-flight requests gracefully.
		_ = httpServer.Shutdown(context.WithoutCancel(ctx))
	}()

	var err error
	if tlsConfig.enabled {
		err = httpServer.ListenAndServeTLS(tlsConfig.certFile, tlsConfig.keyFile)
	} else {
		err = httpServer.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
