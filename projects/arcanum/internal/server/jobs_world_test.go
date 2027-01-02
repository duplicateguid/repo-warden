//go:build linux

package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/security"
)

const (
	worldPRURL = "https://github.com/o/r/pull/7"
	worldCVE   = "CVE-2024-0001"
	// agentStart is in front of the arguments in the record of an agent, each of
	// which is ended by a NUL.
	agentStart = "start\x00"
	// talkingAgent stands in for an agent: it repeats what it is told, until bye.
	talkingAgent = `#!/bin/sh
{ printf 'start\0'; printf '%s\0' "$@"; } >>"$AGENT_RECORD"
echo ready
while read -r line; do
	echo "got $line"
	if [ "$line" = bye ]; then exit 0; fi
done
`
	// fixes is a fix agent that changes a file, once it may go on.
	fixes = `echo "agent at work"; echo fixed >dep.txt; while [ -e "$FIX_WAITS" ]; do sleep 0.02; done`
)

// worldQueue is a pueue that outlives the servers, and runs each task at once, in
// this process: see hostingQueue in internal/jobs.
type worldQueue struct {
	jobs.Queue // what is not below is not called
	world      *jobWorld
	logDir     string

	mu    sync.Mutex
	tasks []pueue.Task
	stops map[string]context.CancelFunc
	// holds has tasks wait instead, and broken has everything fail.
	holds, broken bool
	running       sync.WaitGroup
}

func (q *worldQueue) Installed(context.Context) (string, error) { return "4.0.5", nil }

func (q *worldQueue) Running(ctx context.Context) bool { return q.Ensure(ctx) == nil }

func (q *worldQueue) Ensure(context.Context) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.broken {
		return errPueue
	}
	return nil
}

func (q *worldQueue) EnsureGroup(context.Context, pueue.Group, int) error { return nil }

func (q *worldQueue) StartGroup(context.Context, pueue.Group) error { return nil }

func (q *worldQueue) Status(context.Context) (*pueue.Status, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.broken {
		return nil, errPueue
	}
	return &pueue.Status{Tasks: slices.Clone(q.tasks)}, nil
}

// hold has the tasks that are added from now on wait.
func (q *worldQueue) hold() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.holds = true
}

func (q *worldQueue) setBroken(broken bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.broken = broken
}

func (q *worldQueue) index(id string) int {
	return slices.IndexFunc(q.tasks, func(task pueue.Task) bool { return task.JobID == id })
}

func (q *worldQueue) set(id string, state pueue.State) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i := q.index(id); i >= 0 {
		q.tasks[i].State = state
	}
}

func (q *worldQueue) Add(_ context.Context, group pueue.Group, id string) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	task := pueue.Task{ID: len(q.tasks), JobID: id, Group: group, State: pueue.StateQueued}
	if !q.holds {
		log, err := os.Create(filepath.Join(q.logDir, id))
		if err != nil {
			return 0, err
		}
		task.State = pueue.StateRunning
		ctx, stop := context.WithCancel(context.Background())
		q.stops[id] = stop
		runner := q.world.runner(log)
		q.running.Go(func() {
			defer stop()
			_ = runner.Run(ctx, id) // it is in the record and the log
			_ = log.Close()
			q.set(id, pueue.StateDone)
		})
	}
	q.tasks = append(q.tasks, task)
	return task.ID, nil
}

func (q *worldQueue) signal(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.index(id)
	switch {
	case i < 0:
		return pueue.ErrNoTask
	case !q.tasks[i].State.Active():
		return pueue.ErrNotRunning
	}
	q.stops[id]()
	return nil
}

func (q *worldQueue) Terminate(_ context.Context, id string) error { return q.signal(id) }

func (q *worldQueue) Kill(_ context.Context, id string) error { return q.signal(id) }

func (q *worldQueue) Remove(_ context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := q.index(id)
	switch {
	case i < 0:
		return pueue.ErrNoTask
	case q.tasks[i].State.Active():
		return pueue.ErrRunning
	}
	q.tasks = slices.Delete(q.tasks, i, i+1)
	return nil
}

func (q *worldQueue) OpenLog(_ context.Context, id string, offset int64) (io.ReadSeekCloser, error) {
	file, err := os.Open(filepath.Join(q.logDir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, pueue.ErrNoLog
	}
	if err != nil {
		return nil, err
	}
	_, err = file.Seek(offset, io.SeekStart)
	return file, err
}

// prints has the log of a job hold text, as if the job had printed it.
func (q *worldQueue) prints(t *testing.T, id, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(q.logDir, id), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// jobWorld is a machine on which jobs run while servers come and go.
type jobWorld struct {
	t     *testing.T
	queue *worldQueue
	store *jobs.Store
	fixes *security.Store
	repo  string
	home  string
	// record has what the agent was started with, and waits is there for as long
	// as the agent of a fix is not to end.
	record, waits string
	jobsDir       string
	securityDir   string
	sessions      *fakeSource

	mu  sync.Mutex
	srv *Server
	ts  *httptest.Server
}

// newJobWorld returns a world with a server that looks after its jobs.
func newJobWorld(t *testing.T) *jobWorld {
	t.Helper()
	// The path of a socket has to be short, which t.TempDir need not be.
	configDir, err := os.MkdirTemp("", "w")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(configDir) })
	w := &jobWorld{
		t: t, home: resolvedTempDir(t), jobsDir: t.TempDir(), securityDir: t.TempDir(),
		repo: filepath.Join(resolvedTempDir(t), "repo"), sessions: &fakeSource{},
	}
	w.record, w.waits = filepath.Join(w.home, "record"), filepath.Join(w.home, "waits")
	w.store, w.fixes = jobs.NewStoreWithDir(w.jobsDir), security.NewStoreWithDir(w.securityDir)
	w.queue = &worldQueue{world: w, logDir: t.TempDir(), stops: map[string]context.CancelFunc{}}

	bin := filepath.Join(w.home, ".local", "bin")
	for _, dir := range []string{bin, filepath.Join(w.home, ".claude"), filepath.Join(w.home, ".copilot")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range agentcli.Supported() {
		writeExecutable(t, bin, string(name), talkingAgent)
	}
	writeExecutable(t, bin, "login", "#!/bin/sh\neval \"$3\"\n")
	// Of the programs of a fix only the agent, gh and the scan are stand-ins.
	shims := t.TempDir()
	writeExecutable(t, shims, "bash", `#!/bin/sh
case "$3" in
"claude "*) `+fixes+` ;;
"gh pr create"*) echo `+worldPRURL+` ;;
"gh "*|*"gol "*) ;;
*) exec sh -c "$3" ;;
esac
`)
	for name, value := range map[string]string{
		"XDG_CONFIG_HOME": configDir, "HOME": w.home, "SHELL": filepath.Join(bin, "login"),
		agentRecordEnv: w.record, "FIX_WAITS": w.waits,
		"PATH":            shims + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
	} {
		t.Setenv(name, value)
	}
	w.makeRepo()
	t.Cleanup(w.end)
	w.start()
	return w
}

func (w *jobWorld) git(args ...string) string {
	w.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", w.repo, "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (w *jobWorld) makeRepo() {
	w.t.Helper()
	if err := os.MkdirAll(w.repo, 0o755); err != nil {
		w.t.Fatal(err)
	}
	remote := filepath.Join(filepath.Dir(w.repo), "remote.git")
	w.git("init", "-q", "-b", "main")
	w.git("init", "-q", "--bare", "-b", "main", remote)
	w.git("config", "commit.gpgsign", "false")
	w.git("commit", "-q", "--allow-empty", "-m", "init")
	w.git("remote", "add", "origin", remote)
	w.git("push", "-q", "origin", "main")
}

func (w *jobWorld) id() string { return git.PathToID(w.repo) }

// runner does the work of a job, and tells whichever server there is then.
func (w *jobWorld) runner(log io.Writer) *jobs.Runner {
	notify := func(_ context.Context, id string) {
		// Its process is that of the tests, which nothing may kill.
		_, _ = w.store.Update(id, func(rec *jobs.Record) error { rec.Runner = nil; return nil })
		if srv := w.server(); srv != nil {
			_ = srv.jobs.Changed(id)
		}
	}
	runner := jobs.NewRunner(w.store, func(path string) bool { return path == w.repo }, notify, log)
	runner.UseSessions(AgentSessionCommand)
	runner.UseFixer(func() *security.Fixer {
		return security.NewFixer(security.NewScanner(w.fixes, nil), w.fixes, nil)
	})
	return runner
}

func (w *jobWorld) server() *Server {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.srv
}

// start starts a server on the files that are there, as the daemon does.
func (w *jobWorld) start() {
	w.t.Helper()
	mock := &mockGit{getRepoInfo: func(string) (*git.RepoInfo, error) { return &git.RepoInfo{Branch: "main"}, nil }}
	srv := NewWithDeps(&config.Config{AgentCLI: string(agentcli.Claude), Repos: []config.RepoEntry{{Path: w.repo}}},
		mock, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(w.t.TempDir(), w.t.TempDir()), WithSecurityDir(w.securityDir), WithSessionDir(w.t.TempDir()),
		WithSyncStateDir(w.t.TempDir()), WithTestJobs(w.jobsDir, w.queue), WithTestSessionSource(w.sessions))
	srv.logWriter = io.Discard
	srv.instructions.options = func() (instructions.Options, error) { return instructions.Options{Home: w.home}, nil }
	ts := httptest.NewUnstartedServer(srv.Handler())
	ts.Config.BaseContext = srv.BaseContext
	ts.Start()
	w.mu.Lock()
	w.srv, w.ts = srv, ts
	w.mu.Unlock()
	srv.WatchJobs()
}

// stop stops the server, as the daemon is stopped.
func (w *jobWorld) stop() {
	w.t.Helper()
	w.mu.Lock()
	srv, ts := w.srv, w.ts
	w.srv, w.ts = nil, nil
	w.mu.Unlock()
	if srv == nil {
		return
	}
	begin := time.Now()
	if !srv.Drain(expired, 0, famWait) {
		w.t.Error("the server did not stop in time")
	}
	ts.Close()
	srv.Close()
	if took := time.Since(begin); took > famWait {
		w.t.Errorf("the server took %s to stop", took)
	}
}

// end is the end of the world: the servers, then the jobs.
func (w *jobWorld) end() {
	w.stop()
	w.queue.mu.Lock()
	for _, stop := range w.queue.stops {
		stop()
	}
	w.queue.mu.Unlock()
	w.queue.running.Wait()
}

func (w *jobWorld) do(method, path, body string) *httptest.ResponseRecorder {
	return serveRecorder(w.server(), method, path, body)
}

func (w *jobWorld) await(id string, want jobs.State) *jobs.Record {
	w.t.Helper()
	var rec *jobs.Record
	eventually(w.t, fmt.Sprintf("the job is not %s", want), func() bool {
		rec, _ = w.store.Get(id)
		return rec != nil && rec.State == want
	})
	return rec
}

// create makes a job that no task runs.
func (w *jobWorld) create(job jobs.Job) string {
	w.t.Helper()
	rec, err := w.store.Create(jobs.Record{Job: job})
	if err != nil {
		w.t.Fatal(err)
	}
	return rec.ID
}

func (w *jobWorld) startSession(kind string) string {
	w.t.Helper()
	rr := w.do(http.MethodPost, "/api"+routeAgentSessions, fmt.Sprintf(`{"repoId":%q,"kind":%q}`, w.id(), kind))
	requireStatus(w.t, rr, http.StatusOK)
	return decode[agentSessionResponse](w.t, rr).JobID
}

// runs are the arguments of each start of the agent.
func (w *jobWorld) runs(count int) [][]string {
	w.t.Helper()
	var starts []string
	eventually(w.t, fmt.Sprintf("the agent was not started %d times", count), func() bool {
		data, _ := os.ReadFile(w.record)
		starts = strings.Split(string(data), agentStart)[1:]
		return len(starts) >= count && strings.HasSuffix(string(data), "\x00")
	})
	if len(starts) != count {
		w.t.Fatalf("the agent was started %d times, want %d", len(starts), count)
	}
	var runs [][]string
	for _, start := range starts {
		runs = append(runs, strings.Split(strings.TrimSuffix(start, "\x00"), "\x00"))
	}
	return runs
}

// worldPage is a page that is attached to a session, through a server.
type worldPage struct {
	t     *testing.T
	conn  *websocket.Conn
	shown strings.Builder
}

func (w *jobWorld) dial(jobID string) (*websocket.Conn, *http.Response, error) {
	w.mu.Lock()
	url := "ws" + strings.TrimPrefix(w.ts.URL, "http") + "/ws/terminal/agent?job=" + jobID
	w.mu.Unlock()
	return websocket.DefaultDialer.Dial(url, nil)
}

func (w *jobWorld) attach(jobID string) *worldPage {
	w.t.Helper()
	conn, _, err := w.dial(jobID)
	if err != nil {
		w.t.Fatalf("dial: %v", err)
	}
	w.t.Cleanup(func() { _ = conn.Close() })
	return &worldPage{t: w.t, conn: conn}
}

// until reads until the page has shown text.
func (p *worldPage) until(text string) {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(2 * famWait)); err != nil {
		p.t.Fatal(err)
	}
	for !strings.Contains(p.shown.String(), text) {
		kind, data, err := p.conn.ReadMessage()
		if err != nil {
			p.t.Fatalf("read: %v, after %q", err, p.shown.String())
		}
		if kind == websocket.BinaryMessage {
			p.shown.Write(data)
		}
	}
}

// last reads up to the end of the connection, and returns the last message that
// is not output, with its type.
func (p *worldPage) last() (string, string) {
	p.t.Helper()
	kind, text := "", ""
	if err := p.conn.SetReadDeadline(time.Now().Add(2 * famWait)); err != nil {
		p.t.Fatal(err)
	}
	for {
		messageKind, data, err := p.conn.ReadMessage()
		if err != nil {
			return kind, text
		}
		if messageKind == websocket.TextMessage {
			message := remarshalMessage(p.t, data)
			kind, text = message.Type, string(message.Data)
		}
	}
}

func (p *worldPage) enter(line string) {
	p.t.Helper()
	send(p.t, p.conn, []byte(line+"\n"))
}
