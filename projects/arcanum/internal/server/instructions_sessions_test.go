package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/instructions/proposal"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/repolock"
)

// stillWaiting is how long a start that has to wait is watched.
const stillWaiting = 50 * time.Millisecond

// startedSession is what agentSessionStarted returned.
type startedSession struct {
	ended func()
	err   error
}

// startWhileWriting holds the repository for a proposal, starts a session in the
// one at startIn, and returns once that is marked. finish ends the write.
func startWhileWriting(t *testing.T, f instructionsFixture, startIn string) (started <-chan startedSession, finish func(), written *atomic.Bool) {
	t.Helper()
	env, err := f.server.proposalEnv(newLocalRequest(http.MethodPost, proposalsPath, nil))
	if err != nil {
		t.Fatal(err)
	}
	inside, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	written = &atomic.Bool{}
	go func() {
		done <- env.Hold(f.repo, func() error {
			close(inside)
			<-release
			written.Store(true)
			return nil
		})
	}()
	<-inside
	results := make(chan startedSession, 1)
	go func() {
		ended, err := f.server.agentSessionStarted(startIn)
		results <- startedSession{ended, err}
	}()
	eventually(t, "the session was not marked", func() bool { return f.server.agentAtWork(startIn) })
	return results, func() {
		t.Helper()
		close(release)
		if err := <-done; err != nil {
			t.Errorf("the write failed: %v", err)
		}
	}, written
}

func TestAgentSessionWaitsForAProposalThatIsWritten(t *testing.T) {
	f := newInstructionsFixture(t)
	started, finish, written := startWhileWriting(t, f, f.repo)
	select {
	case got := <-started:
		t.Fatalf("it started during the write: %v", got.err)
	case <-time.After(stillWaiting):
	}
	finish()
	got := <-started
	if got.err != nil || !written.Load() {
		t.Fatalf("started = %v, written = %v", got.err, written.Load())
	}

	// Until it ends nothing is written, and then it can be.
	id := f.propose(t)
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), http.StatusConflict)
	f.agents(t, agentsText)
	got.ended()
	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/apply"), applyWriteBody), proposal.StatusApplied)
	f.agents(t, proposedText)

	ended, err := f.server.agentSessionStarted(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	requireStatus(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/undo"), ""), http.StatusConflict)
	f.agents(t, proposedText)
	ended()
	proposalDetail(t, serveRecorder(f.server, http.MethodPost, proposalPath(id, "/undo"), ""), proposal.StatusUndone)
}

func TestAgentSessionWaitsForNoOtherRepository(t *testing.T) {
	f := newInstructionsFixture(t)
	other := t.TempDir()
	started, finish, written := startWhileWriting(t, f, other)
	got := <-started
	if got.err != nil || written.Load() {
		t.Fatalf("started = %v, written = %v", got.err, written.Load())
	}
	got.ended()
	finish()
}

// A server that is stopped starts no session, and leaves no mark of one.
func TestAgentSessionGivesUpWaitingWhenTheServerStops(t *testing.T) {
	f := newInstructionsFixture(t)
	defer f.server.agents.writing(git.PathToID(f.repo))()
	if _, err := f.server.currentInstructions(t.Context()); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 1)
	go func() {
		_, err := f.server.agentSessionStarted(f.repo)
		results <- err
	}()
	eventually(t, "the session was not marked", func() bool { return f.server.agentAtWork(f.repo) })
	f.server.Close()
	err := <-results
	if !errors.Is(err, repolock.ErrClosed) || f.server.agentAtWork(f.repo) {
		t.Errorf("err = %v, marked = %v", err, f.server.agentAtWork(f.repo))
	}
}

func TestWriteAgentSessionError(t *testing.T) {
	for _, tt := range []struct {
		err    error
		status int
		body   string
	}{
		{repolock.ErrClosed, http.StatusServiceUnavailable, repolock.ErrClosed.Error()},
		{jobs.ErrUnavailable, http.StatusServiceUnavailable, codeJobsUnavailable},
		{errShortening, http.StatusConflict, errShortening.Error()},
		{jobs.ErrTooMany, http.StatusConflict, errAgentSessionInRepo},
		{jobs.ErrTooManyInAll, http.StatusConflict, "agent sessions run already"},
		{errors.New("broken"), http.StatusInternalServerError, "broken"},
	} {
		w := httptest.NewRecorder()
		writeAgentSessionError(w, fmt.Errorf("starting: %w", tt.err))
		requireStatus(t, w, tt.status)
		if !strings.Contains(w.Body.String(), tt.body) {
			t.Errorf("%v: body = %s", tt.err, w.Body)
		}
	}
}
