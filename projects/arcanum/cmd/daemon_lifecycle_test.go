package cmd

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/background"
)

// endBudget is far above what the end of a daemon with nothing to do takes.
const endBudget = 10 * time.Second

// lockedLog is a log that background work can write to while a test reads it.
type lockedLog struct {
	mu  sync.Mutex
	log strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.log.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.log.String()
}

func requireEnd(t *testing.T, what string, ended <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), endBudget)
	defer cancel()
	if !background.Wait(ctx, ended) {
		t.Fatalf("%s did not end within %s", what, endBudget)
	}
}

func TestOnStopSignals(t *testing.T) {
	signals := make(chan os.Signal)
	reset := make(chan struct{})
	stopping, hurry, release := onStopSignals(t.Context(), signals, func() { close(reset) })
	defer release()

	signals <- syscall.SIGTERM
	requireEnd(t, "stopping, after the first signal,", stopping.Done())
	if hurry.Err() != nil {
		t.Fatal("the first signal is taken for the second")
	}
	signals <- syscall.SIGINT
	requireEnd(t, "hurry, after the second signal,", hurry.Done())
	// From here on a signal ends the process.
	requireEnd(t, "the handling of signals", reset)
}

func TestOnStopSignalsWithoutASignal(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	reset := make(chan struct{})
	stopping, hurry, release := onStopSignals(parent, nil, func() { close(reset) })
	cancel()
	requireEnd(t, "stopping, with its parent,", stopping.Done())
	if hurry.Err() != nil {
		t.Error("the end of the parent hurries")
	}
	release()
	release()
	requireEnd(t, "the handling of signals", reset)
}

func TestStopSignals(t *testing.T) {
	if got := stopSignals(false); !slices.Contains(got, os.Signal(syscall.SIGHUP)) {
		t.Errorf("stopSignals() = %v, want a closed terminal to stop the daemon", got)
	}
	if got := stopSignals(true); slices.Contains(got, os.Signal(syscall.SIGHUP)) {
		t.Errorf("stopSignals() under nohup = %v, want SIGHUP left alone", got)
	}
}

func TestFailure(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		cause error
		want  error
	}{
		{name: "a signal"},
		{name: "an error", cause: boom, want: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fail := context.WithCancelCause(t.Context())
			fail(tt.cause)
			if got := failure(ctx); !errors.Is(got, tt.want) {
				t.Errorf("failure() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRunForegroundHTTPServerFinishesRequests stops a server with a request
// under way on each listener. Listening ends at once, but the function has to
// return only when the requests have been answered.
func TestRunForegroundHTTPServerFinishesRequests(t *testing.T) {
	bare, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, life, log := newTestLifecycle(t, false)
	entered, answer := make(chan struct{}, 2), make(chan struct{})
	httpServer := &http.Server{
		Addr: net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t))), ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			entered <- struct{}{}
			<-answer
			_, _ = io.WriteString(w, "done")
		}),
	}
	returned := make(chan struct{})
	var bound atomic.Int32
	noUpdates := make(chan struct{})
	close(noUpdates)
	go func() {
		defer close(returned)
		runForegroundHTTPServer(ctx, life.fail, httpServer, foregroundServeConfig{bareListener: bare, logWriter: log},
			func() { bound.Add(1) }, func() { life.shutdown(httpServer, noUpdates) })
	}()

	answers := make(chan string, 2)
	for _, address := range []string{httpServer.Addr, bare.Addr().String()} {
		go func() { answers <- getEventually(address) }()
	}
	<-entered
	<-entered
	life.fail(nil)
	select {
	case <-returned:
		t.Fatal("returned with requests under way")
	case <-time.After(100 * time.Millisecond):
	}
	if got := bound.Load(); got != 1 {
		t.Errorf("bound called %d times, want once", got)
	}
	close(answer)
	requireEnd(t, "the server", returned)
	for range 2 {
		if got := <-answers; got != "done" {
			t.Errorf("answer = %q, want the request finished", got)
		}
	}
	if strings.Contains(log.String(), "WARNING") {
		t.Errorf("log = %q, want a clean end", log)
	}
}

// getEventually returns the body of the answer, or the last error.
func getEventually(address string) string {
	failed := ""
	for end := time.Now().Add(endBudget); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		resp, err := http.Get("http://" + address)
		if err != nil {
			failed = err.Error()
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return string(body)
	}
	return failed
}

func TestRunForegroundHTTPServerThatCannotListen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	ctx, fail := context.WithCancelCause(t.Context())
	httpServer := &http.Server{Addr: taken.Addr().String(), ReadHeaderTimeout: readHeaderTimeout}
	shutdowns := 0

	runForegroundHTTPServer(ctx, fail, httpServer, foregroundServeConfig{},
		func() { t.Error("bound was called for a port that is taken") }, func() { shutdowns++ })

	if err := failure(ctx); !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("failure() = %v, want the address in use", err)
	}
	if shutdowns != 1 {
		t.Errorf("shut down %d times, want once", shutdowns)
	}
}

func TestServePrivilegedListenerLogsAFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
	log := &lockedLog{}
	servePrivilegedListener(&http.Server{ReadHeaderTimeout: readHeaderTimeout}, ln, foregroundTLSConfig{}, log)
	if !strings.Contains(log.String(), "no longer served") {
		t.Errorf("log = %q, want the failure", log)
	}
}
