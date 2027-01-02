//go:build linux

package jobs

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/jobs/pueue"
)

// realProcesses are those of this machine. The tests signal only what they
// started themselves.
var realProcesses = processTable{procDir}

// group starts script as the leader of a process group, for a job, and returns
// it with the first line that it prints. What is left of the group is killed at
// the end of the test.
func group(t *testing.T, jobID, script string) (leader Process, printed string) {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(os.Environ(), jobIDVar+"="+jobID)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	leader = realProcesses.identify(cmd.Process.Pid)
	t.Cleanup(func() {
		for _, pid := range realProcesses.members(leader.PID) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	printed, err = bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
	return leader, strings.TrimSpace(printed)
}

// leaderless is a group whose leader has ended and left a process behind.
func leaderless(t *testing.T, jobID string) Process {
	t.Helper()
	leader, _ := group(t, jobID, `sleep 60 >/dev/null 2>&1 & echo started`)
	eventually(t, "the leader ends", func() bool { _, there := realProcesses.stat(leader.PID); return !there })
	return leader
}

func eventually(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !holds(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never happened: %s", what)
		}
	}
}

func TestIdentify(t *testing.T) {
	self := realProcesses.identify(os.Getpid())
	if !realProcesses.running(self) || self != realProcesses.identify(os.Getpid()) {
		t.Errorf("this process is %+v", self)
	}
	reused := self
	reused.Started += "1"
	if realProcesses.running(reused) {
		t.Error("another process with the number is taken for the first")
	}
	unknown := processTable{t.TempDir()}
	if p := unknown.identify(os.Getpid()); p.Started != "" || unknown.running(p) {
		t.Errorf("without /proc, this process is %+v", p)
	}
}

func TestStatOfOddFiles(t *testing.T) {
	const rest = " 1 7 7 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 555 0"
	tests := map[string]struct {
		content string
		want    procStat
		ok      bool
	}{
		"a name with brackets": {"5 (a) b (c) S" + rest, procStat{group: 7, started: "555"}, true},
		"a zombie":             {"5 (a) Z" + rest, procStat{group: 7, started: "555", ended: true}, true},
		"cut short":            {"5 (a) S 1 7", procStat{}, false},
		"no number":            {"5 (a) S 1 x 7 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 555 0", procStat{}, false},
		"empty":                {"", procStat{}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			table := processTable{t.TempDir()}
			if err := os.Mkdir(filepath.Join(table.dir, "5"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, table.path(5, "stat"), tt.content)
			if got, ok := table.stat(5); got != tt.want || ok != tt.ok {
				t.Errorf("stat() = %+v, %v", got, ok)
			}
			if p := table.identify(5); p.Started != "" {
				t.Errorf("identify() = %+v without the boot", p)
			}
		})
	}
}

func TestSurvivors(t *testing.T) {
	const job = "job1"
	leader, _ := group(t, job, "echo started; exec sleep 60")
	orphaned := leaderless(t, job)
	changed := func(p Process, change func(*Process)) Process { change(&p); return p }
	tests := map[string]struct {
		leader Process
		job    string
		want   int
	}{
		"with its leader":             {leader, job, 1},
		"the leader's number, reused": {changed(leader, func(p *Process) { p.Started = "boot/1" }), job, 0},
		"a leader of unknown start":   {changed(leader, func(p *Process) { p.Started = "" }), job, 0},
		"without its leader":          {orphaned, job, 1},
		"that of another job":         {orphaned, "job2", 0},
		"every process":               {Process{PID: 1, Started: realProcesses.identify(1).Started}, job, 0},
		"this group":                  {Process{PID: 0, Started: "boot/1"}, job, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := realProcesses.survivors(tt.leader, tt.job); len(got) != tt.want {
				t.Errorf("survivors() = %v, want %d", got, tt.want)
			}
		})
	}
	if got := (processTable{t.TempDir() + "/none"}).members(leader.PID); got != nil {
		t.Errorf("members() = %v without /proc", got)
	}
}

func TestStopGroup(t *testing.T) {
	for name, script := range map[string]string{
		"that ends when asked": "echo started; exec sleep 60",
		"that ignores it":      `trap "" TERM; echo started; while :; do sleep 0.1; done`,
	} {
		t.Run(name, func(t *testing.T) {
			leader, _ := group(t, "job", script)
			if err := realProcesses.stopGroup(t.Context(), leader, "job"); err != nil {
				t.Error(err)
			}
			if left := realProcesses.members(leader.PID); len(left) > 0 {
				t.Errorf("left: %v", left)
			}
		})
	}
}

func TestStoppingEndsWithTheContext(t *testing.T) {
	leader, _ := group(t, "job", `trap "" TERM; echo started; while :; do sleep 0.1; done`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := realProcesses.stopGroup(ctx, leader, "job"); err == nil {
		t.Error("stopGroup() succeeded")
	}
	if !realProcesses.running(leader) {
		t.Error("the group was killed without the time to stop")
	}
}

// vanished makes a job whose runner is a process that this test started, and
// which had started a group.
func vanished(t *testing.T, m *Manager, runner Process, groups func(id string) []Process) string {
	t.Helper()
	made := mustCreate(t, m.store, Record{Job: Job{Kind: KindCommand, State: StateRunning, TaskID: new(int)}, Runner: &runner})
	left := groups(made.ID)
	if _, err := m.store.Update(made.ID, func(rec *Record) error { rec.Groups = left; return nil }); err != nil {
		t.Fatal(err)
	}
	return made.ID
}

// pueued was killed: its task is said to have ended, but the runner goes on, and
// so does what it started.
func TestJ6_WhatIsLeftOfAVanishedJobIsStopped(t *testing.T) {
	m, queue := newManager(t)
	runner, _ := group(t, "", "echo started; exec sleep 60")
	stranger, _ := group(t, "", "echo started; exec sleep 60")
	var own []Process
	id := vanished(t, m, runner, func(id string) []Process {
		leader, _ := group(t, id, "echo started; exec sleep 60")
		reused := stranger
		reused.Started = "boot/1"
		own = []Process{leader, leaderless(t, id)}
		return append(own, reused)
	})
	queue.set(id, pueue.StateDone)

	if unfinished, err := m.reconcile(t.Context()); err != nil || unfinished {
		t.Errorf("reconcile() = %v, %v", unfinished, err)
	}
	wantState(t, m.store, id, StateInterrupted)
	for _, p := range append(own, runner) {
		if left := realProcesses.members(p.PID); len(left) > 0 {
			t.Errorf("group %d is left: %v", p.PID, left)
		}
	}
	if !realProcesses.running(stranger) {
		t.Error("a process that has the number of one of the job was stopped")
	}
}

// The daemon is stopped before it has stopped what is left: the job must not be
// said to have ended.
func TestReconcileThatIsStopped(t *testing.T) {
	m, queue := newManager(t)
	runner, _ := group(t, "", "echo started; exec sleep 60")
	id := vanished(t, m, runner, func(id string) []Process {
		leader, _ := group(t, id, `trap "" TERM; echo started; while :; do sleep 0.1; done`)
		return []Process{leader}
	})
	queue.set(id, pueue.StateDone)
	ctx, cancel := context.WithTimeout(t.Context(), stopDelay/2)
	defer cancel()
	if _, err := m.reconcile(ctx); err == nil {
		t.Error("reconcile() succeeded")
	}
	wantState(t, m.store, id, StateRunning)
}

func pidIn(t *testing.T, path string) int {
	t.Helper()
	pid := 0
	eventually(t, "the program starts", func() bool {
		data, _ := os.ReadFile(path)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return pid > 0
	})
	return pid
}

// The runner is asked to stop: what it started ends with it, also what ignores
// the request.
func TestRunIsCancelled(t *testing.T) {
	for name, trap := range map[string]string{"obeys": "", "ignores it": `trap "" TERM`} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			r := newRunner(t, repo)
			id := commandJob(t, r.store, repo, trap+"\nsleep 60 &\necho $$ >pid\nwhile :; do sleep 0.1; done")
			ctx, cancel := context.WithCancel(t.Context())
			ended := make(chan error, 1)
			go func() { ended <- r.Run(ctx, id) }()
			pid := pidIn(t, filepath.Join(repo, "pid"))
			stat, _ := realProcesses.stat(pid)

			begin := time.Now()
			askToCancel(t, r.store, id)
			cancel()
			if err := <-ended; err == nil {
				t.Error("Run() succeeded")
			}
			if took := time.Since(begin); took >= stopGrace {
				t.Errorf("took %s, which is more than the %s it has", took, stopGrace)
			}
			rec := wantState(t, r.store, id, StateCancelled)
			if len(rec.Groups) != 1 || rec.Groups[0].PID != stat.group {
				t.Errorf("groups = %+v, want that of %d", rec.Groups, stat.group)
			}
			if left := realProcesses.members(stat.group); len(left) > 0 {
				t.Errorf("left: %v", left)
			}
			if want := []string{"running", "cancelled"}; !slices.Equal(r.told, want) {
				t.Errorf("told %q, want %q", r.told, want)
			}
		})
	}
}
