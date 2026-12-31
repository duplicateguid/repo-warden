package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/notification"
)

const pueueBroken = "pueued does not answer"

var errPueue = errors.New(pueueBroken)

// apiQueue is a pueue that has one log for every job that has one in logs.
type apiQueue struct {
	jobs.Queue
	logs map[string]string
	// broken has what needs pueued fail.
	broken  bool
	mu      sync.Mutex
	removed []string
}

func (q *apiQueue) Ensure(context.Context) error {
	if q.broken {
		return errPueue
	}
	return nil
}

func (q *apiQueue) Status(context.Context) (*pueue.Status, error) {
	return &pueue.Status{}, nil
}

func (q *apiQueue) Installed(context.Context) (string, error) { return "4.0.5", nil }

func (q *apiQueue) Running(context.Context) bool { return !q.broken }

func (q *apiQueue) Terminate(context.Context, string) error { return pueue.ErrNoTask }

func (q *apiQueue) Kill(context.Context, string) error { return pueue.ErrNoTask }

func (q *apiQueue) Remove(_ context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.removed = append(q.removed, id)
	return nil
}

func (q *apiQueue) OpenLog(_ context.Context, id string, offset int64) (io.ReadSeekCloser, error) {
	if q.broken {
		return nil, errPueue
	}
	file, err := os.Open(q.logs[id])
	if errors.Is(err, fs.ErrNotExist) {
		return nil, pueue.ErrNoLog
	}
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || offset > info.Size() {
		_ = file.Close()
		return nil, pueue.ErrBadOffset
	}
	_, err = file.Seek(offset, io.SeekStart)
	return file, err
}

type jobsAPI struct {
	*Server
	store *jobs.Store
	queue *apiQueue
}

func newJobsAPI(t *testing.T) jobsAPI {
	t.Helper()
	dir, queue := t.TempDir(), &apiQueue{logs: map[string]string{}}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{},
		func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()), WithSecurityDir(t.TempDir()), WithSessionDir(t.TempDir()),
		WithSyncStateDir(t.TempDir()), WithTestJobs(dir, queue), WithTestAuthToken(jobsToken))
	t.Cleanup(srv.Close)
	return jobsAPI{srv, jobs.NewStoreWithDir(dir), queue}
}

// job makes a job in state, which has printed printed.
func (a jobsAPI) job(t *testing.T, state jobs.State, repo, printed string) string {
	t.Helper()
	rec, err := a.store.Create(jobs.Record{
		Job:      jobs.Job{Kind: jobs.KindCommand, State: state, RepoID: repo, Label: "git status"},
		RepoPath: "/secret/path",
		Input:    json.RawMessage(`{"command":"git status"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if printed != "" {
		log := filepath.Join(t.TempDir(), "log")
		if err := os.WriteFile(log, []byte(printed), 0o600); err != nil {
			t.Fatal(err)
		}
		a.queue.logs[rec.ID] = log
	}
	return rec.ID
}

func (a jobsAPI) do(method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer "+jobsToken)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return value
}

// wantNoRecord fails if a response holds what only the runner of a job needs.
func wantNoRecord(t *testing.T, body string) {
	t.Helper()
	for _, secret := range []string{"/secret/path", `"input"`, `"repoPath"`, `"runner"`} {
		if strings.Contains(body, secret) {
			t.Errorf("the response holds %s: %s", secret, body)
		}
	}
}

func TestListJobs(t *testing.T) {
	a := newJobsAPI(t)
	if got := a.do(http.MethodGet, "/api/jobs"); strings.TrimSpace(got.Body.String()) != `{"jobs":[]}` {
		t.Errorf("no jobs = %d %s", got.Code, got.Body)
	}
	first := a.job(t, jobs.StateDone, "one", "")
	second := a.job(t, jobs.StateRunning, "two", "")
	for path, want := range map[string][]string{
		"/api/jobs":              {second, first},
		"/api/jobs?repo=one":     {first},
		"/api/jobs?repo=another": {},
	} {
		got := a.do(http.MethodGet, path)
		list := decode[jobs.ListResponse](t, got)
		ids := []string{}
		for _, job := range list.Jobs {
			ids = append(ids, job.ID)
		}
		if got.Code != http.StatusOK || !slices.Equal(ids, want) {
			t.Errorf("GET %s = %d %v, want %v", path, got.Code, ids, want)
		}
		wantNoRecord(t, got.Body.String())
	}
}

func TestGetJob(t *testing.T) {
	a := newJobsAPI(t)
	id := a.job(t, jobs.StateRunning, "one", "")
	got := a.do(http.MethodGet, "/api/jobs/"+id)
	if job := decode[jobs.Job](t, got); got.Code != http.StatusOK || job.ID != id || job.Steps == nil {
		t.Errorf("GET = %d %+v", got.Code, job)
	}
	wantNoRecord(t, got.Body.String())
}

func TestJobRuntime(t *testing.T) {
	a := newJobsAPI(t)
	got := a.do(http.MethodGet, "/api/jobs/runtime")
	want := jobs.Runtime{Present: true, Version: "4.0.5", Running: true}
	if runtime := decode[jobs.Runtime](t, got); got.Code != http.StatusOK || runtime != want {
		t.Errorf("GET = %d %+v", got.Code, runtime)
	}
}

func TestCancelAndDeleteJob(t *testing.T) {
	a := newJobsAPI(t)
	waiting := a.job(t, jobs.StateQueued, "one", "")
	got := a.do(http.MethodPost, "/api/jobs/"+waiting+"/cancel")
	if job := decode[jobs.Job](t, got); got.Code != http.StatusOK || job.State != jobs.StateCancelled {
		t.Errorf("cancel = %d %+v", got.Code, job)
	}
	wantNoRecord(t, got.Body.String())
	if got := a.do(http.MethodPost, "/api/jobs/"+waiting+"/cancel"); got.Code != http.StatusConflict {
		t.Errorf("cancel of a job that ended = %d %s", got.Code, got.Body)
	}
	if got := a.do(http.MethodDelete, "/api/jobs/"+waiting); got.Code != http.StatusNoContent {
		t.Errorf("delete = %d %s", got.Code, got.Body)
	}
	if _, err := a.store.Get(waiting); !errors.Is(err, jobs.ErrNotFound) {
		t.Errorf("the record is there still: %v", err)
	}
	running := a.job(t, jobs.StateRunning, "one", "")
	if got := a.do(http.MethodDelete, "/api/jobs/"+running); got.Code != http.StatusConflict {
		t.Errorf("delete of a running job = %d %s", got.Code, got.Body)
	}
}

func TestJobRoutesRefuse(t *testing.T) {
	a := newJobsAPI(t)
	id := a.job(t, jobs.StateDone, "one", "kept\n")
	for name, tt := range map[string]struct {
		method, path string
		want         int
	}{
		"no such job":       {http.MethodGet, "/api/jobs/none", http.StatusNotFound},
		"a path as an id":   {http.MethodGet, "/api/jobs/..%2Fconfig", http.StatusNotFound},
		"output of none":    {http.MethodGet, "/api/jobs/none/output", http.StatusNotFound},
		"output of a path":  {http.MethodGet, "/api/jobs/..%2Fconfig/output", http.StatusNotFound},
		"cancel of none":    {http.MethodPost, "/api/jobs/none/cancel", http.StatusNotFound},
		"delete of none":    {http.MethodDelete, "/api/jobs/none", http.StatusNotFound},
		"delete of a path":  {http.MethodDelete, "/api/jobs/..%2Fconfig", http.StatusNotFound},
		"a negative offset": {http.MethodGet, "/api/jobs/" + id + "/output?from=-1", http.StatusBadRequest},
		"no number":         {http.MethodGet, "/api/jobs/" + id + "/output?from=x", http.StatusBadRequest},
		"past the end":      {http.MethodGet, "/api/jobs/" + id + "/output?from=6", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			if got := a.do(tt.method, tt.path); got.Code != tt.want {
				t.Errorf("status = %d %s, want %d", got.Code, got.Body, tt.want)
			}
		})
	}
}

// The job routes are under the same checks as the rest of the API.
func TestJobRoutesNeedTheToken(t *testing.T) {
	a := newJobsAPI(t)
	for _, route := range [][2]string{
		{http.MethodGet, "/api/jobs"},
		{http.MethodGet, "/api/jobs/runtime"},
		{http.MethodGet, "/api/jobs/none"},
		{http.MethodGet, "/api/jobs/none/output"},
		{http.MethodPost, "/api/jobs/none/cancel"},
		{http.MethodDelete, "/api/jobs/none"},
	} {
		req := httptest.NewRequest(route[0], route[1], nil)
		req.Host = "localhost"
		got := httptest.NewRecorder()
		a.Handler().ServeHTTP(got, req)
		if got.Code != http.StatusUnauthorized {
			t.Errorf("%v without a token = %d", route, got.Code)
		}
		req = httptest.NewRequest(route[0], route[1], nil)
		req.Host = "evil.example"
		req.Header.Set("Authorization", "Bearer "+jobsToken)
		got = httptest.NewRecorder()
		a.Handler().ServeHTTP(got, req)
		if got.Code != http.StatusMisdirectedRequest {
			t.Errorf("%v for another host = %d", route, got.Code)
		}
	}
}

func TestJobErrorsOfTheServer(t *testing.T) {
	a := newJobsAPI(t)
	id := a.job(t, jobs.StateDone, "one", "kept\n")
	a.queue.broken = true
	got := a.do(http.MethodGet, "/api/jobs/"+id+"/output")
	if got.Code != http.StatusInternalServerError || decode[map[string]string](t, got)[jsonKeyError] != pueueBroken {
		t.Errorf("output without pueue = %d %s", got.Code, got.Body)
	}
}

func TestJobOutput(t *testing.T) {
	a := newJobsAPI(t)
	id := a.job(t, jobs.StateDone, "one", "one\ntwo")
	cancelled := a.job(t, jobs.StateCancelled, "one", "")
	tests := map[string]struct {
		path  string
		lines []jobs.OutputLine
		job   string
	}{
		"all of it":      {id + "/output", []jobs.OutputLine{{Line: "one", Offset: 4}, {Line: "two", Offset: 7}}, id},
		"from an offset": {id + "/output?from=4", []jobs.OutputLine{{Line: "two", Offset: 7}}, id},
		"none":           {cancelled + "/output", nil, cancelled},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := a.do(http.MethodGet, "/api/jobs/"+tt.path)
			if got.Code != http.StatusOK || got.Header().Get(headerContentType) != "text/event-stream" {
				t.Fatalf("GET = %d %v", got.Code, got.Header())
			}
			var lines []jobs.OutputLine
			var ended jobs.Job
			events := parseSSEResponse(t, got.Body.String())
			for i, event := range events {
				switch {
				case event.Type == sseOutput && i < len(events)-1:
					lines = append(lines, remarshal[jobs.OutputLine](t, event.Data))
				case event.Type == sseDone && i == len(events)-1:
					ended = remarshal[jobs.Job](t, event.Data)
				default:
					t.Errorf("event %d = %+v", i, event)
				}
			}
			if !slices.Equal(lines, tt.lines) || ended.ID != tt.job {
				t.Errorf("lines = %v, ended = %+v", lines, ended)
			}
			wantNoRecord(t, got.Body.String())
		})
	}
}

// remarshal reads the data of an event as a T.
func remarshal[T any](t *testing.T, data map[string]any) T {
	t.Helper()
	var value T
	encoded, err := json.Marshal(data)
	if err == nil {
		err = json.Unmarshal(encoded, &value)
	}
	if err != nil {
		t.Fatalf("decoding %v: %v", data, err)
	}
	return value
}

// scriptedOutput gives one step of its script to each Read, and nothing after.
type scriptedOutput struct {
	steps []struct {
		lines []jobs.OutputLine
		job   *jobs.Job
		err   error
	}
	reads int
	read  func(reads int)
}

func (o *scriptedOutput) Read(context.Context) ([]jobs.OutputLine, *jobs.Job, error) {
	o.reads++
	if o.read != nil {
		o.read(o.reads)
	}
	if len(o.steps) == 0 {
		return nil, nil, nil
	}
	step := o.steps[0]
	o.steps = o.steps[1:]
	return step.lines, step.job, step.err
}

// fastOutput makes a quiet stream be looked at, and say it is there, at once.
func fastOutput(t *testing.T, heartbeat time.Duration) {
	t.Helper()
	poll, beat := jobOutputPoll, jobHeartbeat
	jobOutputPoll, jobHeartbeat = time.Millisecond, heartbeat
	t.Cleanup(func() { jobOutputPoll, jobHeartbeat = poll, beat })
}

func TestStreamOfAQuietJobEndsWithTheRequest(t *testing.T) {
	fastOutput(t, 0)
	ctx, leave := context.WithCancel(t.Context())
	output := &scriptedOutput{read: func(reads int) {
		if reads == 3 {
			leave()
		}
	}}
	got := httptest.NewRecorder()
	streamJobOutput(ctx, got, got, output, jobEvents{}) // returns, and starts nothing that stays
	if output.reads != 3 {
		t.Errorf("reads = %d, want 3", output.reads)
	}
	if body := got.Body.String(); body != strings.Repeat(sseHeartbeat, 3) {
		t.Errorf("body = %q", body)
	}
}

func TestStreamThatFails(t *testing.T) {
	fastOutput(t, time.Hour)
	output := &scriptedOutput{}
	output.steps = append(output.steps, struct {
		lines []jobs.OutputLine
		job   *jobs.Job
		err   error
	}{err: jobs.ErrNotFound})
	got := httptest.NewRecorder()
	streamJobOutput(t.Context(), got, got, output, jobEvents{})
	events := parseSSEResponse(t, got.Body.String())
	if len(events) != 1 || events[0].Type != sseError || events[0].Data[jsonKeyMessage] != jobs.ErrNotFound.Error() {
		t.Errorf("events = %+v", events)
	}
}

// What fails because the request has ended is no error of the job.
func TestStreamThatFailsAsItEnds(t *testing.T) {
	fastOutput(t, time.Hour)
	ctx, stop := context.WithCancel(t.Context())
	output := &scriptedOutput{read: func(int) { stop() }}
	output.steps = append(output.steps, struct {
		lines []jobs.OutputLine
		job   *jobs.Job
		err   error
	}{err: context.Canceled})
	got := httptest.NewRecorder()
	streamJobOutput(ctx, got, got, output, jobEvents{})
	if body := got.Body.String(); body != "" {
		t.Errorf("body = %q, want no event", body)
	}
}

// A server that stops ends the stream of a job that goes on, without a last
// event.
func TestJobOutputEndsWithTheServer(t *testing.T) {
	a := newJobsAPI(t)
	id := a.job(t, jobs.StateRunning, "one", "so far\n")
	server := httptest.NewUnstartedServer(a.Handler())
	server.Config.BaseContext = a.BaseContext
	server.Start()
	t.Cleanup(server.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/jobs/"+id+"/output", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer "+jobsToken)
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	read := make([]byte, 128)
	n, err := response.Body.Read(read)
	if err != nil || !strings.Contains(string(read[:n]), "so far") {
		t.Fatalf("first read = %q, %v", read[:n], err)
	}
	if !a.Drain(t.Context(), time.Second, 10*time.Second) {
		t.Error("Drain() did not end in time")
	}
	rest, err := io.ReadAll(response.Body)
	if err != nil || strings.Contains(string(rest), sseDone) {
		t.Errorf("rest = %q, %v", rest, err)
	}
	// The job is left as it was.
	if rec, err := a.store.Get(id); err != nil || rec.State != jobs.StateRunning {
		t.Errorf("job after a stop = %+v, %v", rec, err)
	}
}

func TestJobSeverity(t *testing.T) {
	for state, want := range map[jobs.State]notification.Severity{
		jobs.StateDone:        notification.SeveritySuccess,
		jobs.StateFailed:      notification.SeverityError,
		jobs.StateInterrupted: notification.SeverityWarning,
		jobs.StateCancelled:   notification.SeverityInfo,
	} {
		if got := jobSeverity(state); got != want {
			t.Errorf("jobSeverity(%s) = %s, want %s", state, got, want)
		}
	}
}

// otherKind is a kind of job that is not a command: there is none yet.
const otherKind jobs.Kind = "other"

// hearEnds returns what the server says from now on about commands and jobs.
func (a jobsAPI) hearEnds(t *testing.T) <-chan notification.Notification {
	t.Helper()
	heard := make(chan notification.Notification, 8)
	unsubscribe := a.EventBus().Subscribe(notification.SubscribeFilter{
		Categories: []notification.Category{notification.CategoryCommand, notification.CategoryJob},
	}, func(e notification.Event) { heard <- e.Notification })
	t.Cleanup(unsubscribe)
	return heard
}

// next returns the next notification, which arrive in the order in which they
// were published.
func next(t *testing.T, heard <-chan notification.Notification) notification.Notification {
	t.Helper()
	select {
	case n := <-heard:
		return n
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was said")
		return notification.Notification{}
	}
}

// ended is a job that ran for ran and ended in state, recently enough to be
// kept.
func ended(kind jobs.Kind, state jobs.State, ran time.Duration, exitCode *int) jobs.Job {
	started := time.Now().Add(-time.Hour).UTC()
	return jobs.Job{
		ID: "id", Kind: kind, State: state, RepoID: "one", Label: "git fetch",
		StartedAt: started, FinishedAt: started.Add(ran), ExitCode: exitCode,
	}
}

func TestPublishJobEnded(t *testing.T) {
	zero, two := 0, 2
	never := ended(jobs.KindCommand, jobs.StateCancelled, 0, nil)
	never.StartedAt = time.Time{}
	unnamed := ended(otherKind, jobs.StateDone, time.Second, &zero)
	unnamed.Label = ""
	command := func(severity notification.Severity, title, exitCode, duration string) *notification.Notification {
		n := notification.New(notification.EventCommandComplete, severity, title,
			notification.WithRepoID("one"), notification.WithMetadata("exitCode", exitCode),
			notification.WithMetadata("duration", duration))
		return &n
	}
	job := func(severity notification.Severity, title, state string) *notification.Notification {
		n := notification.New(notification.EventJobEnded, severity, title,
			notification.WithRepoID("one"), notification.WithMetadata(metaJobID, "id"),
			notification.WithMetadata(metaJobState, state))
		return &n
	}
	for name, tt := range map[string]struct {
		job  jobs.Job
		want *notification.Notification
	}{
		"a short command":                   {job: ended(jobs.KindCommand, jobs.StateDone, longCommandThreshold-time.Second, &zero)},
		"a short failure":                   {job: ended(jobs.KindCommand, jobs.StateFailed, time.Second, &two)},
		"one that never started":            {job: never},
		"a long command that was cancelled": {job: ended(jobs.KindCommand, jobs.StateCancelled, time.Minute, nil)},
		"a long command": {
			ended(jobs.KindCommand, jobs.StateDone, longCommandThreshold, &zero),
			command(notification.SeverityInfo, "Command completed: git fetch (30.0s)", "0", "30.0s"),
		},
		"a long failure": {
			ended(jobs.KindCommand, jobs.StateFailed, time.Minute, &two),
			command(notification.SeverityError, "Command completed: git fetch (60.0s)", "2", "60.0s"),
		},
		"a long command that was stopped": {
			ended(jobs.KindCommand, jobs.StateInterrupted, time.Minute, nil),
			command(notification.SeverityError, "Command completed: git fetch (60.0s)", "-1", "60.0s"),
		},
		"another kind, however short": {
			ended(otherKind, jobs.StateFailed, time.Second, &two),
			job(notification.SeverityError, "Job failed: git fetch", "failed"),
		},
		"one without a label": {unnamed, job(notification.SeveritySuccess, "Job done: other", "done")},
	} {
		t.Run(name, func(t *testing.T) {
			a := newJobsAPI(t)
			heard := a.hearEnds(t)
			a.publishJobEnded(tt.job)
			// What follows it shows that nothing else was said.
			a.publishJobEnded(ended(otherKind, jobs.StateInterrupted, 0, nil))
			if want := tt.want; want != nil {
				got := next(t, heard)
				got.ID, got.Timestamp = want.ID, want.Timestamp
				if !reflect.DeepEqual(got, *want) {
					t.Errorf("notification = %+v, want %+v", got, *want)
				}
			}
			if got := next(t, heard); got.Title != "Job interrupted: git fetch" {
				t.Errorf("also said %+v", got)
			}
		})
	}
}

// The daemon says once that a job ended, also one that ended before it looked.
func TestJobEndIsPublishedOnce(t *testing.T) {
	a := newJobsAPI(t)
	heard := a.hearEnds(t)
	add := func(job jobs.Job) string {
		rec, err := a.store.Create(jobs.Record{Job: job})
		if err != nil {
			t.Fatal(err)
		}
		return rec.ID
	}
	zero := 0
	add(ended(jobs.KindCommand, jobs.StateDone, time.Second, &zero))
	add(ended(jobs.KindCommand, jobs.StateDone, time.Minute, &zero))
	marker := add(ended(otherKind, jobs.StateDone, time.Second, &zero))
	a.WatchJobs()
	// Oldest first: the short command says nothing.
	if got := next(t, heard); got.Type != notification.EventCommandComplete {
		t.Errorf("first = %+v", got)
	}
	if got := next(t, heard); got.Type != notification.EventJobEnded || got.Metadata[metaJobID] != marker {
		t.Errorf("second = %+v", got)
	}
	later := add(ended(otherKind, jobs.StateDone, time.Second, &zero))
	if err := a.jobs.Changed(later); err != nil {
		t.Fatal(err)
	}
	if got := next(t, heard); got.Metadata[metaJobID] != later {
		t.Errorf("after another look = %+v", got)
	}
}
