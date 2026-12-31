package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/session"
)

const gitVersion = "git version"

// runQueue is an apiQueue that takes tasks, and runs each in its own way at once.
type runQueue struct {
	*apiQueue
	run    func(id string)
	addErr error
}

func (q *runQueue) EnsureGroup(context.Context, pueue.Group, int) error { return nil }

func (q *runQueue) Add(_ context.Context, _ pueue.Group, id string) (int, error) {
	if q.addErr != nil {
		return 0, q.addErr
	}
	if q.run != nil {
		q.run(id)
	}
	return 0, nil
}

type commandJobs struct {
	jobsAPI
	queue *runQueue
	repo  string
	// dirs are those of the jobs and of the history.
	jobsDir, historyDir string
}

func newCommandJobs(t *testing.T) *commandJobs {
	t.Helper()
	c := &commandJobs{
		queue: &runQueue{apiQueue: &apiQueue{logs: map[string]string{}}},
		repo:  t.TempDir(), jobsDir: t.TempDir(), historyDir: t.TempDir(),
	}
	c.restart(t)
	return c
}

// restart replaces the daemon with a new one that finds the same files.
func (c *commandJobs) restart(t *testing.T) {
	t.Helper()
	if c.Server != nil {
		c.Close()
	}
	srv := NewWithDeps(&config.Config{MaxSessionSizeMB: 1, Repos: []config.RepoEntry{{Path: c.repo}}},
		&mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()), WithSecurityDir(t.TempDir()), WithSessionDir(c.historyDir),
		WithSyncStateDir(t.TempDir()), WithTestJobs(c.jobsDir, c.queue), WithTestAuthToken(jobsToken))
	t.Cleanup(srv.Close)
	c.jobsAPI = jobsAPI{srv, jobs.NewStoreWithDir(c.jobsDir), c.queue.apiQueue}
}

// ends has each job print printed and end in state as soon as it is queued.
func (c *commandJobs) ends(t *testing.T, state jobs.State, exitCode *int, printed string) {
	t.Helper()
	c.queue.run = func(id string) { c.end(t, id, state, exitCode, printed) }
}

func (c *commandJobs) end(t *testing.T, id string, state jobs.State, exitCode *int, printed string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(log, []byte(printed), 0o600); err != nil {
		t.Error(err)
	}
	c.queue.logs[id] = log
	_, err := c.store.Update(id, func(rec *jobs.Record) error {
		rec.State, rec.ExitCode = state, exitCode
		rec.StartedAt = time.Now().Add(-time.Minute).UTC()
		rec.FinishedAt = rec.StartedAt.Add(2 * time.Second)
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

// post runs a command for the path repo, as the dashboard does.
func (c *commandJobs) post(ctx context.Context, repo string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(commandRunRequest{Command: gitVersion, Repo: repo, Tab: "golem", Source: "golem:build"})
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/command/run", strings.NewReader(string(body)))
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer "+jobsToken)
	rec := httptest.NewRecorder()
	c.Handler().ServeHTTP(rec, req)
	return rec
}

func (c *commandJobs) records(t *testing.T) []*jobs.Record {
	t.Helper()
	records, err := c.store.List(jobs.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func (c *commandJobs) history(t *testing.T, repo string) []session.SessionEntry {
	t.Helper()
	saved, err := c.sessions.Load(git.PathToID(repo))
	if err != nil {
		t.Fatal(err)
	}
	return saved.Entries
}

// awaitSaved waits until the daemon has saved the job.
func (c *commandJobs) awaitSaved(t *testing.T, id string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if rec, err := c.store.Get(id); err == nil && rec.Saved {
			return
		}
	}
	t.Fatal("the job was not saved")
}

func TestCommandRunsAsAJob(t *testing.T) {
	zero := 0
	for name, tt := range map[string]struct {
		repo   func(c *commandJobs) string
		wantIn func(c *commandJobs) string
	}{
		"in a repository": {
			func(c *commandJobs) string { return c.repo }, func(c *commandJobs) string { return c.repo },
		},
		"without a repository": {
			func(*commandJobs) string { return noRepoPath }, func(*commandJobs) string { return "" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCommandJobs(t)
			c.ends(t, jobs.StateDone, &zero, "one\ntwo")
			got := c.post(t.Context(), tt.repo(c))
			records := c.records(t)
			if got.Code != http.StatusOK || len(records) != 1 {
				t.Fatalf("POST = %d %s, jobs = %v", got.Code, got.Body, records)
			}
			rec := records[0]
			if rec.RepoPath != tt.wantIn(c) || rec.Label != gitVersion {
				t.Errorf("job = %+v", rec)
			}
			wantNoRecord(t, got.Body.String())
			events := parseSSEResponse(t, got.Body.String())
			if len(events) != 4 {
				t.Fatalf("events = %+v", events)
			}
			if events[0].Type != sseJob || events[0].Data["id"] != rec.ID {
				t.Errorf("first event = %+v", events[0])
			}
			if e := events[2]; e.Type != sseOutput || e.Data[jsonKeyLine] != "two" || e.Data[jsonKeyStream] != streamStdout || e.Data["offset"] != 7.0 {
				t.Errorf("output = %+v", e)
			}
			if e := events[3]; e.Type != sseDone || e.Data["entryId"] != rec.ID || e.Data["exitCode"] != 0.0 || e.Data["duration"] != "2.0s" {
				t.Errorf("done = %+v", e)
			}

			c.WatchJobs()
			c.awaitSaved(t, rec.ID)
			entries := c.history(t, tt.repo(c))
			if len(entries) != 1 {
				t.Fatalf("history = %+v", entries)
			}
			e := entries[0]
			if e.ID != rec.ID || e.Command != gitVersion || e.Tab != "golem" || e.Source != "golem:build" ||
				e.Duration != "2.0s" || !e.Timestamp.Equal(rec.StartedAt) || len(e.Output) != 2 || e.Output[1].Text != "two" {
				t.Errorf("entry = %+v", e)
			}
		})
	}
}

// Any other path, and any path without pueue, is run under the request.
func TestCommandRunsUnderItsRequest(t *testing.T) {
	for name, tt := range map[string]struct {
		repo   func(c *commandJobs) string
		broken bool
	}{
		"an untracked path":     {func(*commandJobs) string { return t.TempDir() }, false},
		"a directory in a repo": {func(c *commandJobs) string { return c.repo + "/." }, false},
		"without pueue":         {func(c *commandJobs) string { return c.repo }, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCommandJobs(t)
			c.queue.broken = tt.broken
			got := c.post(t.Context(), tt.repo(c))
			events := parseSSEResponse(t, got.Body.String())
			assertExitZero(t, events)
			for _, event := range events {
				if event.Type == sseJob {
					t.Errorf("the response names a job: %+v", event)
				}
			}
			if records := c.records(t); len(records) != 0 {
				t.Errorf("jobs = %v", records)
			}
		})
	}
}

func TestCommandInARepositoryThatIsGone(t *testing.T) {
	c := newCommandJobs(t)
	if err := os.Remove(c.repo); err != nil {
		t.Fatal(err)
	}
	events := parseSSEResponse(t, c.post(t.Context(), c.repo).Body.String())
	if len(events) != 1 || events[0].Type != sseError || len(c.records(t)) != 0 {
		t.Errorf("events = %+v", events)
	}
}

func TestCommandJobRefused(t *testing.T) {
	c := newCommandJobs(t)
	c.queue.addErr = errPueue
	if got := c.post(t.Context(), c.repo); got.Code != http.StatusInternalServerError {
		t.Errorf("not queued = %d %s", got.Code, got.Body)
	}
	for range jobs.MaxCommandsPerRepo {
		c.job(t, jobs.StateRunning, git.PathToID(c.repo), "")
	}
	if got := c.post(t.Context(), c.repo); got.Code != http.StatusTooManyRequests {
		t.Errorf("too many = %d %s", got.Code, got.Body)
	}
}

// The page goes away while the command runs, and the daemon restarts before it
// ends. The history has it once.
func TestCommandOutlivesItsPageAndTheDaemon(t *testing.T) {
	c := newCommandJobs(t)
	left, leave := context.WithCancel(t.Context())
	c.queue.run = func(string) { leave() }
	got := c.post(left, c.repo)
	id := c.records(t)[0].ID
	if strings.Contains(got.Body.String(), sseDone) || !strings.Contains(got.Body.String(), id) {
		t.Errorf("response = %s", got.Body)
	}
	if rec, err := c.store.Get(id); err != nil || rec.State.Finished() || !rec.CancelAskedAt.IsZero() {
		t.Fatalf("job = %+v, %v, want it to go on", rec, err)
	}
	c.restart(t)
	c.end(t, id, jobs.StateInterrupted, nil, "so far\n")
	c.WatchJobs()
	c.awaitSaved(t, id)
	entries := c.history(t, c.repo)
	if len(entries) != 1 || entries[0].ExitCode != exitCodeStopped || len(entries[0].Output) != 1 {
		t.Errorf("history = %+v", entries)
	}
}

// The daemon stops after it wrote the history and before it recorded that.
func TestCommandJobSavedTwiceIsInTheHistoryOnce(t *testing.T) {
	c := newCommandJobs(t)
	zero := 0
	c.ends(t, jobs.StateDone, &zero, "out\n")
	c.post(t.Context(), c.repo)
	rec := c.records(t)[0]
	if err := c.saveCommandJob(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	c.restart(t)
	c.WatchJobs()
	c.awaitSaved(t, rec.ID)
	if entries := c.history(t, c.repo); len(entries) != 1 {
		t.Errorf("history = %+v", entries)
	}
}

func TestSaveCommandJob(t *testing.T) {
	ran := func(kind jobs.Kind, input string) jobs.Record {
		return jobs.Record{Job: ended(kind, jobs.StateDone, time.Second, nil), RepoPath: "/repo", Input: json.RawMessage(input)}
	}
	never := ran(jobs.KindCommand, `{"command":"git version"}`)
	never.StartedAt = time.Time{}
	for name, tt := range map[string]struct {
		rec    jobs.Record
		broken bool
		want   int
		output []session.OutputLine
	}{
		"a command":              {rec: ran(jobs.KindCommand, `{"command":"git version"}`), want: 1},
		"another kind":           {rec: ran(otherKind, `{}`)},
		"one that never started": {rec: never},
		"one that is unreadable": {rec: ran(jobs.KindCommand, `7`)},
		"output that cannot be read": {
			rec: ran(jobs.KindCommand, `{"command":"git version"}`), broken: true, want: 1,
			output: []session.OutputLine{{Text: fmt.Sprintf(lostOutputNote, errPueue), Stream: streamStderr}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCommandJobs(t)
			c.queue.broken = tt.broken
			rec, err := c.store.Create(tt.rec)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.saveCommandJob(t.Context(), rec); err != nil {
				t.Errorf("saveCommandJob() = %v", err)
			}
			saved, err := c.sessions.Load(rec.RepoID)
			if err != nil || len(saved.Entries) != tt.want {
				t.Fatalf("history = %+v, %v, want %d entries", saved, err, tt.want)
			}
			if tt.want == 0 {
				return
			}
			if got := saved.Entries[0].Output; got == nil || tt.output != nil && !slices.Equal(got, tt.output) {
				t.Errorf("output = %+v, want %+v", got, tt.output)
			}
		})
	}
}

// Only the end of a long output is in the history, which says so.
func TestSaveCommandJobWithALongOutput(t *testing.T) {
	c := newCommandJobs(t)
	limit := c.sessions.OutputLimit()
	line := strings.Repeat("x", 99)
	zero := 0
	c.ends(t, jobs.StateDone, &zero, strings.Repeat(line+"\n", int(limit/100)*3)+"the last\n")
	c.post(t.Context(), c.repo)
	if err := c.saveCommandJob(t.Context(), c.records(t)[0]); err != nil {
		t.Fatal(err)
	}
	entries := c.history(t, c.repo)
	if len(entries) != 1 {
		t.Fatalf("history = %d entries", len(entries))
	}
	output := entries[0].Output
	size := 0
	for _, printed := range output[1:] {
		size += len(printed.Text) + 1
	}
	if output[0].Text != earlierOutputNote || output[0].Stream != streamStderr ||
		output[len(output)-1].Text != "the last" || int64(size) > limit || int64(size) < limit-100 {
		t.Errorf("first = %+v, last = %+v, %d bytes of %d", output[0], output[len(output)-1], size, limit)
	}
}

// A save that is given up with the daemon is tried by the next one, and one
// that keeps no history reads nothing.
func TestSaveCommandJobThatIsNotWritten(t *testing.T) {
	c := newCommandJobs(t)
	zero := 0
	c.ends(t, jobs.StateDone, &zero, "out\n")
	c.post(t.Context(), c.repo)
	rec := c.records(t)[0]
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if err := c.saveCommandJob(stopped, rec); !errors.Is(err, context.Canceled) {
		t.Errorf("saveCommandJob() = %v, want it to fail", err)
	}
	c.sessions.SetMaxSizeMB(0)
	c.queue.broken = true
	if err := c.saveCommandJob(t.Context(), rec); err != nil {
		t.Errorf("saveCommandJob() without a history = %v", err)
	}
	if entries := c.history(t, c.repo); len(entries) != 0 {
		t.Errorf("history = %+v", entries)
	}
}

// A command that ran as a job is reported once, as a command.
func TestCommandJobIsReportedOnce(t *testing.T) {
	c := newCommandJobs(t)
	zero := 0
	c.queue.run = func(id string) {
		c.end(t, id, jobs.StateDone, &zero, "out\n")
		if _, err := c.store.Update(id, func(rec *jobs.Record) error {
			rec.FinishedAt = rec.StartedAt.Add(time.Minute)
			return nil
		}); err != nil {
			t.Error(err)
		}
	}
	heard := c.hearEnds(t)
	c.post(t.Context(), c.repo)
	c.WatchJobs()
	if n := next(t, heard); n.Type != notification.EventCommandComplete {
		t.Fatalf("heard = %+v", n)
	}
	c.Close() // nothing more is said after this
	sentinel := notification.New(notification.EventJobEnded, notification.SeverityInfo, "the end")
	c.EventBus().Publish(notification.Event{Notification: sentinel})
	if n := next(t, heard); n.Title != sentinel.Title {
		t.Errorf("heard = %+v as well", n)
	}
}

// Output that cannot be read is waited for a while, unless the job is going.
func TestSaveCommandJobWaitsForOutput(t *testing.T) {
	for name, tt := range map[string]struct {
		ago      time.Duration
		removing bool
		saved    bool
	}{
		"ended lately":        {ago: outputRetry - time.Minute},
		"ended a while ago":   {ago: outputRetry + time.Minute, saved: true},
		"about to be removed": {ago: time.Second, removing: true, saved: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCommandJobs(t)
			c.queue.broken = true
			job := ended(jobs.KindCommand, jobs.StateDone, time.Second, nil)
			job.FinishedAt = time.Now().Add(-tt.ago)
			rec, err := c.store.Create(jobs.Record{Job: job, RepoPath: c.repo, Input: json.RawMessage(`{}`)})
			if err != nil {
				t.Fatal(err)
			}
			rec.Removing = tt.removing
			if err := c.saveCommandJob(t.Context(), rec); errors.Is(err, errPueue) == tt.saved {
				t.Errorf("saveCommandJob() = %v", err)
			}
			saved, err := c.sessions.Load(rec.RepoID)
			if err != nil || (len(saved.Entries) == 1) != tt.saved {
				t.Errorf("history = %+v, %v, want saved: %v", saved, err, tt.saved)
			}
		})
	}
}

// A job whose output cannot be opened leaves the stream without a last event,
// for the client to ask again.
func TestCommandJobWhoseOutputCannotBeOpened(t *testing.T) {
	c := newCommandJobs(t)
	zero := 0
	c.queue.run = func(id string) {
		c.end(t, id, jobs.StateDone, &zero, "out\n")
		c.queue.broken = true
	}
	events := parseSSEResponse(t, c.post(t.Context(), c.repo).Body.String())
	if len(events) != 1 || events[0].Type != sseJob {
		t.Errorf("events = %+v", events)
	}
}

func TestCommandJobDoneThatNeverStarted(t *testing.T) {
	got, ok := commandJobDone(&jobs.Job{ID: "id", State: jobs.StateCancelled}).(map[string]any)
	if !ok || got["entryId"] != "" || got["exitCode"] != exitCodeStopped || got["duration"] != "0.0s" {
		t.Errorf("done = %v", got)
	}
}
