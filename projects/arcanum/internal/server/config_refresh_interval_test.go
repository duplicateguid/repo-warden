package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scheduler"
)

const startInterval = 30

// externalEdit has config.yaml read as edited, with the content of loaded.
func externalEdit(srv *Server, loaded config.Config) {
	stamp := time.Unix(1, 0)
	srv.cfgSource = newConfigSource(func() (*config.Config, error) {
		copied := loaded
		return &copied, nil
	}, func() time.Time { return stamp })
	stamp = time.Unix(2, 0)
}

// scheduled attaches a scheduler to srv that is started as the daemon does it.
func scheduled(t *testing.T, srv *Server, interval time.Duration, repos func() []string) *scheduler.Scheduler {
	t.Helper()
	sched := scheduler.New(nil, nil)
	srv.SetScheduler(sched)
	sched.SetExcludeFunc(func(path string) bool { return srv.IsAutoSyncExcluded(git.PathToID(path)) })
	sched.Start(context.WithoutCancel(t.Context()), interval, repos)
	t.Cleanup(func() { <-sched.Stop() })
	return sched
}

func requireSchedule(t *testing.T, srv *Server, sched *scheduler.Scheduler, minutes int) {
	t.Helper()
	if got, want := sched.Interval(), time.Duration(minutes)*time.Minute; got != want {
		t.Errorf("Interval() = %v, want %v", got, want)
	}
	rr := serveRecorder(srv, http.MethodGet, "/api/refresh-status", "")
	requireStatus(t, rr, http.StatusOK)
	var status struct {
		Enabled  bool `json:"enabled"`
		Running  bool `json:"running"`
		Interval int  `json:"interval"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Interval != minutes || status.Enabled != (minutes > 0) || status.Running != (minutes > 0) {
		t.Errorf("status = %+v, want interval %d", status, minutes)
	}
}

func TestConfigChange_ReschedulesTheRefresh(t *testing.T) {
	put := func(body string, wantStatus int) func(*testing.T, *Server) {
		return func(t *testing.T, srv *Server) {
			requireStatus(t, serveRecorder(srv, http.MethodPut, "/api/config", body), wantStatus)
		}
	}
	edit := func(minutes int) func(*testing.T, *Server) {
		return func(_ *testing.T, srv *Server) {
			externalEdit(srv, config.Config{RefreshInterval: minutes})
		}
	}
	tests := []struct {
		name        string
		start, want int
		change      func(*testing.T, *Server)
	}{
		{name: "dashboard changes it", start: startInterval, want: 5, change: put(`{"refresh_interval":5}`, http.StatusOK)},
		{name: "dashboard turns it off", start: startInterval, want: 0, change: put(`{"refresh_interval":0}`, http.StatusOK)},
		{name: "dashboard turns it on", start: 0, want: 5, change: put(`{"refresh_interval":5}`, http.StatusOK)},
		{name: "another setting leaves it", start: startInterval, want: startInterval, change: put(`{"theme":"x"}`, http.StatusOK)},
		{name: "failed save leaves it", start: startInterval, want: startInterval, change: func(t *testing.T, srv *Server) {
			srv.save = func(*config.Config) error { return errors.New("disk full") }
			put(`{"refresh_interval":5}`, http.StatusInternalServerError)(t, srv)
		}},
		{name: "edit of the file changes it", start: startInterval, want: 5, change: func(t *testing.T, srv *Server) {
			edit(5)(t, srv)
			srv.reloadConfigIfChanged()
		}},
		{name: "edit of the file turns it off", start: startInterval, want: 0, change: func(t *testing.T, srv *Server) {
			edit(0)(t, srv)
			srv.reloadConfigIfChanged()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{RefreshInterval: tt.start})
			sched := scheduled(t, srv, time.Duration(tt.start)*time.Minute, srv.RepoPaths)

			tt.change(t, srv)

			requireSchedule(t, srv, sched, tt.want)
		})
	}
}

func TestRefreshStatusNoticesAnEditOfTheFile(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{})
	sched := scheduled(t, srv, 0, srv.RepoPaths)
	externalEdit(srv, config.Config{RefreshInterval: 5})

	requireStatus(t, serveRecorder(srv, http.MethodGet, "/api/refresh-status", ""), http.StatusOK)

	requireSchedule(t, srv, sched, 5)
}

// An edit of the file that a scheduled run finds reschedules from within that
// run, whose callbacks take the config lock themselves.
func TestScheduledRunAppliesAnEditOfTheFile(t *testing.T) {
	cfg := config.Config{Repos: []config.RepoEntry{{Path: "/repo"}}, AutoSyncExcludedRepos: []string{git.PathToID("/repo")}}
	srv := testServerWithRepos(t, &cfg)
	externalEdit(srv, cfg) // the file says that the refresh is off
	sched := scheduled(t, srv, time.Millisecond, srv.RepoPaths)

	for deadline := time.Now().Add(10 * time.Second); sched.IsRunning(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the schedule was not turned off")
		}
	}
	if got := sched.Interval(); got != 0 {
		t.Errorf("Interval() = %v, want 0", got)
	}
}

func TestDrainedServerDoesNotRescheduleTheRefresh(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{})
	sched := scheduled(t, srv, time.Hour, srv.RepoPaths)
	if !srv.Drain(t.Context(), time.Second, 10*time.Second) {
		t.Fatal("Drain() = false")
	}
	externalEdit(srv, config.Config{RefreshInterval: 5})

	srv.reloadConfigIfChanged()

	if sched.IsRunning() {
		t.Error("running after Drain")
	}
}
