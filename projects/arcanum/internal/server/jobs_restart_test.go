//go:build linux

package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/terminal"
)

// The server is stopped with a page attached. The agent goes on, and the next
// server shows it, with what it printed, and can end it.
func TestSessionOutlivesTheServer(t *testing.T) {
	w := newJobWorld(t)
	id := w.startSession("work")
	page := w.attach(id)
	page.enter("one")
	page.until("got one")

	w.stop()
	if last, _ := page.last(); last == terminal.MessageExit || last == terminal.MessageTakenOver {
		t.Errorf("last message = %q: the session has not ended, and the page has to come back", last)
	}
	if rec := w.await(id, jobs.StateRunning); !rec.CancelAskedAt.IsZero() {
		t.Error("the session was cancelled with the server")
	}

	w.start()
	heard := make(chan notification.Notification, 8)
	t.Cleanup(w.server().EventBus().Subscribe(notification.SubscribeFilter{
		Categories: []notification.Category{notification.CategoryJob},
	}, func(e notification.Event) { heard <- e.Notification }))
	if !w.server().agentAtWork(w.repo) {
		t.Error("the next server says that no agent is at work")
	}
	requireStatus(t, w.do(http.MethodPost, agentSessionsURL, `{"repoId":"`+w.id()+`","kind":"work"}`), http.StatusConflict)
	page = w.attach(id)
	page.until("got one")
	page.enter("two")
	page.until("got two")
	w.runs(1) // it is the same agent
	page.enter("bye")
	if last, _ := page.last(); last != terminal.MessageExit {
		t.Errorf("last message = %q, want exit", last)
	}
	w.await(id, jobs.StateDone)
	if got := next(t, heard); got.Metadata[metaJobID] != id {
		t.Errorf("notification = %+v", got)
	}
}

// A fix goes on without the server, and may end before there is another, which
// then says so.
func TestFixOutlivesTheServer(t *testing.T) {
	for name, endsBetween := range map[string]bool{"ends after the restart": false, "ends before the restart": true} {
		t.Run(name, func(t *testing.T) {
			w := newJobWorld(t)
			w.scanned()
			goOn := w.waiting()
			w.startFix(`{}`, statusStarted)
			id := w.fixJobs()[0].ID
			eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })
			w.stop()
			if endsBetween {
				goOn()
				w.await(id, jobs.StateDone)
			}
			w.start()
			if state := w.fixState(); state.JobID != id || (state.Status == security.FixDone) != endsBetween || state.Error != "" {
				t.Errorf("state = %+v after the restart", state)
			}
			goOn()
			w.await(id, jobs.StateDone)
			if state := w.fixState(); state.PRURL != worldPRURL || len(w.fixJobs()) != 1 {
				t.Errorf("state = %+v, jobs = %+v", state, w.fixJobs())
			}
			eventually(t, "the end was not announced", func() bool {
				rec, err := w.store.Get(id)
				return err == nil && rec.Announced
			})
		})
	}
}

// The machine was restarted, or pueued killed: nothing is left of what ran, and the
// server that comes says that it was interrupted, not that it failed.
func TestJobsThatVanishedWithTheServerAreInterrupted(t *testing.T) {
	w := newJobWorld(t)
	w.stop()
	session := w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateRunning, RepoID: w.id(), TaskID: new(int),
		Session: &jobs.Session{Tool: "claude", Kind: "work"}})
	fix := w.create(jobs.Job{Kind: jobs.KindFix, State: jobs.StateRunning, RepoID: w.id(), TaskID: new(int)})
	command := w.create(jobs.Job{Kind: jobs.KindCommand, State: jobs.StateRunning, RepoID: w.id(), TaskID: new(int)})
	w.queue.tasks = []pueue.Task{
		{ID: 0, JobID: session, State: pueue.StateDone}, {ID: 1, JobID: fix, State: pueue.StateDone}, {ID: 2, JobID: command, State: pueue.StateDone},
	}
	if err := w.fixes.SaveFixState(&security.FixJobState{RepoID: w.id(), Status: security.FixFixing, Step: 3, JobID: fix}); err != nil {
		t.Fatal(err)
	}
	w.start()
	for _, id := range []string{session, fix, command} {
		w.await(id, jobs.StateInterrupted)
		rr := w.do(http.MethodGet, "/api/jobs/"+id, "")
		requireStatus(t, rr, http.StatusOK)
		if got := decode[jobs.Job](t, rr); got.State != jobs.StateInterrupted {
			t.Errorf("the page gets %+v", got)
		}
	}
	if state := w.fixState(); state.Status != security.FixFailed || state.Error != security.ErrFixInterrupted.Error() {
		t.Errorf("fix = %+v", state)
	}
	if w.server().agentAtWork(w.repo) {
		t.Error("an agent is said to be at work")
	}
}

// A lock that a job held would keep the server from stopping, and be lost with it.
func TestJ9_NoRepositoryLockIsHeldForAJob(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	goOn := w.waiting()
	session := w.startSession("work")
	w.startFix(`{}`, statusStarted)
	eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	release, err := w.server().locks.Acquire(ctx, w.repo)
	if err != nil {
		t.Fatalf("the repository is locked while jobs run in it: %v", err)
	}
	release()
	w.stop() // which fails the test if it has to wait
	w.await(session, jobs.StateRunning)
	w.start()
	release, err = w.server().locks.Acquire(t.Context(), w.repo)
	if err != nil {
		t.Fatalf("the repository is locked after a restart: %v", err)
	}
	release()
	goOn()
}
