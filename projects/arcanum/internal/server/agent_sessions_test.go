//go:build linux

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/terminal"
)

const agentSessionsURL = "/api" + routeAgentSessions

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func remarshalMessage(t *testing.T, data []byte) wsMessage {
	t.Helper()
	var message wsMessage
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatalf("message %q: %v", data, err)
	}
	return message
}

func TestAgentSessionRunsAsAJob(t *testing.T) {
	for kind, prompt := range agentPrompts {
		for _, cli := range agentcli.Supported() {
			t.Run(string(cli)+" "+string(kind), func(t *testing.T) {
				w := newJobWorld(t)
				w.server().cfg.AgentCLI = string(cli)
				id := w.startSession(string(kind))
				job := w.await(id, jobs.StateRunning).Job
				if job.Session == nil || job.Label != cli.Label()+" session" || string(job.Session.Tool) != string(cli) || job.Session.Kind != string(kind) {
					t.Fatalf("job = %+v", job)
				}
				want := []string{"-i", prompt}
				if cli == agentcli.Claude {
					want = []string{"--session-id", job.Session.ID, prompt}
					if !uuidV4.MatchString(job.Session.ID) {
						t.Errorf("session id = %q", job.Session.ID)
					}
				} else if job.Session.ID != "" {
					t.Errorf("session id = %q for an agent that takes none", job.Session.ID)
				}
				if got := w.runs(1)[0]; !slices.Equal(got, want) {
					t.Errorf("the agent got %q, want %q", got, want)
				}
				if !w.server().agentAtWork(w.repo) {
					t.Error("no agent is said to be at work")
				}
				p := w.attach(id)
				p.enter("bye")
				if last, _ := p.last(); last != terminal.MessageExit {
					t.Errorf("last message = %q, want exit", last)
				}
				w.await(id, jobs.StateDone)
				if w.server().agentAtWork(w.repo) {
					t.Error("an agent is still said to be at work")
				}
			})
		}
	}
}

// A job says whether its session has ended, also to what asks under another path.
func TestAgentSessionInAJobUnderAnotherPath(t *testing.T) {
	w := newJobWorld(t)
	linked := linkedPath(t, w.repo)
	track(w.server(), w.repo, linked)
	id := w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateQueued, RepoID: git.PathToID(linked)})
	if !w.server().agentAtWork(w.repo) {
		t.Error("no agent is said to be at work")
	}
	if _, err := w.store.Update(id, func(rec *jobs.Record) error { rec.State = jobs.StateDone; return nil }); err != nil {
		t.Fatal(err)
	}
	if w.server().agentAtWork(w.repo) {
		t.Error("an agent is still said to be at work")
	}
}

func TestAgentSessionRefuses(t *testing.T) {
	good := func(w *jobWorld) string { return fmt.Sprintf(`{"repoId":%q,"kind":"work"}`, w.id()) }
	body := func(text string) func(*jobWorld) string { return func(*jobWorld) string { return text } }
	for name, tt := range map[string]struct {
		setUp  func(w *jobWorld)
		body   func(w *jobWorld) string
		status int
		want   string
		code   string
	}{
		"no body":     {body: body(""), status: http.StatusBadRequest, want: errAgentSessionBody},
		"a command":   {body: body(`{"repoId":"x","kind":"work","command":"id"}`), status: http.StatusBadRequest, want: errAgentSessionBody},
		"a long body": {body: body(`{"repoId":"` + strings.Repeat("x", maxAgentSessionRequest) + `"}`), status: http.StatusBadRequest, want: errAgentSessionBody},
		"no kind":     {body: body(`{"repoId":"x"}`), status: http.StatusBadRequest, want: errAgentSessionKind},
		"no such repository": {
			body: body(`{"repoId":"x","kind":"work"}`), status: http.StatusNotFound, want: errRepoNotFound,
		},
		"one in the repository": {
			setUp: func(w *jobWorld) {
				w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateQueued, RepoID: w.id()})
			},
			body: good, status: http.StatusConflict, want: errAgentSessionInRepo,
		},
		"as many as there may be": {
			setUp: func(w *jobWorld) {
				for i := range jobs.MaxSessions {
					w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateQueued, RepoID: fmt.Sprint(i)})
				}
			},
			body: good, status: http.StatusConflict, want: fmt.Sprintf(errAgentSessionsFmt, jobs.MaxSessions),
		},
		"jobs are switched off": {
			setUp: func(w *jobWorld) { w.server().cfg.Jobs.Enabled = new(bool) },
			body:  good, status: http.StatusServiceUnavailable, want: jobs.ErrSwitchedOff.Error(), code: codeJobsUnavailable,
		},
		"pueue does not start": {
			setUp: func(w *jobWorld) { w.queue.setBroken(true) },
			body:  good, status: http.StatusServiceUnavailable, want: pueueBroken, code: codeJobsUnavailable,
		},
		"no agent": {
			setUp: func(w *jobWorld) { useCommands(w.t, nil) },
			body:  good, status: http.StatusConflict, want: "Claude was not found",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newJobWorld(t)
			if tt.setUp != nil {
				tt.setUp(w)
			}
			before, _ := w.store.List(jobs.Filter{})
			rr := w.do(http.MethodPost, agentSessionsURL, tt.body(w))
			requireStatus(t, rr, tt.status)
			got := decode[map[string]string](t, rr)
			if !strings.Contains(got[jsonKeyError], tt.want) || got[jsonKeyCode] != tt.code {
				t.Errorf("answer = %v, want %q with code %q", got, tt.want, tt.code)
			}
			if after, err := w.store.List(jobs.Filter{}); err != nil || len(after) != len(before) {
				t.Errorf("%d jobs, %v; want no new one", len(after), err)
			}
			if w.server().agents.repoIDs() != nil {
				t.Error("the repository is still marked")
			}
		})
	}
}

func TestAgentSessionErrors(t *testing.T) {
	for err, want := range map[error]int{
		errShortening:        http.StatusConflict,
		jobs.ErrSessionStart: http.StatusInternalServerError,
		errors.New("disk"):   http.StatusInternalServerError,
	} {
		rr := httptest.NewRecorder()
		writeAgentSessionError(rr, err)
		if rr.Code != want || decode[map[string]string](t, rr)[jsonKeyError] != err.Error() {
			t.Errorf("%v: %d %s, want %d", err, rr.Code, rr.Body, want)
		}
	}
}

func TestAgentSessionIsResumed(t *testing.T) {
	w := newJobWorld(t)
	id := w.startSession("work")
	sessionID := w.await(id, jobs.StateRunning).Session.ID
	resume := agentSessionsURL + "/" + id + "/resume"
	rr := w.do(http.MethodPost, resume, "")
	requireStatus(t, rr, http.StatusConflict)
	if !strings.Contains(rr.Body.String(), errAgentSessionRunning) {
		t.Errorf("answer = %s", rr.Body)
	}
	w.runs(1)
	requireStatus(t, w.do(http.MethodPost, "/api/jobs/"+id+"/cancel", ""), http.StatusOK)
	w.await(id, jobs.StateCancelled)

	// It was resumed elsewhere.
	w.sessions.set(familiar.Session{ID: sessionID, PID: 7, Cwd: w.repo, Status: "busy"})
	if err := w.server().familiars.watcher.Load().Poll(); err != nil {
		t.Fatal(err)
	}
	rr = w.do(http.MethodPost, resume, "")
	requireStatus(t, rr, http.StatusConflict)
	if got := decode[map[string]string](t, rr); got[jsonKeyCode] != codeSessionLive {
		t.Errorf("answer = %v", got)
	}
	w.sessions.set()
	eventually(t, "the session is still listed", func() bool {
		_ = w.server().familiars.watcher.Load().Poll()
		snap, err := w.server().liveSessions()
		return err == nil && len(snap.Sessions) == 0
	})

	rr = w.do(http.MethodPost, resume, "")
	requireStatus(t, rr, http.StatusOK)
	next := decode[agentSessionResponse](t, rr).JobID
	if got := w.runs(2)[1]; next == id || !slices.Equal(got, []string{"--resume", sessionID}) {
		t.Errorf("job %s: the agent got %q", next, got)
	}
	if got := w.await(next, jobs.StateRunning).Session.ID; got != sessionID {
		t.Errorf("session id = %q, want %q", got, sessionID)
	}
}

func TestAgentSessionThatCannotBeResumed(t *testing.T) {
	w := newJobWorld(t)
	ended := func(session *jobs.Session, kind jobs.Kind, repoID string) string {
		return w.create(jobs.Job{Kind: kind, State: jobs.StateDone, RepoID: repoID, Session: session})
	}
	claude := jobs.Session{Tool: "claude", Kind: "work", ID: newAgentSessionID()}
	for name, tt := range map[string]struct {
		id     string
		status int
	}{
		"no job":               {"none", http.StatusNotFound},
		"a command":            {ended(nil, jobs.KindCommand, w.id()), http.StatusNotFound},
		"no id":                {ended(&jobs.Session{Tool: "claude", Kind: "work"}, jobs.KindSession, w.id()), http.StatusConflict},
		"Copilot":              {ended(&jobs.Session{Tool: "copilot", Kind: "work", ID: claude.ID}, jobs.KindSession, w.id()), http.StatusConflict},
		"a repository removed": {ended(&claude, jobs.KindSession, git.PathToID(t.TempDir())), http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			requireStatus(t, w.do(http.MethodPost, agentSessionsURL+"/"+tt.id+"/resume", ""), tt.status)
		})
	}
	w.sessions.fail()
	if err := w.server().familiars.watcher.Load().Poll(); err == nil {
		t.Fatal("the registry can be read")
	}
	requireStatus(t, w.do(http.MethodPost, agentSessionsURL+"/"+ended(&claude, jobs.KindSession, w.id())+"/resume", ""),
		http.StatusServiceUnavailable)
}

func TestAgentSessionCommand(t *testing.T) {
	newJobWorld(t)
	for name, tt := range map[string]struct {
		session jobs.Session
		resume  bool
		ok      bool
	}{
		"a session":              {jobs.Session{Tool: "claude", Kind: "work"}, false, true},
		"resumed":                {jobs.Session{Tool: "claude", Kind: "work", ID: "x"}, true, true},
		"another agent":          {jobs.Session{Tool: "bash", Kind: "work"}, false, false},
		"another kind":           {jobs.Session{Tool: "claude", Kind: "other"}, false, false},
		"Copilot is not resumed": {jobs.Session{Tool: "copilot", Kind: "work", ID: "x"}, true, false},
	} {
		if _, err := AgentSessionCommand(tt.session, tt.resume); (err == nil) != tt.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAgentSessionInTwoWindows(t *testing.T) {
	w := newJobWorld(t)
	id := w.startSession("work")
	first := w.attach(id)
	first.enter("one")
	first.until("got one")
	second := w.attach(id)
	second.until("got one")
	if last, text := first.last(); last != terminal.MessageTakenOver || text == "" {
		t.Errorf("the first window got %q %q, want that it was taken over", last, text)
	}
	second.enter("two")
	second.until("got two")
	w.runs(1)
}

func TestAttachToASessionThatIsNotThere(t *testing.T) {
	w := newJobWorld(t)
	for name, id := range map[string]string{
		"no job":    "none",
		"a command": w.create(jobs.Job{Kind: jobs.KindCommand, State: jobs.StateDone}),
	} {
		conn, resp, err := w.dial(id)
		if err == nil {
			_ = conn.Close()
			t.Fatalf("%s: attached", name)
		}
		if resp == nil || resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %v, want 404", name, resp)
		}
	}
	over := w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateDone, Session: &jobs.Session{Tool: "claude", Kind: "work"}})
	if last, _ := w.attach(over).last(); last != terminal.MessageExit {
		t.Errorf("last message of one that has ended = %q, want exit", last)
	}
}

// Its page is told rather than left with an empty terminal.
func TestAttachToASessionThatDoesNotAnswer(t *testing.T) {
	w := newJobWorld(t)
	w.stop() // nothing may find that the job has vanished
	id := w.create(jobs.Job{Kind: jobs.KindSession, State: jobs.StateRunning, Session: &jobs.Session{Tool: "claude", Kind: "work"}})
	w.start()
	if last, text := w.attach(id).last(); last != terminal.MessageError || text == "" {
		t.Errorf("last message = %q %q, want an error", last, text)
	}
}
