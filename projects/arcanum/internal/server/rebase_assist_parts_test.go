package server

// What holds around an assisted rebase: a restart, the worktree it is in, the
// routes, the setting and the conflicts that were given up.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/rebaseassist"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

// hangingServer is a server whose agent is at work, and does not end.
func hangingServer(t *testing.T, repo conflictRepo, data, agent string) *assistServer {
	t.Helper()
	s := newAssistServer(t, repo, data, true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	waitForFile(t, filepath.Join(agent, "ran"))
	return s
}

// A stop of the daemon rolls the rebase back, as a cancel does, before it ends.
func TestStopRollsBackWhatAnAgentHas(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo, data := newConflictRepo(t), t.TempDir()
	s := hangingServer(t, repo, data, agent)

	if !s.Drain(t.Context(), time.Second, assistPatience) {
		t.Fatalf("Drain() = false; log:\n%s", s.log)
	}

	// Done by the time that Drain returns.
	repo.assertUntouched(t)
	if pathExists(filepath.Join(data, rebaseAssistDir, s.id()+".json")) {
		t.Error("the job is still saved")
	}
	rolled := s.await(t, notification.EventRebaseRolledBack)
	requireContains(t, "detail", rolled.Detail, "Arcanum was stopping or restarting")
	if strings.Contains(rolled.Detail, detailNotAgain) {
		t.Errorf("detail = %q: a stop is no failure of the agent", rolled.Detail)
	}
}

// TestRecoverRollsBackWhatACrashLeft leaves the job saved, as a daemon that was
// killed does: the next server rolls the rebase back.
func TestRecoverRollsBackWhatACrashLeft(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo, data := newConflictRepo(t), t.TempDir()
	first := hangingServer(t, repo, data, agent)
	// A server that can hold nothing settles nothing.
	first.locks.Close()
	<-first.assist.resolver.Stop()
	first.Close()
	requireNone(t, "the rebase was settled", first.events)
	if !pathExists(filepath.Join(data, rebaseAssistDir, first.id()+".json")) {
		t.Fatal("the job was not left saved")
	}

	second := newAssistServer(t, repo, data, true)
	if !second.agentAt(repo.mine) {
		t.Error("the worktree of a saved job is not held")
	}
	second.RecoverRebases()

	rolled := second.await(t, notification.EventRebaseRolledBack)
	requireContains(t, "detail", rolled.Detail, "cut off by a restart")
	if strings.Contains(rolled.Detail, detailNotAgain) {
		t.Errorf("detail = %q: a restart is no failure of the agent", rolled.Detail)
	}
	second.settled(t)
	repo.assertUntouched(t)
	// So the conflict is handed over again.
	if result := second.syncInBulk(t); result.Detail != detailHandedOverToAgent {
		t.Errorf("result = %+v, want it handed over", result)
	}
}

func TestStopThatCannotRollBackInTime(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo, data := newConflictRepo(t), t.TempDir()
	s := hangingServer(t, repo, data, agent)
	s.assist.stopWait = assistPatience
	release, err := s.locks.Acquire(t.Context(), repo.mine)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	s.stopRebaseAgents(10 * time.Millisecond)

	requireContains(t, "log", s.log.String(), "not settled within")
	// The locks close next, which ends the wait for the repository.
	s.locks.Close()
	<-s.assist.resolver.Stop()
	if !pathExists(filepath.Join(data, rebaseAssistDir, s.id()+".json")) {
		t.Error("the job was not left for the next start")
	}
}

// Nothing moves a branch or removes the repository while an agent has a rebase
// of it: what the agent made is not checked yet.
func TestChangesAreRefusedWhileAnAgentIsAtWork(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo := newConflictRepo(t)
	s := hangingServer(t, repo, t.TempDir(), agent)
	at := "/api/repos/" + s.id()
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "amend and push", method: http.MethodPost, path: at + "/amend", body: `{"push":true,"message":"x"}`},
		{name: "amend", method: http.MethodPost, path: at + "/amend", body: `{"push":false}`},
		{name: "pull", method: http.MethodPost, path: at + "/pull"},
		{name: "refresh the branches", method: http.MethodPost, path: at + "/refresh-branches"},
		{name: "delete", method: http.MethodDelete, path: at},
	}
	head := repo.head(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(s.Server, tt.method, tt.path, tt.body)

			requireStatus(t, rr, http.StatusConflict)
			requireContains(t, "body", rr.Body.String(), errAgentAtWork.Error())
			if got := repo.head(t); got != head {
				t.Errorf("HEAD = %s, want it left at %s", got, head)
			}
			if got := repo.pushed(t); got != repo.tip {
				t.Errorf("origin has %s, want %s", got, repo.tip)
			}
		})
	}
}

// A repository goes with all of its worktrees, so a job in any of them keeps it.
func TestDeleteOfARepositoryWithAnAgentInAWorktree(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo := newConflictRepo(t)
	s := hangingServer(t, repo, t.TempDir(), agent)
	linked := filepath.Join(t.TempDir(), "linked")
	gitfixture.Git(t, repo.mine, "worktree", "add", "--quiet", "--detach", linked, assistMain)

	err := s.removeRepository(t.Context(), linked)

	if !errors.Is(err, errAgentAtWork) || !pathExists(linked) {
		t.Errorf("removeRepository() = %v, want %v", err, errAgentAtWork)
	}
}

func TestRemoveRepository(t *testing.T) {
	srv, _ := newDrainServer(t, &mockGit{})
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := srv.removeRepository(t.Context(), repo); err != nil || pathExists(repo) {
		t.Errorf("removeRepository() = %v, want it gone", err)
	}
	// A path that cannot be a directory cannot be removed.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := srv.removeRepository(t.Context(), filepath.Join(file, "repo"))
	if err == nil || !strings.Contains(err.Error(), "failed to delete directory") {
		t.Errorf("removeRepository() = %v, want the failure", err)
	}
}

func TestDailyScanLeavesARebaseAnAgentHas(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	repo := newConflictRepo(t)
	s := hangingServer(t, repo, t.TempDir(), agent)
	scanner := newFakeBackgroundScanner()

	// It would wait for the scan that it queued, which does not end here.
	s.scanIfStillDue(t.Context(), scanner, repo.mine)

	requireNone(t, "a scan was queued", scanner.queued)
}

// A push that a stop cut off is not held against the conflict.
func TestPushCutOffByAStopIsNotGivenUp(t *testing.T) {
	stopped, stop := context.WithCancel(context.Background())
	stop()
	tests := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{name: "the push failed", ctx: context.Background(), want: true},
		{name: "the stop cut it off", ctx: stopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newDrainServer(t, &mockGit{})
			kept := &git.KeptRebase{RepoPath: t.TempDir(), Branch: assistTopic}
			result := &git.SyncResult{Status: git.SyncStatusFailed, Detail: "push failed (reverted): signal: killed"}

			srv.rebaseAccepted(tt.ctx, rebaseassist.Job{Kept: kept}, result)

			if got := srv.assist.givenUp.holds(kept); got != tt.want {
				t.Errorf("given up = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWorktreeWithAnAgentIsKept(t *testing.T) {
	agent := assistAgent(t, hangAgent)
	s := newAssistServer(t, newConflictRepo(t), t.TempDir(), true)
	s.sync(t)
	s.await(t, notification.EventRebaseHandedOver)
	waitForFile(t, filepath.Join(agent, "ran"))

	if got := s.removeRefusal(s.repo.mine); got != errAgentAtWork.Error() {
		t.Errorf("removeRefusal() = %q, want %q", got, errAgentAtWork)
	}
	hold := s.holdWorktree(t.Context())
	if release, err := hold(s.repo.mine, s.repo.mine); !errors.Is(err, errAgentAtWork) || release != nil {
		t.Errorf("holdWorktree() error = %v, want %v", err, errAgentAtWork)
	}
	// The refused hold let go of the worktree again.
	release, err := s.locks.Acquire(t.Context(), s.repo.mine)
	if err != nil {
		t.Fatalf("Acquire() = %v after a refused hold", err)
	}
	if _, err := hold(s.repo.mine, s.repo.mine); !errors.Is(err, repolock.ErrBusy) {
		t.Errorf("holdWorktree() of a busy worktree = %v, want %v", err, repolock.ErrBusy)
	}
	release()

	s.assist.resolver.Cancel(s.id())
	s.await(t, notification.EventRebaseRolledBack)
	s.settled(t)
	release, err = hold(s.repo.mine, s.repo.mine)
	if err != nil {
		t.Fatalf("holdWorktree() after the job = %v", err)
	}
	release()
}

// A cancel is noted even when the rebase is then left for the next start.
func TestCancelIsNotedWhenTheRebaseIsLeft(t *testing.T) {
	srv, _ := newDrainServer(t, &mockGit{})
	srv.locks.Close()
	kept := &git.KeptRebase{RepoPath: t.TempDir(), Branch: assistTopic}
	job := rebaseassist.Job{Status: rebaseassist.StatusStopped, Error: "cancelled by user", Kept: kept}

	if srv.settleRebase(t.Context(), job) {
		t.Error("settleRebase() = true with the locks closed, want false")
	}
	if !srv.assist.givenUp.holds(kept) {
		t.Error("the cancelled conflict is not noted")
	}
}

// A stop of the daemon calls for the rollback, so the wait for the repository
// goes on after the context of the resolver has ended.
func TestSettleWaitsOutASyncAfterAStop(t *testing.T) {
	repo := t.TempDir()
	srv, _ := newDrainServer(t, &mockGit{}, repo)
	srv.assist.retry = time.Millisecond
	release, err := srv.locks.Acquire(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	job := rebaseassist.Job{RepoID: git.PathToID(repo), Kept: &git.KeptRebase{RepoPath: repo, Branch: assistTopic}}

	settled := inBackground(func() bool { return srv.settleRebase(ctx, job) })
	requireNone(t, "settled while the repository was held", settled)
	release()

	if !awaitFrom(t, "answer", settled) {
		t.Error("settleRebase() = false, want true")
	}
}

// TestSettleFailsOnlyWhenStopping covers a job whose repository cannot be held.
func TestSettleFailsOnlyWhenStopping(t *testing.T) {
	stopped, stop := context.WithCancel(context.Background())
	stop()
	tests := []struct {
		name string
		ctx  context.Context
		// held keeps the repository busy, and closed closes the locks.
		held, closed bool
	}{
		{name: "the locks are closed", ctx: context.Background(), closed: true},
		{name: "the repository stays busy after a stop", ctx: stopped, held: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			srv, log := newDrainServer(t, &mockGit{}, repo)
			srv.assist.retry, srv.assist.stopWait = time.Millisecond, aMoment
			if tt.held {
				release, err := srv.locks.Acquire(t.Context(), repo)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			if tt.closed {
				srv.locks.Close()
			}

			if srv.settleRebase(tt.ctx, rebaseassist.Job{Kept: &git.KeptRebase{RepoPath: repo}}) {
				t.Error("settleRebase() = true, want false")
			}
			requireContains(t, "log", log.String(), "left for the next start")
		})
	}
}

func TestRebaseAssistRoutes(t *testing.T) {
	repo := t.TempDir()
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	path := "/api/repos/" + git.PathToID(repo) + "/rebase-assist"
	tests := []struct {
		name   string
		method string
		path   string
		send   string
		status int
		body   string
	}{
		{name: "read without a job", method: http.MethodGet, path: path, status: http.StatusOK, body: "{}"},
		{name: "sync with a body that is no JSON", method: http.MethodPost, send: "{", path: "/api/repos/" + git.PathToID(repo) + "/sync", status: http.StatusBadRequest, body: errInvalidJSON},
		{name: "cancel without a job", method: http.MethodDelete, path: path, status: http.StatusNotFound, body: errNoRebaseAgent},
		{name: "read of an unknown repository", method: http.MethodGet, path: "/api/repos/nope/rebase-assist", status: http.StatusNotFound, body: errRepoNotFound},
		{name: "cancel of an unknown repository", method: http.MethodDelete, path: "/api/repos/nope/rebase-assist", status: http.StatusNotFound, body: errRepoNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(srv, tt.method, tt.path, tt.send)
			requireStatus(t, rr, tt.status)
			requireContains(t, "body", rr.Body.String(), tt.body)
		})
	}
}

func TestAssistedRebaseSetting(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: t.TempDir()}}})
	if srv.assistedRebaseOn() {
		t.Fatal("on by default")
	}

	rr := serveRecorder(srv, http.MethodPut, "/api/config", `{"assisted_rebase":true}`)

	requireStatus(t, rr, http.StatusOK)
	requireContains(t, "config", rr.Body.String(), `"assisted_rebase":true`)
	if !srv.assistedRebaseOn() {
		t.Error("off after it was turned on")
	}
	// An update without the key leaves it.
	requireStatus(t, serveRecorder(srv, http.MethodPut, "/api/config", `{"theme":"arcanum"}`), http.StatusOK)
	if !srv.assistedRebaseOn() {
		t.Error("off after another update")
	}
	srv.draining.Store(true)
	if srv.assistedRebaseOn() {
		t.Error("on while draining")
	}
}

func TestGivenUpStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "given-up.json")
	var logged []string
	store := &givenUpStore{path: path, logf: func(format string, _ ...any) { logged = append(logged, format) }}
	kept := &git.KeptRebase{RepoPath: "/repo", Branch: "feat/x", Back: "a", Onto: "b", RemoteSHA: "c"}
	other := *kept
	other.Branch = "feat/y"

	store.remove(kept)
	if store.holds(kept) || pathExists(path) {
		t.Fatal("an empty store holds a conflict, or wrote a file")
	}
	store.add(kept)
	store.add(&other)

	tests := []struct {
		name   string
		change func(k *git.KeptRebase)
		want   bool
	}{
		{name: "the same conflict", change: func(*git.KeptRebase) {}, want: true},
		{name: "another tip", change: func(k *git.KeptRebase) { k.Back = "z" }},
		{name: "another base", change: func(k *git.KeptRebase) { k.Onto = "z" }},
		{name: "another remote branch", change: func(k *git.KeptRebase) { k.RemoteSHA = "z" }},
		{name: "another repository", change: func(k *git.KeptRebase) { k.RepoPath = "/other" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changed := *kept
			tt.change(&changed)
			// A store that has read nothing yet, as after a restart.
			again := &givenUpStore{path: path, logf: store.logf}
			if got := again.holds(&changed); got != tt.want {
				t.Errorf("holds() = %v, want %v", got, tt.want)
			}
		})
	}

	store.remove(kept)
	if store.holds(kept) || !store.holds(&other) {
		t.Error("remove() did not forget just the one branch")
	}
	if len(logged) != 0 {
		t.Errorf("logged %q", logged)
	}
}

func TestGivenUpStoreThatCannotBeRead(t *testing.T) {
	kept := &git.KeptRebase{RepoPath: "/repo", Branch: assistTopic}
	tests := []struct {
		name  string
		setup func(t *testing.T, path string)
		logs  string
	}{
		{name: "not JSON", logs: "cannot be read", setup: func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "a directory", logs: "reading the conflicts", setup: func(t *testing.T, path string) {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "given-up.json")
			tt.setup(t, path)
			var logged strings.Builder
			store := &givenUpStore{path: path, logf: func(format string, _ ...any) { logged.WriteString(format + "\n") }}

			if store.holds(kept) {
				t.Error("holds() = true")
			}
			requireContains(t, "log", logged.String(), tt.logs)
			store.add(kept)
		})
	}
}
