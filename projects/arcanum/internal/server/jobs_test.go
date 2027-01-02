package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
)

// statusQueue is a queue that only says when it was asked for its status.
type statusQueue struct {
	jobs.Queue
	asked chan struct{}
}

// Status ends with ctx, as that of pueue does: the server waits for it to close.
func (q *statusQueue) Status(ctx context.Context) (*pueue.Status, error) {
	select {
	case q.asked <- struct{}{}:
		return &pueue.Status{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (q *statusQueue) Ensure(ctx context.Context) error { return ctx.Err() }

const jobsToken = "jobs-token"

func newJobsServer(t *testing.T) (*Server, *jobs.Store, *statusQueue) {
	t.Helper()
	dir, queue := t.TempDir(), &statusQueue{asked: make(chan struct{})}
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: "/repo"}}}, &mockGit{}, &mockScanner{},
		func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()), WithSecurityDir(t.TempDir()), WithSessionDir(t.TempDir()),
		WithSyncStateDir(t.TempDir()), WithTestJobs(dir, queue), WithTestAuthToken(jobsToken))
	t.Cleanup(srv.Close)
	return srv, jobs.NewStoreWithDir(dir), queue
}

func postChanged(srv *Server, id, token string) int {
	req := httptest.NewRequest(http.MethodPost, "/api/jobs/"+id+"/changed", nil)
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec.Code
}

func TestJobChangedHasTheJobsLookedAt(t *testing.T) {
	srv, store, queue := newJobsServer(t)
	srv.WatchJobs()
	job, err := store.Create(jobs.Record{Job: jobs.Job{Kind: jobs.KindCommand}})
	if err != nil {
		t.Fatal(err)
	}
	if code := postChanged(srv, job.ID, jobsToken); code != http.StatusNoContent {
		t.Errorf("status = %d", code)
	}
	select {
	case <-queue.asked:
	case <-time.After(10 * time.Second):
		t.Fatal("nobody looked at the job")
	}
}

func TestJobChangedRefuses(t *testing.T) {
	srv, _, _ := newJobsServer(t)
	for name, tt := range map[string]struct {
		id, token string
		want      int
	}{
		"no such job": {"none", jobsToken, http.StatusNotFound},
		"no id":       {"..%2Fconfig", jobsToken, http.StatusNotFound},
		"wrong token": {"none", "other", http.StatusUnauthorized},
		"without any": {"none", "", http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			if code := postChanged(srv, tt.id, tt.token); code != tt.want {
				t.Errorf("status = %d, want %d", code, tt.want)
			}
		})
	}
}

func TestTracksRepo(t *testing.T) {
	srv, _, _ := newJobsServer(t)
	if !srv.tracksRepo("/repo") || srv.tracksRepo("/repo/sub") {
		t.Error("only a repository of the configuration is tracked")
	}
}
