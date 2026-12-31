package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/notification"
)

// startQueue is a pueue that takes tasks, and notes how many run at once.
type startQueue struct {
	apiQueue
	parallel int
}

func (q *startQueue) EnsureGroup(_ context.Context, _ pueue.Group, parallel int) error {
	q.parallel = parallel
	return nil
}

func (q *startQueue) Add(context.Context, pueue.Group, string) (int, error) { return 1, nil }

func newCantripServer(t *testing.T, queue jobs.Queue, repos ...string) *Server {
	t.Helper()
	cfg := &config.Config{Cantrips: map[string]config.Cantrip{
		"greet":    {Run: "echo hello", Scope: "single"},
		"fleet":    {Run: "echo all", Scope: "all"},
		"nowhere":  {Run: "echo never", Condition: "false"},
		"unsafe":   {Run: `echo "{repo}"`},
		"detached": {Run: "true", Detach: true},
	}}
	for _, repo := range repos {
		cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: repo})
	}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()), WithSecurityDir(t.TempDir()), WithSessionDir(t.TempDir()),
		WithSyncStateDir(t.TempDir()), WithTestJobs(t.TempDir(), queue))
	t.Cleanup(srv.Close)
	return srv
}

func runCantripRequest(t *testing.T, srv *Server, name, repo string) cantripRunResponse {
	t.Helper()
	body, err := json.Marshal(map[string]string{"repo": repo})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, newLocalRequest(http.MethodPost, "/api/cantrips/"+name+"/run", strings.NewReader(string(body))))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var response cantripRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Results == nil || response.Jobs == nil {
		t.Fatalf("a list is null: %s", rec.Body)
	}
	return response
}

func TestRunCantripAsJobs(t *testing.T) {
	first, second, untracked := t.TempDir(), t.TempDir(), t.TempDir()
	tests := map[string]struct {
		cantrip, repo string
		broken        bool
		jobs, results int
	}{
		"one job for a run":                  {cantrip: "greet", repo: first, jobs: 1},
		"one job per repository":             {cantrip: "fleet", jobs: 2},
		"no job where it does not apply":     {cantrip: "nowhere", repo: first},
		"refused":                            {cantrip: "unsafe", repo: first, results: 1},
		"detached runs as before":            {cantrip: "detached", repo: first, results: 1},
		"untracked directory runs as before": {cantrip: "greet", repo: untracked, results: 1},
		"without pueue runs as before":       {cantrip: "greet", repo: first, broken: true, results: 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			queue := &startQueue{apiQueue: apiQueue{broken: tt.broken}}
			srv := newCantripServer(t, queue, first, second)

			got := runCantripRequest(t, srv, tt.cantrip, tt.repo)

			if len(got.Jobs) != tt.jobs || len(got.Results) != tt.results {
				t.Fatalf("jobs = %+v, results = %+v", got.Jobs, got.Results)
			}
			for _, job := range got.Jobs {
				if job.Kind != jobs.KindCantrip || job.Label != tt.cantrip || job.State != jobs.StateQueued || job.RepoID == "" {
					t.Errorf("job = %+v", job)
				}
			}
			if list, err := srv.jobs.List(""); err != nil || len(list) != tt.jobs {
				t.Errorf("List() = %v, %v", list, err)
			}
		})
	}
}

func TestRunCantripOverTheJobLimit(t *testing.T) {
	repo := t.TempDir()
	srv := newCantripServer(t, &startQueue{}, repo)
	for range jobs.MaxCommandsPerRepo {
		runCantripRequest(t, srv, "greet", repo)
	}

	got := runCantripRequest(t, srv, "greet", repo)

	if len(got.Jobs) != 0 || len(got.Results) != 1 || got.Results[0].ExitCode != -1 || got.Results[0].Error == "" {
		t.Errorf("response = %+v", got)
	}
}

// The total is the queue's to hold back: more repositories than run at once all
// get a job, which waits.
func TestRunFleetCantripOverMoreRepositoriesThanRunAtOnce(t *testing.T) {
	repos := make([]string, jobs.MaxCommands+2)
	for i := range repos {
		repos[i] = t.TempDir()
	}
	queue := &startQueue{}
	srv := newCantripServer(t, queue, repos...)

	got := runCantripRequest(t, srv, "fleet", "")

	if len(got.Jobs) != len(repos) || len(got.Results) != 0 {
		t.Fatalf("%d jobs, results = %+v", len(got.Jobs), got.Results)
	}
	for _, job := range got.Jobs {
		if job.State != jobs.StateQueued {
			t.Errorf("job = %+v", job)
		}
	}
	if queue.parallel != jobs.MaxCommands {
		t.Errorf("parallel = %d, want %d", queue.parallel, jobs.MaxCommands)
	}
}

func TestJobEndEvent(t *testing.T) {
	const short, long = longCommandThreshold - time.Second, longCommandThreshold
	const none = notification.EventType("")
	const command, ended = notification.EventCommandComplete, notification.EventJobEnded
	for name, tt := range map[string]struct {
		kind  jobs.Kind
		state jobs.State
		ran   time.Duration
		want  notification.EventType
	}{
		"short command":             {jobs.KindCommand, jobs.StateDone, short, none},
		"short failed command":      {jobs.KindCommand, jobs.StateFailed, short, none},
		"short interrupted command": {jobs.KindCommand, jobs.StateInterrupted, short, none},
		"long command":              {jobs.KindCommand, jobs.StateDone, long, command},
		"long failed command":       {jobs.KindCommand, jobs.StateFailed, long, command},
		"long interrupted command":  {jobs.KindCommand, jobs.StateInterrupted, long, command},
		"long cancelled command":    {jobs.KindCommand, jobs.StateCancelled, long, none},
		"short cantrip":             {jobs.KindCantrip, jobs.StateDone, short, none},
		"long cantrip":              {jobs.KindCantrip, jobs.StateDone, long, ended},
		"short failed cantrip":      {jobs.KindCantrip, jobs.StateFailed, short, ended},
		"interrupted cantrip":       {jobs.KindCantrip, jobs.StateInterrupted, 0, ended},
		"long cancelled cantrip":    {jobs.KindCantrip, jobs.StateCancelled, long, none},
		"short job of another kind": {otherKind, jobs.StateDone, 0, ended},
		"failed job of another":     {otherKind, jobs.StateFailed, short, ended},
		"interrupted job of other":  {otherKind, jobs.StateInterrupted, short, ended},
		"cancelled job of another":  {otherKind, jobs.StateCancelled, long, none},
	} {
		t.Run(name, func(t *testing.T) {
			if got := jobEndEvent(tt.kind, tt.state, tt.ran); got != tt.want {
				t.Errorf("jobEndEvent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCantripJobIsRecordedAsUsage(t *testing.T) {
	start := time.Now()
	tests := map[string]struct {
		job    jobs.Job
		runs   int
		failed int
	}{
		"done":          {jobs.Job{State: jobs.StateDone, StartedAt: start, FinishedAt: start.Add(time.Second)}, 1, 0},
		"failed":        {jobs.Job{State: jobs.StateFailed, StartedAt: start, FinishedAt: start.Add(time.Second)}, 1, 1},
		"never started": {jobs.Job{State: jobs.StateCancelled, FinishedAt: start}, 0, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			srv := newCantripServer(t, &startQueue{})
			srv.usage.Reset()
			tt.job.Kind, tt.job.Label = jobs.KindCantrip, "greet"

			srv.publishJobEnded(tt.job)

			runs, failed := 0, 0
			for _, row := range srv.usage.Report(1).Cantrips {
				runs, failed = runs+row.Runs, failed+row.Failed
			}
			if runs != tt.runs || failed != tt.failed {
				t.Errorf("runs = %d, failures = %d", runs, failed)
			}
		})
	}
}
