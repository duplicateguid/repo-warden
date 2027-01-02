//go:build linux

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/safepath"
	"udit.ca/arcanum/internal/terminal"
)

const (
	testSessionID = "0f8fad5b-d9cb-469f-a165-70867728950e"
	// listens says what it is given, until its terminal is hung up.
	listens = `echo "pid $$."; while read -r line; do echo "got $line"; done`
)

func parseMessage(t *testing.T, data []byte) *terminal.Message {
	t.Helper()
	message := &terminal.Message{}
	if err := json.Unmarshal(data, message); err != nil {
		t.Fatalf("message %q: %v", data, err)
	}
	return message
}

func sessionSpec(repo string) SessionSpec {
	return SessionSpec{RepoPath: repo, Label: "Claude session", Session: Session{Tool: "claude", Kind: "work", ID: testSessionID}}
}

// runs has sessions run a shell script in place of an agent.
func runs(script string) func(*Runner) {
	return func(r *Runner) {
		r.UseSessions(func(Session, bool) (terminal.Command, error) {
			return terminal.Command{Path: "/bin/sh", Args: []string{"-c", script}, Env: os.Environ()}, nil
		})
	}
}

// plainLogin makes the login shell one that reads no profile, and has what is set.
func plainLogin(t *testing.T, set string) {
	t.Helper()
	shell := filepath.Join(t.TempDir(), "shell")
	script := "#!/bin/sh\n" + set + "\neval \"$3\"\n"
	if err := os.WriteFile(shell, []byte(script), 0o700); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
}

// newSessions is a Manager whose sessions run script, for count repositories.
func newSessions(t *testing.T, script string, count int) (*Manager, *hostingQueue, []string) {
	t.Helper()
	shortConfigDir(t)
	plainLogin(t, "")
	var repos []string
	for range count {
		repos = append(repos, t.TempDir())
	}
	m, queue := newHosting(t, runs(script), repos...)
	return m, queue, repos
}

func startSession(t *testing.T, m *Manager, repo string) string {
	t.Helper()
	job, err := m.StartSession(t.Context(), sessionSpec(repo))
	if err != nil {
		t.Fatalf("StartSession() = %v", err)
	}
	return job.ID
}

// awaitState waits for a job and its task to end.
func awaitState(t *testing.T, m *Manager, id string, want State) *Record {
	t.Helper()
	eventually(t, "the job ends", func() bool { return m.ended(t.Context(), id) })
	return wantState(t, m.store, id, want)
}

// The page goes, and then the daemon. The agent does not notice, and the next
// daemon shows what it printed meanwhile.
func TestSessionOutlivesThePageAndTheDaemon(t *testing.T) {
	m, queue, repos := newSessions(t, listens, 1)
	id := startSession(t, m, repos[0])
	first := attach(t, m, id)
	first.enter("one")
	first.until("got one")
	pid := first.shown.String()
	if err := first.conn.Close(); err != nil {
		t.Fatal(err)
	}

	next := NewManager(m.store, queue, m.tracked, t.Logf)
	if unfinished, err := next.reconcile(t.Context()); err != nil || !unfinished {
		t.Errorf("reconcile() = %v, %v, want the session to be left", unfinished, err)
	}
	second := attach(t, next, id)
	second.until("got one")
	second.enter("two")
	second.until("got two")
	line := pid[strings.Index(pid, "pid "):]
	if line = line[:strings.Index(line, ".")]; !strings.Contains(second.shown.String(), line) {
		t.Errorf("%q is not in %q: it is another agent", line, second.shown.String())
	}
	if ids, err := next.SessionRepos(); err != nil || !slices.Equal(ids, []string{git.PathToID(repos[0])}) {
		t.Errorf("SessionRepos() = %q, %v", ids, err)
	}

	if err := next.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if last := second.end(); last != terminal.MessageExit {
		t.Errorf("last message = %s, want exit", last)
	}
	wantState(t, m.store, id, StateCancelled)
	if ids, err := next.SessionRepos(); err != nil || len(ids) > 0 {
		t.Errorf("SessionRepos() = %q, %v once it has ended", ids, err)
	}
	if _, err := next.AttachSession(t.Context(), id); !errors.Is(err, ErrFinished) {
		t.Errorf("AttachSession() = %v, want ErrFinished", err)
	}
}

func TestSessionIsTakenOver(t *testing.T) {
	m, _, repos := newSessions(t, listens, 1)
	id := startSession(t, m, repos[0])
	first := attach(t, m, id)
	first.enter("one")
	first.until("got one")
	second := attach(t, m, id)
	if last := first.end(); last != terminal.MessageTakenOver {
		t.Errorf("last message of the first page = %s, want taken_over", last)
	}
	second.enter("two")
	second.until("got two")
	wantState(t, m.store, id, StateRunning)
}

func TestSessionEndsWithItsAgent(t *testing.T) {
	for script, tt := range map[string]struct {
		want State
		code int
	}{
		"read -r line; exit 0": {StateDone, 0},
		"read -r line; exit 3": {StateFailed, 3},
	} {
		t.Run(script, func(t *testing.T) {
			m, _, repos := newSessions(t, script, 1)
			id := startSession(t, m, repos[0])
			p := attach(t, m, id)
			p.enter("bye")
			if last := p.end(); last != terminal.MessageExit {
				t.Errorf("last message = %s, want exit", last)
			}
			rec := awaitState(t, m, id, tt.want)
			if rec.ExitCode == nil || *rec.ExitCode != tt.code {
				t.Errorf("exit code = %v, want %d", rec.ExitCode, tt.code)
			}
			if _, err := os.Stat(mustSocketPath(t, id)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the socket is left: %v", err)
			}
		})
	}
}

// An agent that will not go, and what it started, end with the session.
func TestSessionThatIgnoresTheHangup(t *testing.T) {
	m, _, repos := newSessions(t, `trap "" HUP TERM; sleep 60 & echo "child $!."; while :; do sleep 0.1; done`, 1)
	id := startSession(t, m, repos[0])
	p := attach(t, m, id)
	p.until(".\r\n")
	rec := wantState(t, m.store, id, StateRunning)
	if len(rec.Groups) != 1 || !realProcesses.running(rec.Groups[0]) {
		t.Fatalf("groups = %+v, want that of the agent", rec.Groups)
	}
	if err := m.Cancel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	wantState(t, m.store, id, StateCancelled)
	if left := realProcesses.members(rec.Groups[0].PID); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
}

// The agent goes when it is hung up, and leaves a program that does not. Without a
// Manager, which would stop it too.
func TestSessionWhoseChildIgnoresTheHangup(t *testing.T) {
	shortConfigDir(t)
	plainLogin(t, "")
	repo := t.TempDir()
	child := filepath.Join(t.TempDir(), "child")
	r := newRunner(t, repo)
	runs(`(trap "" HUP; exec sleep 60) & echo $! >"` + child + `"; trap "exit 0" HUP; while :; do sleep 0.1; done`)(r.Runner)
	id := mustCreate(t, r.store, Record{
		Job: Job{Kind: KindSession, RepoID: git.PathToID(repo), Session: &Session{Tool: "claude", Kind: "work"}}, RepoPath: repo, Input: json.RawMessage(`{}`),
	}).ID
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- r.Run(ctx, id) }()
	stat, there := realProcesses.stat(pidIn(t, child))
	if !there {
		t.Fatal("the child does not run")
	}
	t.Cleanup(func() { _ = syscall.Kill(-stat.group, syscall.SIGKILL) })
	stop()
	<-ended // the record says how
	wantState(t, r.store, id, StateInterrupted)
	if left := realProcesses.members(stat.group); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
}

// Sessions are refused, never queued: one in a repository, and MaxSessions in all.
func TestSessionLimits(t *testing.T) {
	m, _, repos := newSessions(t, listens, MaxSessions+1)
	first := startSession(t, m, repos[0])
	if _, err := m.StartSession(t.Context(), sessionSpec(repos[0])); !errors.Is(err, ErrTooMany) {
		t.Errorf("a second in the repository: %v, want ErrTooMany", err)
	}
	for _, repo := range repos[1:MaxSessions] {
		startSession(t, m, repo)
	}
	if _, err := m.StartSession(t.Context(), sessionSpec(repos[MaxSessions])); !errors.Is(err, ErrTooManyInAll) {
		t.Errorf("one more in all: %v, want ErrTooManyInAll", err)
	}
	if all, err := m.List(""); err != nil || len(all) != MaxSessions {
		t.Errorf("%d jobs, %v; want that none was made for the refused ones", len(all), err)
	}
	if err := m.Cancel(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	startSession(t, m, repos[MaxSessions])
}

// Requests that come at once get no more than one that comes after another.
func TestLimitInAllHoldsForJobsMadeAtOnce(t *testing.T) {
	for kind, limit := range maxInAll {
		t.Run(string(kind), func(t *testing.T) {
			var repos []string
			for range 3 * limit {
				repos = append(repos, t.TempDir())
			}
			m, _ := newManager(t, repos...)
			var starting sync.WaitGroup
			for _, repo := range repos {
				starting.Go(func() {
					if _, err := m.Start(t.Context(), agentSpec(kind, repo)); err != nil && !errors.Is(err, ErrTooManyInAll) {
						t.Error(err)
					}
				})
			}
			starting.Wait()
			all, err := m.List("")
			if err != nil || len(all) != limit {
				t.Fatalf("%d jobs were made, %v; want %d", len(all), err, limit)
			}
			// The limit is that of the kind: the other one has its own.
			for other := range maxInAll {
				if _, err := m.Start(t.Context(), agentSpec(other, repos[0])); other != kind && err != nil {
					t.Errorf("Start(%s) = %v beside %d of %s", other, err, limit, kind)
				}
			}
			setState(t, m.store, all[0].ID, StateDone)
			if _, err := m.Start(t.Context(), agentSpec(kind, freeRepo(repos, all))); err != nil {
				t.Errorf("Start() = %v once one has ended", err)
			}
		})
	}
}

// agentSpec is a job of a kind that has a limit in all.
func agentSpec(kind Kind, repo string) Spec {
	spec := Spec{Kind: kind, RepoPath: repo, Input: SessionInput{}}
	if kind == KindFix {
		spec.Input = fixRequestFor("main")
		return spec
	}
	spec.Session = &Session{Tool: "claude", Kind: "work"}
	return spec
}

// freeRepo is a repository that none of the jobs is in.
func freeRepo(repos []string, taken []Job) string {
	return repos[slices.IndexFunc(repos, func(repo string) bool {
		return !slices.ContainsFunc(taken, func(job Job) bool { return job.RepoID == git.PathToID(repo) })
	})]
}

func TestSessionThatDoesNotStart(t *testing.T) {
	for name, tt := range map[string]struct {
		setUp func(*Runner)
		want  string
	}{
		"no such agent": {func(r *Runner) {
			r.UseSessions(func(Session, bool) (terminal.Command, error) {
				return terminal.Command{}, errors.New("Claude was not found")
			})
		}, "the agent did not start: Claude was not found"},
		"no sessions": {func(*Runner) {}, "the agent did not start: not allowed: no agent sessions"},
		"a program that is not there": {func(r *Runner) {
			r.UseSessions(func(Session, bool) (terminal.Command, error) {
				return terminal.Command{Path: "/nowhere/agent"}, nil
			})
		}, "/nowhere/agent"},
	} {
		t.Run(name, func(t *testing.T) {
			shortConfigDir(t)
			plainLogin(t, "")
			repo := t.TempDir()
			m, _ := newHosting(t, tt.setUp, repo)
			_, err := m.StartSession(t.Context(), sessionSpec(repo))
			if !errors.Is(err, ErrSessionStart) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("StartSession() = %v, want ErrSessionStart with %q", err, tt.want)
			}
			all, err := m.List("")
			if err != nil || len(all) != 1 || all[0].State != StateFailed {
				t.Errorf("jobs = %+v, %v; want one that failed", all, err)
			}
		})
	}
}

// Nobody is there any more who asked for it, so it must not start later.
func TestSessionThatIsLateIsCalledOff(t *testing.T) {
	shortConfigDir(t)
	repo := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		m, queue := newManager(t, repo)
		begin := time.Now()
		if _, err := m.StartSession(t.Context(), sessionSpec(repo)); !errors.Is(err, ErrSessionStart) {
			t.Errorf("StartSession() = %v, want ErrSessionStart", err)
		}
		if took := time.Since(begin); took < sessionStart || took > sessionStart+time.Second {
			t.Errorf("gave up after %s, want %s", took, sessionStart)
		}
		all, err := m.List("")
		if err != nil || len(all) != 1 || all[0].State != StateCancelled || queue.has(all[0].ID) {
			t.Errorf("jobs = %+v, %v; want one that is cancelled, without a task", all, err)
		}
	})
}

func TestAttachRefuses(t *testing.T) {
	shortConfigDir(t)
	m, queue := newManager(t)
	if _, err := m.AttachSession(t.Context(), "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no job: %v, want ErrNotFound", err)
	}
	if _, err := m.AttachSession(t.Context(), started(t, m, queue, StateRunning)); !errors.Is(err, ErrNotFound) {
		t.Errorf("a command: %v, want ErrNotFound", err)
	}
}

// A runner that was killed leaves its socket, which nobody answers.
func TestJ6_AVanishedSessionIsInterruptedAndItsAgentStopped(t *testing.T) {
	shortConfigDir(t)
	m, queue := newManager(t)
	agent, _ := group(t, "", "echo started; exec sleep 60")
	id := mustCreate(t, m.store, Record{
		Job:    Job{Kind: KindSession, State: StateRunning, TaskID: new(int), Session: &Session{Tool: "claude", Kind: "work"}},
		Groups: []Process{agent},
	}).ID
	if err := os.MkdirAll(config.RunDir(), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mustSocketPath(t, id), nil, filePerm); err != nil {
		t.Fatal(err)
	}
	queue.set(id, pueue.StateDone)
	if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	wantState(t, m.store, id, StateInterrupted)
	if left := realProcesses.members(agent.PID); len(left) > 0 {
		t.Errorf("the agent is left: %v", left)
	}
	if _, err := os.Stat(mustSocketPath(t, id)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the socket is left: %v", err)
	}
	if _, err := m.AttachSession(t.Context(), id); !errors.Is(err, ErrFinished) {
		t.Errorf("AttachSession() = %v, want ErrFinished", err)
	}
}

// What the daemon refuses is also refused by the runner, for a file that was
// changed since.
func TestJ3_SessionsAreCheckedWhenMadeAndWhenRun(t *testing.T) {
	repo := t.TempDir()
	good := Session{Tool: "claude", Kind: "work", ID: testSessionID}
	for name, tt := range map[string]struct {
		session *Session
		input   any
		repo    string
	}{
		"no session":                  {nil, SessionInput{}, repo},
		"no agent":                    {&Session{Kind: "work"}, SessionInput{}, repo},
		"no purpose":                  {&Session{Tool: "claude"}, SessionInput{}, repo},
		"a flag for an id":            {&Session{Tool: "claude", Kind: "work", ID: "--dangerously-skip-permissions"}, SessionInput{}, repo},
		"an id with more behind it":   {&Session{Tool: "claude", Kind: "work", ID: testSessionID + " -p x"}, SessionInput{}, repo},
		"resuming without an id":      {&Session{Tool: "claude", Kind: "work"}, SessionInput{Resume: true}, repo},
		"input that is not one":       {&good, 7, repo},
		"no repository":               {&good, SessionInput{}, ""},
		"a repository that is not in": {&good, SessionInput{}, os.TempDir()},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t, repo)
			_, err := m.Start(t.Context(), Spec{Kind: KindSession, RepoPath: tt.repo, Session: tt.session, Input: tt.input})
			if err == nil {
				t.Error("Start() succeeded")
			}
			queue.wantCalls(t)

			r := newRunner(t, repo)
			r.UseSessions(func(Session, bool) (terminal.Command, error) {
				t.Error("the program was asked for")
				return terminal.Command{}, errors.New("no")
			})
			input, err := json.Marshal(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			rec := Record{Job: Job{Kind: KindSession, Session: tt.session}, RepoPath: tt.repo, Input: input}
			if tt.repo != "" {
				rec.RepoID = git.PathToID(tt.repo)
			}
			id := mustCreate(t, r.store, rec).ID
			if err := r.Run(t.Context(), id); err == nil {
				t.Error("Run() succeeded")
			}
			wantState(t, r.store, id, StateFailed)
		})
	}
}

func TestJ3_TheRunnerChecksTheLimitInAllAgain(t *testing.T) {
	for kind, limit := range maxInAll {
		t.Run(string(kind), func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			for i := range limit {
				mustCreate(t, r.store, Record{Job: Job{Kind: kind, State: StateRunning, RepoID: "other" + strconv.Itoa(i)}})
			}
			spec := agentSpec(kind, repo)
			input, err := json.Marshal(spec.Input)
			if err != nil {
				t.Fatal(err)
			}
			id := mustCreate(t, r.store, Record{
				Job: Job{Kind: kind, RepoID: git.PathToID(repo), Session: spec.Session}, RepoPath: repo, Input: input,
			}).ID
			if err := r.Run(t.Context(), id); !errors.Is(err, ErrTooManyInAll) {
				t.Errorf("Run() = %v, want ErrTooManyInAll", err)
			}
			wantState(t, r.store, id, StateFailed)
		})
	}
}

// Written out: what is added here is a name or a path, never a key or a token.
func TestJ1_TheNamesAskedOfTheLoginShellAreExact(t *testing.T) {
	want := []string{"AQUA_GLOBAL_CONFIG", "AQUA_ROOT_DIR", "CLAUDE_CONFIG_DIR", "COPILOT_HOME"}
	if !slices.Equal(loginVars, want) {
		t.Errorf("loginVars = %q, want %q", loginVars, want)
	}
}

// The environment of a job lacks what an agent is found by and signs in with. The
// login shell has it, and what the job has counts more.
func TestJ1_AnAgentGetsOnlyNamedVariablesOfTheLoginShell(t *testing.T) {
	shortConfigDir(t)
	plainLogin(t, "export AQUA_ROOT_DIR=/login/aqua COPILOT_HOME=/login/copilot GH_TOKEN=secret")
	repo := t.TempDir()
	const script = `echo "$AQUA_ROOT_DIR|$COPILOT_HOME|$CLAUDE_CONFIG_DIR|$GH_TOKEN|$ARCANUM_JOB_ID|$PWD."; read -r line`
	m, _ := newHosting(t, func(r *Runner) {
		r.UseSessions(func(Session, bool) (terminal.Command, error) {
			return terminal.Command{
				Path: "/bin/sh", Args: []string{"-c", script},
				Env: []string{"PATH=" + os.Getenv("PATH"), "COPILOT_HOME=/job/copilot"},
			}, nil
		})
	}, repo)
	id := startSession(t, m, repo)
	attach(t, m, id).until("/login/aqua|/job/copilot|||" + id + "|" + repo + ".")
}

// An agent may do without what the login shell has.
func TestSessionWithoutALoginShell(t *testing.T) {
	m, _, repos := newSessions(t, listens, 1)
	t.Setenv("SHELL", "/nowhere/shell")
	id := startSession(t, m, repos[0])
	attach(t, m, id).until("pid ")
}

func mustSocketPath(t *testing.T, id string) string {
	t.Helper()
	path, err := socketPath(id)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// No id leads to a file outside the directory of sockets.
func TestSocketRefusesAnIDThatIsAPath(t *testing.T) {
	shortConfigDir(t)
	outside := filepath.Join(filepath.Dir(config.RunDir()), "x"+socketExt)
	if err := os.MkdirAll(config.RunDir(), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, nil, filePerm); err != nil {
		t.Fatal(err)
	}
	m, _ := newManager(t)
	for _, id := range []string{"", "..", "../x", "a/../../x", `..\x`, "/x"} {
		t.Run(id, func(t *testing.T) {
			_, pathErr := socketPath(id)
			_, listenErr := listenSession(id)
			_, attachErr := m.AttachSession(t.Context(), id)
			for name, err := range map[string]error{
				"socketPath": pathErr, "removeSocket": removeSocket(id),
				"listenSession": listenErr, "AttachSession": attachErr,
			} {
				if !errors.Is(err, safepath.ErrInvalidName) {
					t.Errorf("%s() = %v, want ErrInvalidName", name, err)
				}
			}
		})
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("the file outside: %v", err)
	}
}

func TestSocketIsForTheUserOnly(t *testing.T) {
	shortConfigDir(t)
	if err := os.MkdirAll(config.RunDir(), 0o755); err != nil { //nolint:gosec // it is to be closed
		t.Fatal(err)
	}
	// What a runner that was killed has left is no obstacle.
	if err := os.WriteFile(mustSocketPath(t, "x"), nil, filePerm); err != nil {
		t.Fatal(err)
	}
	listener, err := listenSession("x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	info, err := os.Stat(config.RunDir())
	if err != nil || info.Mode().Perm() != dirPerm {
		t.Errorf("directory = %v, %v; want mode %o", info.Mode(), err, dirPerm)
	}
}

func TestSocketThatCannotBeMade(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, filePerm); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", file)
	plainLogin(t, "")
	repo := t.TempDir()
	m, _ := newHosting(t, runs("echo started; exec sleep 60"), repo)
	if _, err := m.StartSession(t.Context(), sessionSpec(repo)); !errors.Is(err, ErrSessionStart) {
		t.Errorf("StartSession() = %v, want ErrSessionStart", err)
	}
	all, err := m.store.List(Filter{})
	if err != nil || len(all) != 1 || len(all[0].Groups) != 1 {
		t.Fatalf("jobs = %+v, %v", all, err)
	}
	if realProcesses.running(all[0].Groups[0]) {
		t.Error("the agent runs on, where no page can reach it")
	}
}
