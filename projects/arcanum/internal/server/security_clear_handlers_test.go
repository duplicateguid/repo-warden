package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

const (
	clearingBody = `"status":"clearing"`
	idleBody     = `"status":"idle"`
)

func TestAnswerClearFix(t *testing.T) {
	refusal := errors.New("a fix was started for repo meanwhile")
	tests := []struct {
		name string
		err  error
		code int
		want string
	}{
		{name: "cleared", code: http.StatusOK, want: `"status":"cleared"`},
		{name: "run still stopping", err: fmt.Errorf("still stopping: %w", context.DeadlineExceeded), code: http.StatusAccepted, want: clearingBody},
		{name: "request given up", err: fmt.Errorf("still stopping: %w", context.Canceled), code: http.StatusAccepted, want: clearingBody},
		{name: "refused", err: refusal, code: http.StatusConflict, want: `"error":"` + refusal.Error() + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			answerClearFix(rr, tt.err)
			requireStatus(t, rr, tt.code)
			if !strings.Contains(rr.Body.String(), tt.want) {
				t.Fatalf("body %q does not contain %q", rr.Body.String(), tt.want)
			}
		})
	}
}

// A clear whose cancelled run is still stopping is under way: 202, and the fix
// state says so until it has ended.
func TestClearFixStateWhileTheRunIsStillStopping(t *testing.T) {
	repo := gitfixture.Repo(t, 0)
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})

	// The agent provider holds the run up: it does not end when cancelled.
	entered, release := make(chan struct{}), make(chan struct{})
	releaseRun := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseRun) // before the server is closed, which waits for the run
	srv.securityFixer.SetAgentProvider(func() security.FixAgent {
		close(entered)
		<-release
		return security.FixAgent{}
	})
	srv.securityFixer.FixAsync(id, repo, "main", nil)
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the fix never reached its agent")
	}

	clearPath := "/api/repos/" + id + "/security/fix-state"
	statePath := "/api/repos/" + id + "/security/fix/state"
	requireBody := func(rr *httptest.ResponseRecorder, code int, want string) {
		t.Helper()
		requireStatus(t, rr, code)
		if !strings.Contains(rr.Body.String(), want) {
			t.Fatalf("body %q does not contain %q", rr.Body.String(), want)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodDelete, clearPath, nil).WithContext(ctx))
	requireBody(rr, http.StatusAccepted, clearingBody)
	requireBody(serveRecorder(srv, http.MethodGet, statePath, ""), http.StatusOK, clearingBody)

	releaseRun()
	// A second request waits for the clear that is under way.
	requireBody(serveRecorder(srv, http.MethodDelete, clearPath, ""), http.StatusOK, `"status":"cleared"`)
	requireBody(serveRecorder(srv, http.MethodGet, statePath, ""), http.StatusOK, idleBody)
}
