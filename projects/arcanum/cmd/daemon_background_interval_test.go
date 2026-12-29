package cmd

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scheduler"
)

// A refresh that is off at start can be turned on later, and then leaves the
// excluded repositories alone.
func TestStartForegroundAutoRefreshCanBeTurnedOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const repo = "/repo"
		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}}
		var log strings.Builder
		sched := scheduler.New(nil, nil)
		var asked []string
		startForegroundAutoRefresh(t.Context(), cfg, sched, func(id string) bool {
			asked = append(asked, id)
			return true
		}, &log)
		if sched.IsRunning() {
			t.Error("running while the refresh is off")
		}

		sched.SetInterval(time.Minute)
		time.Sleep(90 * time.Second)
		<-sched.Stop()

		if result := sched.LastResult(); result == nil || result.TotalSkipped != 1 {
			t.Errorf("LastResult() = %+v, want the repository skipped", result)
		}
		if len(asked) == 0 || asked[0] != git.PathToID(repo) {
			t.Errorf("asked about %v, want the repository", asked)
		}
	})
}

func TestStartForegroundAutoRefreshSchedule(t *testing.T) {
	tests := []struct {
		name    string
		minutes int
		wantLog string
	}{
		{name: "off", minutes: 0, wantLog: "disabled"},
		{name: "on", minutes: 30, wantLog: "every 30 minutes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var log strings.Builder
			sched := scheduler.New(nil, nil)

			startForegroundAutoRefresh(t.Context(), &config.Config{RefreshInterval: tt.minutes}, sched,
				func(string) bool { return false }, &log)
			defer func() { <-sched.Stop() }()

			if got, want := sched.Interval(), time.Duration(tt.minutes)*time.Minute; got != want {
				t.Errorf("Interval() = %v, want %v", got, want)
			}
			if sched.IsRunning() != (tt.minutes > 0) {
				t.Errorf("IsRunning() = %v", sched.IsRunning())
			}
			if !strings.Contains(log.String(), tt.wantLog) {
				t.Errorf("log = %q, want %q", log.String(), tt.wantLog)
			}
		})
	}
}
