package rebaseassist

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// TestResolver_Recover stops a job with a Settle that cannot try, as happens
// when the daemon stops, and has the next Resolver roll it back.
func TestResolver_Recover(t *testing.T) {
	tests := []struct {
		name   string
		script string
	}{
		{name: "cut off with the rebase stopped", script: hangScript},
		{name: "cut off after the agent ended", script: ": > \"$AGENT_DIR/started\"\n" + resolveScript},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := agentStandIn(t, tt.script)
			kept, before := keptRebase(t)
			jobs := t.TempDir()
			id := git.PathToID(kept.RepoPath)

			unsettled := newRecorder(false)
			old := newResolver(t, Options{Dir: jobs, Settle: unsettled.settle})
			if err := old.Start(kept); err != nil {
				t.Fatalf("Start() = %v", err)
			}
			waitFor(t, "the agent", func() bool { return exists(filepath.Join(dir, "started")) })
			if tt.script != hangScript {
				wait(t, unsettled.calls)
			}
			wait(t, old.Stop())
			if !exists(filepath.Join(jobs, id+fileExt)) {
				t.Fatal("the job is not saved")
			}

			calls := make(chan settlement, 2)
			r := newResolver(t, Options{Dir: jobs, Settle: gitSettle(calls)})
			job, ok := r.Job(id)
			if !ok || job.Status != StatusStopped || job.Error != errCutOff.Error() || job.Branch != topicBranch {
				t.Errorf("Job() = %+v, %v, want a job cut off", job, ok)
			}
			if err := r.Start(kept); !errors.Is(err, ErrBusy) {
				t.Errorf("Start() = %v, want ErrBusy", err)
			}
			if r.Cancel(id) {
				t.Error("Cancel() of a job cut off = true")
			}

			r.Recover()
			r.Recover()
			done := wait(t, calls)

			// A rebase onto the default branch that is rolled back reads as a
			// conflict that the sync aborted itself.
			if done.err != nil || done.result.Status != git.SyncStatusFailed {
				t.Fatalf("RollBack() = %+v, %v, want failed", done.result, done.err)
			}
			assertRolledBack(t, kept.RepoPath, before)
			wait(t, r.Stop())
			assertNoSavedJob(t, jobs, id)
			if len(calls) != 0 {
				t.Error("Settle was called twice")
			}
		})
	}
}

func TestResolver_SettleThatPanics(t *testing.T) {
	agentStandIn(t, "exit 0\n")
	kept, _ := keptRebase(t)
	jobs := t.TempDir()
	called := make(chan struct{})
	r := newResolver(t, Options{Dir: jobs, Settle: func(context.Context, Job) bool {
		close(called)
		panic("boom")
	}})

	if err := r.Start(kept); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	wait(t, called)
	wait(t, r.Stop())

	if !exists(filepath.Join(jobs, git.PathToID(kept.RepoPath)+fileExt)) {
		t.Error("the job is not saved")
	}
}

func TestResolver_AgentProviderThatPanics(t *testing.T) {
	kept, _ := keptRebase(t)
	rec := newRecorder(true)
	r := newResolver(t, Options{Agent: func() Agent { panic("boom") }, Settle: rec.settle})

	if err := r.Start(kept); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	if job := wait(t, rec.calls); job.Status != StatusFailed || !strings.Contains(job.Error, "boom") {
		t.Errorf("job = %s %q, want failed", job.Status, job.Error)
	}
}

func TestResolver_StartRefused(t *testing.T) {
	kept := &git.KeptRebase{RepoPath: filepath.Join(t.TempDir(), "repo"), Branch: topicBranch}
	id := git.PathToID(kept.RepoPath)
	blocked := filepath.Join(t.TempDir(), "file")
	writeFile(t, blocked, "", 0o644)

	stopped := newResolver(t, Options{Settle: newRecorder(true).settle})
	wait(t, stopped.Stop())
	closed := newResolver(t, Options{Settle: newRecorder(true).settle})
	wait(t, closed.work.Close())

	tests := []struct {
		name     string
		resolver *Resolver
		want     error
	}{
		{name: "stopped", resolver: stopped, want: ErrStopped},
		{name: "closed", resolver: closed, want: ErrStopped},
		{name: "cannot be saved", resolver: newResolver(t, Options{Dir: blocked, Settle: newRecorder(true).settle})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.resolver.Start(kept)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Errorf("Start() = %v, want %v", err, tt.want)
			}
			if _, ok := tt.resolver.Job(id); ok {
				t.Error("a job was registered")
			}
			if exists(filepath.Join(tt.resolver.store.dir, id+fileExt)) {
				t.Error("the job was left saved")
			}
		})
	}
}

func TestNew_SavedJobs(t *testing.T) {
	saved := func(id string, kept *git.KeptRebase) string {
		data, err := json.Marshal(savedJob{RepoID: id, Kept: kept})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	kept := &git.KeptRebase{RepoPath: "/repo", Branch: topicBranch, Files: []string{conflicted}}
	tests := []struct {
		name    string
		content string
		loaded  bool
	}{
		{name: "a job", content: saved("id", kept), loaded: true},
		{name: "not JSON", content: "{"},
		{name: "no rebase", content: saved("id", nil)},
		{name: "no repository", content: saved("id", &git.KeptRebase{})},
		{name: "of another repository", content: saved("other", kept)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "id"+fileExt), tt.content, 0o600)
			writeFile(t, filepath.Join(dir, "id.json.1.tmp"), "x", 0o600)

			r := newResolver(t, Options{Dir: dir, Settle: newRecorder(true).settle})

			if _, ok := r.Job("id"); ok != tt.loaded {
				t.Errorf("loaded = %v, want %v", ok, tt.loaded)
			}
			aside, err := filepath.Glob(filepath.Join(dir, "*.corrupt-*"))
			if err != nil {
				t.Fatal(err)
			}
			if (len(aside) == 1) == tt.loaded {
				t.Errorf("set aside = %v, loaded = %v", aside, tt.loaded)
			}
		})
	}
}

func TestStore_Errors(t *testing.T) {
	var logged []string
	logf := func(format string, _ ...any) { logged = append(logged, format) }
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, "", 0o644)
	unreadable := t.TempDir()
	if err := os.Symlink(filepath.Join(unreadable, "gone"), filepath.Join(unreadable, "id"+fileExt)); err != nil {
		t.Skip("cannot make a symlink:", err)
	}

	tests := []struct {
		name string
		do   func()
	}{
		{name: "a directory that is a file", do: func() { store{dir: file, logf: logf}.load() }},
		{name: "a job that cannot be read", do: func() { store{dir: unreadable, logf: logf}.load() }},
		{name: "a delete with a bad ID", do: func() { store{dir: unreadable, logf: logf}.delete("..") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logged = nil
			tt.do()
			if len(logged) != 1 {
				t.Errorf("logged = %q, want one line", logged)
			}
		})
	}
	if err := (store{dir: t.TempDir(), logf: logf}).save(savedJob{RepoID: ".."}); err == nil {
		t.Error("save() with a bad ID = nil")
	}
}

func TestNew_DefaultDirectory(t *testing.T) {
	r := New(Options{})
	defer func() { wait(t, r.Stop()) }()
	if filepath.Base(r.store.dir) != dirName {
		t.Errorf("dir = %q", r.store.dir)
	}
	r.logf("no logger")
}
