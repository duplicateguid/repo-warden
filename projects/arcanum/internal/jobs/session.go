package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/safepath"
	"udit.ca/arcanum/internal/shellenv"
	"udit.ca/arcanum/internal/terminal"
	"udit.ca/arcanum/internal/terminal/host"
)

const (
	// The size of a session's terminal until a page sends its own.
	sessionCols = 80
	sessionRows = 24

	// sessionStart is how long a session may take until a page can attach.
	sessionStart = 5 * time.Second
	sessionPoll  = 50 * time.Millisecond
	// loginTimeout is for the login shell, and well within sessionStart.
	loginTimeout = 2 * time.Second
	// reasonBytes is how much of the output of a session that did not start is
	// looked at for the reason.
	reasonBytes = 4 << 10

	socketExt = ".sock"
)

// ErrSessionStart says that the agent of a session did not start.
var ErrSessionStart = errors.New("the agent did not start")

// sessionID is the form of the ids that Arcanum gives to sessions. Nothing else
// gets into a command line.
var sessionID = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// loginVars are names that an agent needs to be found or to find its sign-in, and
// that the environment of a job lacks: see pueue.allowedVars. The first two are of
// aqua, which can stand in for a CLI. Names and paths only.
var loginVars = []string{"AQUA_GLOBAL_CONFIG", "AQUA_ROOT_DIR", "CLAUDE_CONFIG_DIR", "COPILOT_HOME"}

// Session is what there is to know about the agent session of a KindSession job.
type Session struct {
	// Tool is the agent that runs.
	Tool instructions.Tool `json:"tool"`
	// Kind is what the session was started for, as the request named it.
	Kind string `json:"kind"`
	// ID is the tool's own id of the session, absent if it is not known. A session
	// without one cannot be resumed.
	ID string `json:"id,omitempty"`
}

// SessionInput is the input of a KindSession job.
type SessionInput struct {
	// Resume goes on with the session that has the ID, in place of a new one.
	Resume bool `json:"resume,omitempty"`
}

// SessionCommand returns the program of a session, and fails for one that may not
// run. The program is never in the job's file.
type SessionCommand func(session Session, resume bool) (terminal.Command, error)

// UseSessions has session jobs run what command returns. Without it there is
// nothing to run, and such a job fails.
func (r *Runner) UseSessions(command SessionCommand) { r.sessions = command }

// sessionJobs is the kind of KindSession: an agent in a terminal that the runner
// holds and serves on a socket, so that it outlives the page and the daemon.
var sessionJobs = kind{
	group:    pueue.GroupAgents,
	parallel: MaxAgents,
	perRepo:  1,
	check:    checkSession,
	run:      runSession,
}

func checkSession(rec *Record, _ FindCantrip) error {
	_, err := sessionInput(rec)
	return err
}

func sessionInput(rec *Record) (SessionInput, error) {
	var input SessionInput
	if err := json.Unmarshal(rec.Input, &input); err != nil {
		return input, fmt.Errorf("reading the session: %w", err)
	}
	session := rec.Session
	switch {
	case session == nil || session.Tool == "" || session.Kind == "":
		return input, fmt.Errorf("%w: a session without an agent or a purpose", ErrNotAllowed)
	case session.ID != "" && !sessionID.MatchString(session.ID):
		return input, fmt.Errorf("%w: the id of the session", ErrNotAllowed)
	case session.ID == "" && input.Resume:
		return input, fmt.Errorf("%w: resuming a session without an id", ErrNotAllowed)
	}
	return input, nil
}

// runSession starts the agent, serves its terminal, and returns when the agent
// has ended. Nothing else ends it but a stop of the job.
func runSession(ctx context.Context, run *Run) error {
	sess, leader, err := run.startSession(ctx)
	if err != nil {
		return err
	}
	// Served only now, so that a socket means an agent that has started.
	listener, err := listenSession(run.rec.ID)
	if err != nil {
		run.endSession(sess, leader)
		return err
	}
	hosted := host.New(sess)
	go func() { run.runner.report(hosted.Serve(listener)) }()

	select {
	case <-sess.Ended():
	case <-ctx.Done():
		run.endSession(sess, leader)
	}
	hosted.Finish(ctx)
	if !background.Wait(ctx, sess.Ended()) {
		return ctx.Err() // it is being stopped, and could not be killed
	}
	state, err := sess.Exit()
	run.exitCode = exitCode(state)
	awaitStop(ctx, err)
	if ctx.Err() != nil {
		// An agent that is hung up can exit as if it were done.
		return ctx.Err()
	}
	return err
}

// startSession starts the agent, and records it, so that it can be found if this
// process is killed.
func (r *Run) startSession(ctx context.Context) (*terminal.Session, Process, error) {
	input, err := sessionInput(r.rec)
	if err != nil {
		return nil, Process{}, err
	}
	if r.runner.sessions == nil {
		return nil, Process{}, fmt.Errorf("%w: no agent sessions", ErrNotAllowed)
	}
	command, err := r.runner.sessions(*r.rec.Session, input.Resume)
	if err != nil {
		return nil, Process{}, err
	}
	command.Env = append(r.withLoginVars(ctx, command.Env), jobIDVar+"="+r.rec.ID)
	sess, err := terminal.NewCommandSession(command, r.dir(), sessionCols, sessionRows)
	if err != nil {
		return nil, Process{}, err
	}
	leader := r.runner.processes.identify(sess.PID())
	if err := r.update(func(rec *Record) { rec.Groups = append(rec.Groups, leader) }); err != nil {
		r.endSession(sess, leader)
		return nil, Process{}, err
	}
	return sess, leader, nil
}

// withLoginVars adds the loginVars that env lacks and the login shell has. An
// agent may do without them, so it starts also if the shell cannot be asked.
func (r *Run) withLoginVars(ctx context.Context, env []string) []string {
	limited, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	values, err := shellenv.LoginVars(limited, loginVars...)
	if err != nil {
		r.runner.report(err)
		return env
	}
	// The last value of a variable counts, so those that are there come last.
	var added []string
	for i, value := range values {
		if value != "" {
			added = append(added, loginVars[i]+"="+value)
		}
	}
	return append(added, env...)
}

// endSession hangs the agent up, as a terminal that closes does, and stops it and
// what is left of its group if that does not help.
func (r *Run) endSession(sess *terminal.Session, leader Process) {
	_ = sess.Close() // it only fails if it is closed
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if endedWithin(sess, stopDelay) {
			break
		}
		_ = signalGroup(sess.PID(), signal) // it may have ended just now
	}
	if err := r.runner.processes.stopGroup(context.Background(), leader, r.rec.ID); err != nil {
		r.runner.report(err)
	}
}

func endedWithin(sess *terminal.Session, grace time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	return background.Wait(ctx, sess.Ended())
}

// socketPath is where the session of a job is served. It fails with
// safepath.ErrInvalidName for an id that could lead out of the directory.
func socketPath(id string) (string, error) {
	path, err := safepath.Join(config.RunDir(), "", id, socketExt)
	if err != nil {
		return "", fmt.Errorf("locating the socket: %w", err)
	}
	return path, nil
}

// removeSocket removes what a runner that was killed has left.
func removeSocket(id string) error {
	path, err := socketPath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// SessionSpec is an agent session to be started.
type SessionSpec struct {
	RepoPath string
	Label    string
	Session  Session
	// Resume goes on with the session that has the ID.
	Resume bool
}

// StartSession starts an agent session, and returns once a page can attach to it.
// It fails as Start does, with ErrTooMany if the repository has one and with
// ErrTooManyInAll if MaxSessions run, and with ErrSessionStart if the agent does
// not start. The job has then ended.
func (m *Manager) StartSession(ctx context.Context, spec SessionSpec) (*Job, error) {
	job, err := m.Start(ctx, Spec{
		Kind: KindSession, RepoPath: spec.RepoPath, Label: spec.Label,
		Session: &spec.Session, Input: SessionInput{Resume: spec.Resume},
	})
	if err != nil {
		return nil, err
	}
	err = m.awaitSession(ctx, job.ID, func() error {
		path, err := socketPath(job.ID)
		if err != nil {
			return err
		}
		_, err = os.Stat(path)
		return err
	})
	switch {
	case err == nil:
		return job, nil
	case errors.Is(err, ErrFinished):
		return nil, fmt.Errorf("%w%s", ErrSessionStart, m.lastWords(ctx, job.ID))
	}
	// It must not start later, with nobody there who asked for it.
	if cancelErr := m.Cancel(ctx, job.ID); cancelErr != nil && !errors.Is(cancelErr, ErrFinished) {
		m.logf("job %s: %v", job.ID, cancelErr)
	}
	return nil, fmt.Errorf("%w within %s", ErrSessionStart, sessionStart)
}

// SessionRepos returns the ids of the repositories that have a session which has not
// ended, as the files of the jobs say: it is right also after a restart.
func (m *Manager) SessionRepos() ([]string, error) {
	records, err := m.unfinished()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, rec := range records {
		if rec.Kind == KindSession {
			ids = append(ids, rec.RepoID)
		}
	}
	return ids, nil
}

// AttachSession attaches to the terminal of a session, for which it waits if that
// is only starting. It fails with ErrNotFound if there is no such session and with
// ErrFinished for one that has ended.
func (m *Manager) AttachSession(ctx context.Context, id string) (*websocket.Conn, error) {
	path, err := socketPath(id)
	if err != nil {
		return nil, err
	}
	var conn *websocket.Conn
	err = m.awaitSession(ctx, id, func() (err error) {
		conn, err = host.Dial(ctx, path)
		return err
	})
	return conn, err
}

// awaitSession tries reach until it succeeds, for up to sessionStart. It fails
// with ErrFinished once the job has ended.
func (m *Manager) awaitSession(ctx context.Context, id string, reach func() error) error {
	deadline := time.NewTimer(sessionStart)
	defer deadline.Stop()
	for {
		rec, err := m.store.Get(id)
		switch {
		case err != nil:
			return err
		case rec.Kind != KindSession:
			return fmt.Errorf("%w: %q is no session", ErrNotFound, id)
		case rec.State.Finished():
			return ErrFinished
		}
		if err = reach(); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("the session cannot be reached: %w", err)
		case <-time.After(sessionPoll):
		}
	}
}

// lastWords is the last line that the runner of a job printed, to follow an
// error, or nothing.
func (m *Manager) lastWords(ctx context.Context, id string) string {
	lines, _, err := m.ReadTail(ctx, id, reasonBytes)
	if err != nil || len(lines) == 0 {
		return ""
	}
	return ": " + strings.TrimPrefix(lines[len(lines)-1], reportPrefix)
}

// listenSession returns the socket of a session, which only the user can reach.
func listenSession(id string) (net.Listener, error) {
	path, err := socketPath(id)
	if err != nil {
		return nil, err
	}
	dir := config.RunDir()
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return nil, fmt.Errorf("the directory of sockets: %w", err)
	}
	// One that was there may be open to others.
	if err := os.Chmod(dir, dirPerm); err != nil {
		return nil, fmt.Errorf("the directory of sockets: %w", err)
	}
	if err := removeSocket(id); err != nil {
		return nil, err
	}
	return net.Listen("unix", path)
}
