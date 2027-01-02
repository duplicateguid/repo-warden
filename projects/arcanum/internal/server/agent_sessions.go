package server

// Agent sessions that run in jobs, so that they outlive the page and this
// process. The rules are in terminal_agent.go, and the prompts.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/terminal"
	"udit.ca/arcanum/internal/terminal/host"
)

const (
	routeAgentSessions = routeInstructions + "/agent-sessions"

	// maxAgentSessionRequest bounds the body of a request for a session.
	maxAgentSessionRequest = 4 << 10

	// codeJobsUnavailable marks the refusal to start a session because this
	// machine cannot run jobs. One that ends with the page can still be started.
	codeJobsUnavailable = "jobs_unavailable"

	// agentSessionLabelFmt names the job of a session, after its agent.
	agentSessionLabelFmt = "%s session"

	errAgentSessionBody    = "the body has to be a repoId and a kind, and nothing else"
	errAgentSessionInRepo  = "An agent session already runs in this repository. Open that one, or end it first."
	errAgentSessionsFmt    = "%d agent sessions run already, which is as many as there may be. End one first."
	errAgentSessionRunning = "This session has not ended."
	errAgentSessionNoID    = "This session cannot be resumed: its agent was not given an id to find it by."
)

// agentSessionRequest asks for an agent session. It names no command.
type agentSessionRequest struct {
	RepoID string           `json:"repoId"`
	Kind   agentSessionKind `json:"kind"`
}

// agentSessionResponse is the answer to a request that started or resumed a
// session. A page can attach to the job at once.
type agentSessionResponse struct {
	JobID string `json:"jobId"`
}

// handleStartAgentSession starts a session in a job.
func (s *Server) handleStartAgentSession(w http.ResponseWriter, r *http.Request) {
	var req agentSessionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAgentSessionRequest))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errAgentSessionBody))
		return
	}
	if _, known := agentPrompts[req.Kind]; !known {
		writeJSON(w, http.StatusBadRequest, errorBody(errAgentSessionKind))
		return
	}
	cli, err := s.activeAgentCLI()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	session := jobs.Session{Tool: instructions.Tool(cli), Kind: string(req.Kind)}
	if cli.HasSessionID() {
		session.ID = newAgentSessionID()
	}
	s.startAgentSession(w, req.RepoID, session, false)
}

// handleResumeAgentSession starts a job that goes on with the session of one that
// has ended.
func (s *Server) handleResumeAgentSession(w http.ResponseWriter, r *http.Request) {
	job, err := s.agentSessionJob(chi.URLParam(r, "jobId"))
	if err != nil {
		writeJobError(w, err)
		return
	}
	switch {
	case !job.State.Finished():
		writeJSON(w, http.StatusConflict, errorBody(errAgentSessionRunning))
		return
	case job.Session.ID == "" || !agentcli.CLI(job.Session.Tool).HasSessionID():
		writeJSON(w, http.StatusConflict, errorBody(errAgentSessionNoID))
		return
	}
	// It may have been resumed elsewhere, as from the Sessions tab.
	snap, err := s.liveSessions()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody(errReadSessions+err.Error()))
		return
	}
	if live, found := latestSession(snap.Sessions, job.Session.ID); found {
		body := errorBody(fmt.Sprintf(errSessionLiveFmt, live.PID, live.Cwd))
		body[jsonKeyCode] = codeSessionLive
		writeJSON(w, http.StatusConflict, body)
		return
	}
	s.startAgentSession(w, job.RepoID, *job.Session, true)
}

// agentSessionJob returns the job of a session. For one of another kind it fails
// as if there were none.
func (s *Server) agentSessionJob(id string) (*jobs.Job, error) {
	job, err := s.jobs.Get(id)
	if err != nil {
		return nil, err
	}
	if job.Kind != jobs.KindSession || job.Session == nil {
		return nil, jobs.ErrNotFound
	}
	return job, nil
}

func (s *Server) startAgentSession(w http.ResponseWriter, repoID string, session jobs.Session, resume bool) {
	repo := s.findRepoByID(repoID)
	if repo == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	// Asked here too, since the answer can say what is wrong before there is a job.
	if _, err := AgentSessionCommand(session, resume); err != nil {
		writeJSON(w, http.StatusConflict, errorBody(err.Error()))
		return
	}
	// The mark is for the time until the job is on file, which then says it.
	started, err := s.agentSessionStarted(repo)
	if err != nil {
		writeAgentSessionError(w, err)
		return
	}
	defer started()
	job, err := s.jobs.StartSession(s.changeContext(), jobs.SessionSpec{
		RepoPath: repo,
		Label:    fmt.Sprintf(agentSessionLabelFmt, agentcli.CLI(session.Tool).Label()),
		Session:  session,
		Resume:   resume,
	})
	if err != nil {
		writeAgentSessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, agentSessionResponse{JobID: job.ID})
}

func writeAgentSessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrUnavailable):
		body := errorBody(err.Error())
		body[jsonKeyCode] = codeJobsUnavailable
		writeJSON(w, http.StatusServiceUnavailable, body)
	case errors.Is(err, repolock.ErrClosed):
		writeJSON(w, http.StatusServiceUnavailable, errorBody(err.Error()))
	case errors.Is(err, errShortening):
		writeJSON(w, http.StatusConflict, errorBody(err.Error()))
	case errors.Is(err, jobs.ErrTooMany):
		writeJSON(w, http.StatusConflict, errorBody(errAgentSessionInRepo))
	case errors.Is(err, jobs.ErrTooManyInAll):
		writeJSON(w, http.StatusConflict, errorBody(fmt.Sprintf(errAgentSessionsFmt, jobs.MaxSessions)))
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
	}
}

// AgentSessionCommand is the command of a session that runs in a job, for the
// process of the job. A session of a kind or an agent that is not known has none.
func AgentSessionCommand(session jobs.Session, resume bool) (terminal.Command, error) {
	cli, known := agentcli.Parse(string(session.Tool))
	prompt, hasPrompt := agentPrompts[agentSessionKind(session.Kind)]
	switch {
	case !known || !hasPrompt:
		return terminal.Command{}, errors.New(errAgentSessionKind)
	case !resume:
		return agentProgram(cli, cli.SessionArgv(prompt, session.ID))
	case !cli.HasSessionID():
		return terminal.Command{}, errors.New(errAgentSessionNoID)
	}
	return agentProgram(cli, cli.ResumeArgv(session.ID))
}

// newAgentSessionID returns a random UUID, the form that Claude Code asks for.
func newAgentSessionID() string {
	var id [16]byte
	_, _ = rand.Read(id[:]) // it never fails
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

// attachAgentSession connects a page to the terminal of a session, which goes on
// when the page leaves or this process stops. It never starts one. For a session
// that has ended the page is told just that.
func (s *Server) attachAgentSession(w http.ResponseWriter, r *http.Request, id string) {
	if _, err := s.agentSessionJob(id); err != nil {
		http.Error(w, errJobNotFound, http.StatusNotFound)
		return
	}
	page, err := s.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logf("ws upgrade: %v\n", err)
		return
	}
	defer func() { _ = page.Close() }()
	page.SetReadLimit(terminal.MaxInputMessage)

	// The request's context ends when the server is stopped.
	session, err := s.jobs.AttachSession(r.Context(), id)
	switch {
	case errors.Is(err, jobs.ErrFinished), errors.Is(err, jobs.ErrNotFound):
		refusePage(page, wsMessage{Type: terminal.MessageExit})
	case err != nil:
		refusePage(page, terminal.ErrorMessage(err.Error()))
	default:
		relaySession(r.Context(), page, session)
	}
}

// refusePage sends a page its only message, and waits for it to leave.
func refusePage(page *websocket.Conn, last wsMessage) {
	if page.WriteJSON(last) != nil {
		return
	}
	endPage(page)
	for {
		if _, _, err := page.NextReader(); err != nil {
			return
		}
	}
}

// endPage tells a page that no more comes, and gives it a moment to leave by
// itself. What it still sends has to be read until then: see closeOverflowed.
func endPage(page *websocket.Conn) {
	deadline := time.Now().Add(overflowGrace)
	_ = page.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), deadline)
	_ = page.NetConn().SetReadDeadline(deadline)
}

// relaySession passes messages on as they are, until either side is gone or ctx
// ends.
func relaySession(ctx context.Context, page, session *websocket.Conn) {
	defer func() { _ = session.Close() }()
	stop := context.AfterFunc(ctx, func() {
		_ = page.Close()
		_ = session.Close()
	})
	defer stop()

	sent := make(chan struct{})
	go func() {
		defer close(sent)
		relayOutput(page, session)
	}()
	relayInput(page, session)
	_ = session.Close()
	<-sent
}

// relayOutput sends the page what the session has for it, until either is gone.
func relayOutput(page, session *websocket.Conn) {
	for {
		kind, data, err := session.ReadMessage()
		if err != nil {
			break
		}
		_ = page.SetWriteDeadline(time.Now().Add(host.WriteTimeout))
		if page.WriteMessage(kind, data) != nil {
			_ = page.Close()
			return
		}
	}
	endPage(page)
}

// relayInput sends the session what the page has for it, until the page is gone.
// What comes after the session is gone is thrown away.
func relayInput(page, session *websocket.Conn) {
	gone := false
	for {
		kind, data, err := page.ReadMessage()
		if err != nil {
			return
		}
		if !gone {
			gone = session.WriteMessage(kind, data) != nil
		}
	}
}
