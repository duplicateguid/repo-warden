package rebaseassist

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

func TestResolver_AgentFinishesTheRebase(t *testing.T) {
	dir := agentStandIn(t, `echo "$GIT_EDITOR $GIT_CONFIG_COUNT $3" > "$AGENT_DIR/env"
echo to stderr >&2
`+resolveScript)
	// A profile with an editor of its own must not reach the rebase.
	writeFile(t, filepath.Join(dir, ".bash_profile"),
		"export PATH=\""+dir+":$PATH\"\nexport GIT_EDITOR=false\n", 0o644)
	kept, before := keptRebase(t)
	calls := make(chan settlement, 1)
	jobs := t.TempDir()
	r := newResolver(t, Options{Dir: jobs, Settle: gitSettle(calls)})
	id := git.PathToID(kept.RepoPath)

	if err := r.Start(kept); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	done := wait(t, calls)

	if done.err != nil || done.result.Status != git.SyncStatusSynced {
		t.Fatalf("Accept() = %+v, %v, want synced", done.result, done.err)
	}
	job := done.job
	if job.Status != StatusEnded || job.Error != "" || job.AgentCLI != agentcli.Claude || job.Model != agentcli.ClaudeDefaultModel {
		t.Errorf("job = %+v, want ended by the default agent", job)
	}
	if job.RepoID != id || job.Branch != topicBranch || !slices.Equal(job.Files, []string{conflicted}) {
		t.Errorf("job = %+v", job)
	}
	if !slices.Contains(job.Output, "resolved the conflict") || !slices.Contains(job.Output, "to stderr") {
		t.Errorf("Output = %q", job.Output)
	}
	if env := readFile(t, filepath.Join(dir, "env")); env != "true "+configCount(kept)+" --dangerously-skip-permissions\n" {
		t.Errorf("env = %q", env)
	}
	if prompt := readFile(t, filepath.Join(dir, "prompt")); prompt != buildPrompt(kept) {
		t.Errorf("prompt = %q", prompt)
	}
	if pushed := output(t, kept.RepoPath, "rev-parse", "origin/"+topicBranch); pushed == before {
		t.Error("the result was not pushed")
	}

	wait(t, r.Stop())
	assertNoSavedJob(t, jobs, id)
	if got, ok := r.Job(id); !ok || got.Status != StatusEnded {
		t.Errorf("Job() = %+v, %v, want the ended job", got, ok)
	}
}

func configCount(kept *git.KeptRebase) string {
	return strconv.Itoa(len(kept.Settings))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertNoSavedJob(t *testing.T, dir, id string) {
	t.Helper()
	if exists(filepath.Join(dir, id+fileExt)) {
		t.Error("the job is still saved")
	}
}

func TestResolver_Outcomes(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		timeout time.Duration
		// act is done once the agent has started.
		act    func(t *testing.T, r *Resolver, id string)
		status Status
		why    string
	}{
		{name: "the agent fails", script: "echo cannot; exit 3\n", status: StatusFailed, why: "exit status 3"},
		{
			name: "the agent takes too long", script: hangScript, timeout: 2 * time.Second,
			status: StatusFailed, why: "stopped after 2s",
		},
		{
			name: "cancelled", script: hangScript, status: StatusStopped, why: errCancelled.Error(),
			act: func(t *testing.T, r *Resolver, id string) {
				if job, _ := r.Job(id); job.Status != StatusResolving {
					t.Errorf("Status = %s, want resolving", job.Status)
				}
				if !r.Cancel(id) {
					t.Error("Cancel() = false, want true")
				}
			},
		},
		{
			name: "stopped with the daemon", script: hangScript, status: StatusStopped, why: errShutDown.Error(),
			act: func(_ *testing.T, r *Resolver, _ string) { r.Stop() },
		},
		{
			name: "a cancelled agent that exits well", status: StatusStopped, why: errCancelled.Error(),
			script: "trap 'exit 0' TERM\n: > \"$AGENT_DIR/started\"\nsleep 60 & wait\n",
			act:    func(_ *testing.T, r *Resolver, id string) { r.Cancel(id) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := agentStandIn(t, tt.script)
			kept, before := keptRebase(t)
			calls := make(chan settlement, 1)
			jobs := t.TempDir()
			r := newResolver(t, Options{Dir: jobs, Settle: gitSettle(calls)})
			if tt.timeout != 0 {
				r.timeout = tt.timeout
			}
			id := git.PathToID(kept.RepoPath)

			if err := r.Start(kept); err != nil {
				t.Fatalf("Start() = %v", err)
			}
			if tt.act != nil {
				waitFor(t, "the agent", func() bool { return exists(filepath.Join(dir, "started")) })
				tt.act(t, r, id)
			}
			done := wait(t, calls)

			if done.job.Status != tt.status || !strings.Contains(done.job.Error, tt.why) {
				t.Errorf("job = %s %q, want %s %q", done.job.Status, done.job.Error, tt.status, tt.why)
			}
			if done.err != nil {
				t.Fatalf("RollBack() = %v", done.err)
			}
			assertRolledBack(t, kept.RepoPath, before)
			wait(t, r.Stop())
			assertNoSavedJob(t, jobs, id)
			if r.Cancel(id) {
				t.Error("Cancel() of an ended job = true")
			}
		})
	}
}

// TestResolver_RebaseGoneWhileQueued has the user do something with the rebase
// before its job gets a turn: no agent may run then.
func TestResolver_RebaseGoneWhileQueued(t *testing.T) {
	const theirs = "resolved by the user\n"
	abort := func(t *testing.T, repo string) { gitfixture.Git(t, repo, verbRebase, "--abort") }
	tests := []struct {
		name string
		act  func(t *testing.T, repo string)
		// resolution is what the user made of a conflict of their own.
		resolution string
		status     Status
	}{
		{name: "aborted", act: abort, status: StatusEnded},
		{
			name: "aborted and merging", status: StatusFailed, resolution: theirs,
			act: func(t *testing.T, repo string) {
				abort(t, repo)
				gitConflicts(t, repo, "merge", mainBranch)
			},
		},
		{
			name: "aborted and rebasing onto something else", status: StatusFailed, resolution: theirs,
			act: func(t *testing.T, repo string) {
				abort(t, repo)
				gitfixture.Git(t, repo, verbSwitch, "--quiet", "--create", "other", mainBranch)
				commitFile(t, repo, "other\n")
				gitfixture.Git(t, repo, verbSwitch, "--quiet", topicBranch)
				gitConflicts(t, repo, verbRebase, "other")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := agentStandIn(t, resolveScript)
			kept, before := keptRebase(t)
			calls := make(chan settlement, 1)
			r := newResolver(t, Options{Settle: gitSettle(calls)})
			// Another agent has the turn.
			r.turn <- struct{}{}
			if err := r.Start(kept); err != nil {
				t.Fatalf("Start() = %v", err)
			}

			tt.act(t, kept.RepoPath)
			file := filepath.Join(kept.RepoPath, conflicted)
			if tt.resolution != "" {
				writeFile(t, file, tt.resolution, 0o644)
			}
			<-r.turn
			done := wait(t, calls)

			if done.job.Status != tt.status || done.job.AgentCLI != "" {
				t.Errorf("job = %s %q by %q, want %s by no agent", done.job.Status, done.job.Error, done.job.AgentCLI, tt.status)
			}
			if exists(filepath.Join(dir, "prompt")) {
				t.Error("an agent ran")
			}
			if tt.resolution != "" {
				if got := readFile(t, file); got != tt.resolution {
					t.Errorf("%s = %q, want the user's %q", conflicted, got, tt.resolution)
				}
				return
			}
			if done.err != nil {
				t.Fatalf("RollBack() = %v", done.err)
			}
			assertRolledBack(t, kept.RepoPath, before)
		})
	}
}

func TestResolver_OneAgentAtATime(t *testing.T) {
	// The lock directory makes a second agent fail while the first runs.
	dir := agentStandIn(t, `mkdir "$AGENT_DIR/running" || exit 9
echo x >> "$AGENT_DIR/runs"
while [ ! -f "$AGENT_DIR/release" ]; do sleep 0.02; done
rmdir "$AGENT_DIR/running"
`)
	first, _ := keptRebase(t)
	second, _ := keptRebase(t)
	third, _ := keptRebase(t)
	rec := newRecorder(true)
	jobs := t.TempDir()
	r := newResolver(t, Options{Dir: jobs, Settle: rec.settle})

	for _, kept := range []*git.KeptRebase{first, second, third} {
		if err := r.Start(kept); err != nil {
			t.Fatalf("Start() = %v", err)
		}
	}
	if err := r.Start(first); !errors.Is(err, ErrBusy) {
		t.Errorf("Start() of a repository with a job = %v, want ErrBusy", err)
	}
	waitFor(t, "an agent", func() bool { return exists(filepath.Join(dir, "runs")) })

	// One of the three runs; the others wait.
	var queued []string
	for _, kept := range []*git.KeptRebase{first, second, third} {
		if job, _ := r.Job(git.PathToID(kept.RepoPath)); job.Status == StatusQueued {
			queued = append(queued, job.RepoID)
		}
	}
	if len(queued) != 2 {
		t.Fatalf("queued = %v, want two jobs", queued)
	}
	if !r.Cancel(queued[0]) {
		t.Error("Cancel() of a queued job = false")
	}
	if job := wait(t, rec.calls); job.RepoID != queued[0] || job.Status != StatusStopped || job.AgentCLI != "" {
		t.Errorf("job = %+v, want the cancelled one, which ran no agent", job)
	}

	writeFile(t, filepath.Join(dir, "release"), "", 0o644)
	for range 2 {
		if job := wait(t, rec.calls); job.Status != StatusEnded {
			t.Errorf("job = %s %q, want ended", job.Status, job.Error)
		}
	}
	if runs := readFile(t, filepath.Join(dir, "runs")); runs != "x\nx\n" {
		t.Errorf("runs = %q, want two", runs)
	}

	// A settled job makes way for a new one.
	waitFor(t, "the first job to be settled", func() bool {
		return !exists(filepath.Join(jobs, git.PathToID(first.RepoPath)+fileExt))
	})
	if err := r.Start(first); err != nil {
		t.Errorf("Start() after the job was settled = %v", err)
	}
}

func TestResolver_Agent(t *testing.T) {
	tests := []struct {
		name  string
		agent func() Agent
		want  Agent
	}{
		{name: "none configured", want: Agent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel}},
		{
			name:  "a model",
			agent: func() Agent { return Agent{CLI: agentcli.Claude, Model: "opus"} },
			want:  Agent{CLI: agentcli.Claude, Model: "opus"},
		},
		{
			name:  "a model that is not safe",
			agent: func() Agent { return Agent{CLI: "nothing", Model: "a; rm -rf /"} },
			want:  Agent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newResolver(t, Options{Agent: tt.agent, Settle: newRecorder(true).settle})
			if got := r.resolveAgent(); got != tt.want {
				t.Errorf("resolveAgent() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEntry_OutputKeepsTheEnd(t *testing.T) {
	e := newEntry("id", &git.KeptRebase{}, StatusQueued, time.Now())
	for i := range maxOutputLines + 5 {
		e.appendOutput(strconv.Itoa(i))
	}
	job := e.snapshot()
	if len(job.Output) != maxOutputLines || job.Output[0] != "5" {
		t.Errorf("Output = %d lines from %q", len(job.Output), job.Output[0])
	}
	if job.Files == nil {
		t.Error("Files is nil, want an empty list")
	}
}

func TestStatus_Active(t *testing.T) {
	tests := map[Status]bool{
		StatusQueued: true, StatusResolving: true,
		StatusEnded: false, StatusFailed: false, StatusStopped: false, "": false,
	}
	for status, want := range tests {
		if got := status.active(); got != want {
			t.Errorf("%q.active() = %v, want %v", status, got, want)
		}
	}
}
