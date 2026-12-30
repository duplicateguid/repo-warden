package server

// A sync with assisted_rebase on, from the request to the notification, with git
// as it is and a stand-in for the agent.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/rebaseassist"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

const (
	assistTopic = "topic"
	assistMain  = "main"
	assistFile  = "f.txt"

	assistPatience = 30 * time.Second

	detailHandedOverToAgent = "rebase conflicts: handed to an agent"

	// resolveAgent finishes the rebase as an agent is asked to.
	resolveAgent = `: > "$AGENT_DIR/ran"
printf 'resolved\n' > f.txt
git add f.txt
git rebase --continue
`
	// failAgent gives up at once.
	failAgent = `: > "$AGENT_DIR/ran"
exit 1
`
	// idleAgent says that it is done and has done nothing.
	idleAgent = `: > "$AGENT_DIR/ran"
exit 0
`
	// hangAgent runs until it is stopped.
	hangAgent = `: > "$AGENT_DIR/ran"
sleep 60
`
)

// assistAgent puts a claude of the test's own, and a gol that does nothing for
// the scans, ahead on the PATH of a login shell. It returns their directory,
// which the script sees as AGENT_DIR.
func assistAgent(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agent is a POSIX sh script")
	}
	dir := t.TempDir()
	writeExecutable(t, dir, "claude", "#!/bin/sh\n"+script)
	writeExecutable(t, dir, "gol", "#!/bin/sh\nexit 0\n")
	if err := os.WriteFile(filepath.Join(dir, ".bash_profile"), []byte("export PATH=\""+dir+":$PATH\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("AGENT_DIR", dir)
	return dir
}

// gitOut runs git in dir and returns what it said.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), assistPatience)
	defer cancel()
	out, err := boundedexec.Command(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// conflictRepo is a clone in which topic, checked out and pushed, conflicts
// with what main has on origin.
type conflictRepo struct {
	origin, mine string
	// tip is where topic is.
	tip string
}

func newConflictRepo(t *testing.T) conflictRepo {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin, mine := filepath.Join(root, "origin.git"), filepath.Join(root, "mine")
	gitfixture.Git(t, root, "init", "--quiet", "--bare", "--initial-branch="+assistMain, origin)
	gitfixture.Git(t, root, "clone", "--quiet", origin, mine)
	gitfixture.Git(t, mine, "config", "user.name", "Tester")
	gitfixture.Git(t, mine, "config", "user.email", "tester@example.com")
	commit := func(content string) {
		if err := os.WriteFile(filepath.Join(mine, assistFile), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		gitfixture.Git(t, mine, "add", assistFile)
		gitfixture.Git(t, mine, "commit", "--quiet", "--message", "write "+strings.TrimSpace(content))
	}
	commit("base\n")
	gitfixture.Git(t, mine, "push", "--quiet", "origin", assistMain)
	gitfixture.Git(t, mine, "remote", "set-head", "origin", assistMain)
	gitfixture.Git(t, mine, "switch", "--quiet", "--create", assistTopic)
	commit("mine\n")
	gitfixture.Git(t, mine, "push", "--quiet", "--set-upstream", "origin", assistTopic)
	gitfixture.Git(t, mine, "switch", "--quiet", assistMain)
	commit("upstream\n")
	gitfixture.Git(t, mine, "push", "--quiet", "origin", assistMain)
	gitfixture.Git(t, mine, "switch", "--quiet", assistTopic)
	return conflictRepo{origin: origin, mine: mine, tip: gitOut(t, mine, "rev-parse", "HEAD")}
}

func (c conflictRepo) head(t *testing.T) string { return gitOut(t, c.mine, "rev-parse", "HEAD") }

func (c conflictRepo) pushed(t *testing.T) string {
	return gitOut(t, c.origin, "rev-parse", "refs/heads/"+assistTopic)
}

// assertUntouched requires that topic is checked out where it was, with no
// rebase under way, and that nothing was pushed.
func (c conflictRepo) assertUntouched(t *testing.T) {
	t.Helper()
	if branch := gitOut(t, c.mine, "branch", "--show-current"); branch != assistTopic {
		t.Errorf("on %q, want %s", branch, assistTopic)
	}
	if head := c.head(t); head != c.tip {
		t.Errorf("HEAD = %s, want %s", head, c.tip)
	}
	if pushed := c.pushed(t); pushed != c.tip {
		t.Errorf("origin/%s = %s, want %s", assistTopic, pushed, c.tip)
	}
}

// assistServer is a server that tracks a conflictRepo, with what it logs and
// publishes about rebases.
type assistServer struct {
	*Server
	repo   conflictRepo
	log    *syncLog
	events chan notification.Notification
}

func newAssistServer(t *testing.T, repo conflictRepo, dataDir string, on bool) *assistServer {
	t.Helper()
	cfg := &config.Config{MaxSessionSizeMB: 1, AssistedRebase: on, Repos: []config.RepoEntry{{Path: repo.mine}}}
	mock := &mockGit{getRepoInfo: func(p string) (*git.RepoInfo, error) {
		return &git.RepoInfo{ID: git.PathToID(p), Path: p}, nil
	}}
	srv := NewWithDeps(cfg, realSync{mock}, &mockScanner{}, func(*config.Config) error { return nil },
		WithSecurityDir(t.TempDir()), WithSessionDir(t.TempDir()), WithSyncStateDir(t.TempDir()),
		WithPluginDirs(dataDir, t.TempDir()))
	s := &assistServer{Server: srv, repo: repo, log: &syncLog{}, events: make(chan notification.Notification, 16)}
	srv.logWriter = s.log
	srv.assist.retry = time.Millisecond
	unsubscribe := srv.eventBus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{
		notification.EventRebaseHandedOver, notification.EventRebaseResolved, notification.EventRebaseRolledBack,
	}}, func(e notification.Event) { s.events <- e.Notification })
	t.Cleanup(func() {
		srv.Close()
		unsubscribe()
	})
	return s
}

func (s *assistServer) id() string { return git.PathToID(s.repo.mine) }

// sync asks for a sync of the repository, as the dashboard does, and returns its
// result.
func (s *assistServer) sync(t *testing.T) git.SyncResult {
	t.Helper()
	return s.syncWith(t, "")
}

// syncWith is sync with a body in the request.
func (s *assistServer) syncWith(t *testing.T, requestBody string) git.SyncResult {
	t.Helper()
	rr := serveRecorder(s.Server, http.MethodPost, "/api/repos/"+s.id()+"/sync", requestBody)
	requireStatus(t, rr, http.StatusOK)
	var body syncResponse
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return *body.Result
}

// syncInBulk asks for a sync of every repository, which does not ask for this
// one.
func (s *assistServer) syncInBulk(t *testing.T) git.SyncResult {
	t.Helper()
	rr := serveRecorder(s.Server, http.MethodPost, "/api/refresh", "")
	requireStatus(t, rr, http.StatusOK)
	var body []repoSyncResult
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return *body[0].Result
}

// await returns the next notification of a rebase, which is to be of the type.
func (s *assistServer) await(t *testing.T, want notification.EventType) notification.Notification {
	t.Helper()
	select {
	case got := <-s.events:
		if got.Type != want {
			t.Fatalf("notification = %s %q %q, want %s", got.Type, got.Title, got.Detail, want)
		}
		if got.RepoID != s.id() || got.Metadata["branch"] != assistTopic {
			t.Errorf("notification is of %q %q, want %q %q", got.RepoID, got.Metadata["branch"], s.id(), assistTopic)
		}
		return got
	case <-time.After(assistPatience):
		t.Fatalf("no %s notification; log:\n%s", want, s.log)
		panic("unreachable")
	}
}

// settled waits until the job of the repository is dealt with.
func (s *assistServer) settled(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(assistPatience); s.agentAt(s.repo.mine); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the job was not settled; log:\n%s", s.log)
		}
	}
}

func requireContains(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s = %q, want it to say %q", what, got, want)
		}
	}
}

func TestAssistedSyncPushesWhatTheAgentResolved(t *testing.T) {
	agent := assistAgent(t, resolveAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)

	result := s.sync(t)

	if result.Status != git.SyncStatusSkipped || result.Detail != detailHandedOverToAgent {
		t.Fatalf("result = %+v, want it handed over", result)
	}
	handed := s.await(t, notification.EventRebaseHandedOver)
	requireContains(t, "detail", handed.Detail, assistFile)
	resolved := s.await(t, notification.EventRebaseResolved)
	requireContains(t, "detail", resolved.Detail, assistFile, "rebased onto origin/"+assistMain)
	if resolved.Severity != notification.SeveritySuccess {
		t.Errorf("severity = %s, want success", resolved.Severity)
	}
	s.settled(t)
	if !pathExists(filepath.Join(agent, "ran")) {
		t.Error("the agent did not run")
	}
	if pushed, head := s.repo.pushed(t), s.repo.head(t); pushed != head || pushed == s.repo.tip {
		t.Errorf("origin has %s and HEAD is %s, want the rebased %s pushed", pushed, head, s.repo.tip)
	}

	rr := serveRecorder(s.Server, http.MethodGet, "/api/repos/"+s.id()+"/rebase-assist", "")
	requireStatus(t, rr, http.StatusOK)
	requireContains(t, "job", rr.Body.String(), `"status":"ended"`, `"branch":"topic"`, assistFile)
	rr = serveRecorder(s.Server, http.MethodDelete, "/api/repos/"+s.id()+"/rebase-assist", "")
	requireStatus(t, rr, http.StatusNotFound)
	requireContains(t, "body", rr.Body.String(), errNoRebaseAgent)

	s.Close()
	requireContains(t, "log", s.log.String(), logScanQueued)
}

// TestAssistedSyncRollsBackWhatIsNotAccepted covers an agent that fails and one
// that finishes without resolving anything. A later sync that was not asked of
// this repository does not hand the same conflict over again.
func TestAssistedSyncRollsBackWhatIsNotAccepted(t *testing.T) {
	tests := []struct {
		name   string
		script string
		why    string
	}{
		{name: "the agent fails", script: failAgent, why: "running claude"},
		{name: "the agent resolves nothing", script: idleAgent, why: "not accepted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := assistAgent(t, tt.script)
			s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)

			s.sync(t)
			s.await(t, notification.EventRebaseHandedOver)
			rolled := s.await(t, notification.EventRebaseRolledBack)
			s.settled(t)

			requireContains(t, "title", rolled.Title, string(notification.RebaseNotResolved))
			requireContains(t, "detail", rolled.Detail, tt.why, "rebase conflicts (auto-aborted)", detailNotAgain)
			s.repo.assertUntouched(t)

			if err := os.Remove(filepath.Join(agent, "ran")); err != nil {
				t.Fatal(err)
			}
			again := s.syncInBulk(t)
			if again.Status != git.SyncStatusFailed {
				t.Errorf("status = %s, want that of an aborted conflict", again.Status)
			}
			requireContains(t, "detail", again.Detail, reasonGivenUp)
			requireNone(t, "a second notification", s.events)
			if pathExists(filepath.Join(agent, "ran")) {
				t.Error("the agent ran again on the same conflict")
			}
			s.repo.assertUntouched(t)
		})
	}
}

func TestAssistedSyncTriesANewConflict(t *testing.T) {
	assistAgent(t, failAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	s.await(t, notification.EventRebaseRolledBack)
	s.settled(t)

	// Another commit makes it another conflict.
	gitfixture.Git(t, s.repo.mine, "commit", "--quiet", "--allow-empty", "--message", "more")

	if result := s.syncInBulk(t); result.Detail != detailHandedOverToAgent {
		t.Errorf("result = %+v, want it handed over", result)
	}
	s.await(t, notification.EventRebaseHandedOver)
	s.await(t, notification.EventRebaseRolledBack)
}

// A request can have a given-up conflict tried again: what failed can have been
// the agent and not the conflict. A plain sync of the one repository, which the
// dashboard's "Sync all" asks for each, does not.
func TestSyncThatAsksForARetry(t *testing.T) {
	agent := assistAgent(t, failAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	s.await(t, notification.EventRebaseRolledBack)
	s.settled(t)
	// The agent works now.
	writeExecutable(t, agent, "claude", "#!/bin/sh\n"+resolveAgent)
	requireContains(t, "detail", s.sync(t).Detail, reasonGivenUp)
	requireContains(t, "detail", s.syncWith(t, `{"retryRebase":false}`).Detail, reasonGivenUp)
	requireNone(t, "a notification", s.events)

	if result := s.syncWith(t, `{"retryRebase":true}`); result.Detail != detailHandedOverToAgent {
		t.Fatalf("result = %+v, want it handed over", result)
	}

	s.await(t, notification.EventRebaseHandedOver)
	s.await(t, notification.EventRebaseResolved)
	s.settled(t)
	if pushed := s.repo.pushed(t); pushed == s.repo.tip {
		t.Error("the result was not pushed")
	}
}

func TestAssistedSyncReportsAPushThatFails(t *testing.T) {
	assistAgent(t, resolveAgent)
	repo := newConflictRepo(t)
	writeExecutable(t, filepath.Join(repo.origin, "hooks"), "pre-receive", "#!/bin/sh\necho no >&2\nexit 1\n")
	s := newAssistServer(t, repo, t.TempDir(), true)

	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	failed := s.await(t, notification.EventRebaseRolledBack)
	s.settled(t)

	if failed.Severity != notification.SeverityError {
		t.Errorf("severity = %s, want error", failed.Severity)
	}
	requireContains(t, "title", failed.Title, string(notification.RebaseNotPushed))
	requireContains(t, "detail", failed.Detail, "push failed (reverted)", detailNotAgain)
	repo.assertUntouched(t)
	requireContains(t, "detail", s.syncInBulk(t).Detail, reasonGivenUp)
}

func TestCancelRebaseAssist(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	waitForFile(t, filepath.Join(agent, "ran"))

	rr := serveRecorder(s.Server, http.MethodDelete, "/api/repos/"+s.id()+"/rebase-assist", "")

	requireStatus(t, rr, http.StatusAccepted)
	requireContains(t, "job", rr.Body.String(), `"status":"resolving"`, `"agentCli":"claude"`)
	rolled := s.await(t, notification.EventRebaseRolledBack)
	requireContains(t, "detail", rolled.Detail, "cancelled by user", detailNotAgain)
	s.settled(t)
	s.repo.assertUntouched(t)
	requireContains(t, "detail", s.syncInBulk(t).Detail, reasonGivenUp)
}

func TestScheduledSyncHandsAConflictOver(t *testing.T) {
	assistAgent(t, resolveAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	release, err := s.locks.Acquire(t.Context(), s.repo.mine)
	if err != nil {
		t.Fatal(err)
	}

	result, err := s.scheduledSync(t.Context(), s.repo.mine)

	if err != nil || result.Detail != detailHandedOverToAgent {
		t.Fatalf("scheduledSync() = %+v, %v, want it handed over", result, err)
	}
	s.await(t, notification.EventRebaseHandedOver)
	// The job waits while the repository is busy.
	requireNone(t, "settled while the repository was held", s.events)
	release()
	s.await(t, notification.EventRebaseResolved)
	s.settled(t)
}

// A stop of the daemon lets the push of an accepted result finish: cut off after
// origin took it, the branch would go back and have diverged.
func TestStopDuringThePushLetsItFinish(t *testing.T) {
	agent := assistAgent(t, resolveAgent)
	repo, data := newConflictRepo(t), t.TempDir()
	pushing, finish := filepath.Join(agent, "pushing"), filepath.Join(agent, "finish")
	// The push waits in origin's hook until the server has been told to stop.
	writeExecutable(t, filepath.Join(repo.origin, "hooks"), "pre-receive", "#!/bin/sh\n: > '"+pushing+"'\n"+
		"for i in $(seq 600); do [ -e '"+finish+"' ] && exit 0; sleep 0.05; done\nexit 1\n")
	s := newAssistServer(t, repo, data, true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	waitForFile(t, pushing)

	drained := inBackground(func() bool { return s.Drain(context.Background(), assistPatience, assistPatience) })
	requireNone(t, "the server stopped with a push under way", drained)
	if err := os.WriteFile(finish, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if !awaitFrom(t, "end of the drain", drained) {
		t.Fatalf("Drain() = false; log:\n%s", s.log)
	}
	s.await(t, notification.EventRebaseResolved)
	if pushed, head := repo.pushed(t), repo.head(t); pushed != head || pushed == repo.tip {
		t.Errorf("origin has %s and HEAD is %s, want the rebased %s pushed", pushed, head, repo.tip)
	}
	if pathExists(filepath.Join(data, rebaseAssistDir, s.id()+".json")) {
		t.Error("the job is still saved")
	}
}

func TestSyncWithoutAssistAbortsAConflict(t *testing.T) {
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), false)

	result := s.sync(t)

	if result.Status != git.SyncStatusFailed || !strings.Contains(result.Detail, "auto-aborted") {
		t.Errorf("result = %+v, want an aborted conflict", result)
	}
	if _, ok := s.assist.resolver.Job(s.id()); ok {
		t.Error("there is a job")
	}
	s.repo.assertUntouched(t)
}

func TestConflictThatNoAgentGets(t *testing.T) {
	tests := []struct {
		name string
		act  func(s *assistServer)
		why  string
	}{
		{name: "the resolver is stopped", act: func(s *assistServer) { <-s.assist.resolver.Stop() }, why: rebaseassist.ErrStopped.Error()},
		{name: "the server is draining", act: func(s *assistServer) { s.draining.Store(true) }, why: errStopping.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
			release, err := s.locks.Acquire(t.Context(), s.repo.mine)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			tt.act(s)
			// A sync that is under way when a drain begins keeps the conflict.
			kept, err := git.SyncRepo(t.Context(), s.repo.mine, git.KeepConflict())
			if err != nil || kept.Kept == nil {
				t.Fatalf("SyncRepo() = %+v, %v, want a kept rebase", kept, err)
			}

			result, err := s.handOver(t.Context(), kept, false)

			if err != nil || result.Status != git.SyncStatusFailed {
				t.Fatalf("handOver() = %+v, %v, want an aborted conflict", result, err)
			}
			requireContains(t, "detail", result.Detail, "not handed to an agent, since "+tt.why)
			requireNone(t, "a notification", s.events)
			s.repo.assertUntouched(t)
		})
	}
}

func TestRollBackThatFailsIsReported(t *testing.T) {
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	gone := &git.KeptRebase{RepoPath: t.TempDir(), Branch: assistTopic}

	result, err := s.notHandedOver(t.Context(), gone, reasonGivenUp)

	if err == nil || result != nil {
		t.Fatalf("notHandedOver() = %+v, %v, want an error", result, err)
	}
	stuck := <-s.events
	requireContains(t, "title", stuck.Title, string(notification.RebaseStuck))
	requireContains(t, "detail", stuck.Detail, reasonGivenUp, "rolling back the rebase of topic")

	job := rebaseassist.Job{RepoID: git.PathToID(gone.RepoPath), Status: rebaseassist.StatusFailed, Error: "it broke", Kept: gone}
	if s.concludeRebase(t.Context(), job) {
		t.Error("concludeRebase() = changed, want not")
	}
	stuck = <-s.events
	requireContains(t, "detail", stuck.Detail, "it broke", "rolling back")
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(assistPatience); !pathExists(path); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not appear", path)
		}
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
