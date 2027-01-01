//go:build linux

package jobs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/terminal"
)

// pageWait is how long a page waits for what it is to get.
const pageWait = 10 * time.Second

// hostingQueue is a pueue that runs its tasks at once. A Runner does their work in
// this process, as `arc job run` does in one of its own, and goes on whatever
// happens to the Manager that made the job.
type hostingQueue struct {
	*fakeQueue
	store   *Store
	tracked Tracked
	logDir  string
	// setUp gives a Runner what it runs.
	setUp func(*Runner)

	tasks   sync.Mutex
	stops   map[string]context.CancelFunc
	running sync.WaitGroup
}

// newHosting returns a Manager whose jobs run, for the repositories given.
func newHosting(t *testing.T, setUp func(*Runner), repos ...string) (*Manager, *hostingQueue) {
	t.Helper()
	m, queue := newManager(t, repos...)
	q := &hostingQueue{
		fakeQueue: queue, store: m.store, logDir: t.TempDir(), setUp: setUp,
		tracked: func(path string) bool { return slices.Contains(repos, path) },
		stops:   map[string]context.CancelFunc{},
	}
	m.queue = q
	t.Cleanup(q.stopAll)
	return m, q
}

func (q *hostingQueue) Add(ctx context.Context, group pueue.Group, id string) (int, error) {
	taskID, err := q.fakeQueue.Add(ctx, group, id)
	if err != nil {
		return 0, err
	}
	log, err := os.Create(filepath.Join(q.logDir, id))
	if err != nil {
		return 0, err
	}
	q.mu.Lock()
	q.logs[id] = log.Name()
	q.mu.Unlock()
	q.set(id, pueue.StateRunning)

	running, stop := context.WithCancel(context.Background())
	q.tasks.Lock()
	q.stops[id] = stop
	q.tasks.Unlock()
	runner := NewRunner(q.store, q.tracked, q.forgetProcess, log)
	q.setUp(runner)
	q.running.Go(func() {
		defer stop()
		_ = runner.Run(running, id) // it is in the record and the log
		_ = log.Close()
		q.set(id, pueue.StateDone)
	})
	return taskID, nil
}

// forgetProcess takes the process of a runner off the record: it is that of the
// tests, which nothing may kill.
func (q *hostingQueue) forgetProcess(_ context.Context, id string) {
	_, _ = q.store.Update(id, func(rec *Record) error { rec.Runner = nil; return nil })
}

// Terminate has the context of the runner end, as a signal does.
func (q *hostingQueue) Terminate(ctx context.Context, id string) error {
	q.tasks.Lock()
	if stop := q.stops[id]; stop != nil {
		stop()
	}
	q.tasks.Unlock()
	return q.fakeQueue.Terminate(ctx, id)
}

func (q *hostingQueue) stopAll() {
	q.tasks.Lock()
	for _, stop := range q.stops {
		stop()
	}
	q.tasks.Unlock()
	q.running.Wait()
}

// shortConfigDir is a configuration directory whose path leaves room for the name
// of a socket, which t.TempDir, with the name of the test in it, need not.
func shortConfigDir(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "j")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("XDG_CONFIG_HOME", dir)
}

// page is a page that is attached to a session.
type page struct {
	t     *testing.T
	conn  *websocket.Conn
	shown strings.Builder
}

func attach(t *testing.T, m *Manager, id string) *page {
	t.Helper()
	conn, err := m.AttachSession(t.Context(), id)
	if err != nil {
		t.Fatalf("AttachSession() = %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &page{t: t, conn: conn}
}

// next reads one message, which is nil for output.
func (p *page) next() *terminal.Message {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(pageWait)); err != nil {
		p.t.Fatal(err)
	}
	kind, data, err := p.conn.ReadMessage()
	if err != nil {
		p.t.Fatalf("reading from the session: %v, after %q", err, p.shown.String())
	}
	if kind == websocket.BinaryMessage {
		p.shown.Write(data)
		return nil
	}
	return parseMessage(p.t, data)
}

// until reads until the page has shown text.
func (p *page) until(text string) {
	p.t.Helper()
	for !strings.Contains(p.shown.String(), text) {
		if message := p.next(); message != nil && message.Type != terminal.MessageSession {
			p.t.Fatalf("got %s before %q, after %q", message.Type, text, p.shown.String())
		}
	}
}

// end reads up to the last message and returns its type.
func (p *page) end() string {
	p.t.Helper()
	for {
		if message := p.next(); message != nil && message.Type != terminal.MessageSession {
			return message.Type
		}
	}
}

func (p *page) enter(line string) {
	p.t.Helper()
	if err := p.conn.WriteMessage(websocket.BinaryMessage, []byte(line+"\n")); err != nil {
		p.t.Fatal(err)
	}
}
