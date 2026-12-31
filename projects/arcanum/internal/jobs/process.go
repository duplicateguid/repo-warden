package jobs

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// stopGrace is how long the runner of a job that is cancelled has to stop
	// what it started, record that and exit, before it is killed.
	stopGrace = 10 * time.Second
	// stopDelay is how long each step of stopping a program may take: until
	// SIGTERM has ended it, then its group, and then until SIGKILL has. All
	// three have to fit in stopGrace.
	stopDelay = 3 * time.Second
	stopPoll  = 20 * time.Millisecond
	// signalLag is how long the runner waits to be signalled itself, after a
	// signal has ended a program of the job. It is not added to the steps above:
	// those begin when the runner is told to stop, which ends this wait.
	signalLag = time.Second
	// signalExitBase and the number of a signal are what a shell exits with for
	// a program that the signal ended.
	signalExitBase = 128

	procDir = "/proc"
	// jobIDVar is in the environment of what a job runs. It tells a process of
	// the job from one that has its number by chance.
	jobIDVar = "ARCANUM_JOB_ID"
)

// Process is one process, told from a later one with the same number.
type Process struct {
	PID int `json:"pid"`
	// Started is when it started, in the form of this machine and boot. It is
	// empty where that cannot be found out, as without /proc. Such a process
	// is never signalled.
	Started string `json:"started,omitempty"`
}

// processTable looks processes up in dir, which is /proc but for tests.
type processTable struct{ dir string }

// procStat is the part of /proc/<pid>/stat that is used.
type procStat struct {
	group   int
	started string
	// ended is a process that is only waiting for its parent.
	ended bool
}

// The fields of /proc/<pid>/stat, counted from the state, which follows the name
// of the program.
const (
	statState   = 0
	statGroup   = 2
	statStarted = 19
)

func (t processTable) stat(pid int) (procStat, bool) {
	data, err := os.ReadFile(t.path(pid, "stat"))
	if err != nil {
		return procStat{}, false
	}
	// The name is in brackets, and can hold brackets and spaces itself.
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(fields) <= statStarted {
		return procStat{}, false
	}
	group, err := strconv.Atoi(fields[statGroup])
	if err != nil {
		return procStat{}, false
	}
	return procStat{
		group:   group,
		started: fields[statStarted],
		ended:   fields[statState] == "Z" || fields[statState] == "X",
	}, true
}

func (t processTable) path(pid int, name string) string {
	return filepath.Join(t.dir, strconv.Itoa(pid), name)
}

// identify returns the Process that has the number pid now.
func (t processTable) identify(pid int) Process {
	stat, ok := t.stat(pid)
	if !ok {
		return Process{PID: pid}
	}
	return Process{PID: pid, Started: t.started(stat)}
}

// started tells when a process started, counted from a boot that it names. It is
// empty if the boot is not known.
func (t processTable) started(stat procStat) string {
	boot, err := os.ReadFile(filepath.Join(t.dir, "sys", "kernel", "random", "boot_id"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(boot)) + "/" + stat.started
}

// running reports whether p is known to run still.
func (t processTable) running(p Process) bool {
	stat, ok := t.stat(p.PID)
	return ok && !stat.ended && p.Started != "" && t.started(stat) == p.Started
}

// gone reports whether p is known to run no more. Nothing is known of one whose
// start was not recorded.
func (t processTable) gone(p Process) bool { return p.Started != "" && !t.running(p) }

// members returns the processes that run in a group.
func (t processTable) members(group int) []int {
	entries, err := os.ReadDir(t.dir)
	if err != nil {
		return nil
	}
	var pids []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if stat, ok := t.stat(pid); ok && stat.group == group && !stat.ended {
			pids = append(pids, pid)
		}
	}
	return pids
}

// survivors returns the processes left in the group that leader led for a job.
// There are none if the group is, or may be, another one with that number.
func (t processTable) survivors(leader Process, jobID string) []int {
	// Killing group 0 or 1 would mean something else.
	if leader.PID <= 1 || leader.Started == "" {
		return nil
	}
	members := t.members(leader.PID)
	// A number is not given out again while a group has it. So if the leader is
	// there, it decides.
	if stat, ok := t.stat(leader.PID); ok {
		if t.started(stat) != leader.Started {
			return nil
		}
		return members
	}
	if !slices.ContainsFunc(members, func(pid int) bool { return t.belongsTo(pid, jobID) }) {
		return nil
	}
	return members
}

// belongsTo reports whether a process was started for a job.
func (t processTable) belongsTo(pid int, jobID string) bool {
	environ, err := os.ReadFile(t.path(pid, "environ"))
	if err != nil {
		return false
	}
	return slices.Contains(strings.Split(string(environ), "\x00"), jobIDVar+"="+jobID)
}

// killProcess kills p, if it still runs, and waits for its end.
func (t processTable) killProcess(ctx context.Context, p Process) error {
	// The handle is taken before the check, so that it cannot come to mean
	// another process after it.
	handle, err := os.FindProcess(p.PID)
	if err != nil {
		return nil //nolint:nilerr // it is not there
	}
	defer func() { _ = handle.Release() }()
	if !t.running(p) {
		return nil
	}
	_ = handle.Kill() // an error means that it has just ended, or shows below
	return t.await(ctx, p.PID, func() bool { return !t.running(p) })
}

// stopGroup stops what is left of the group that leader led for a job: it is
// asked first, and killed if that does not help.
func (t processTable) stopGroup(ctx context.Context, leader Process, jobID string) error {
	gone := func() bool { return len(t.survivors(leader, jobID)) == 0 }
	var err error
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		if gone() {
			return nil
		}
		_ = signalGroup(leader.PID, signal) // as in killProcess
		if err = t.await(ctx, leader.PID, gone); err == nil || ctx.Err() != nil {
			return err
		}
	}
	return err
}

// await waits up to stopDelay for gone.
func (t processTable) await(ctx context.Context, pid int, gone func() bool) error {
	deadline := time.NewTimer(stopDelay)
	defer deadline.Stop()
	for !gone() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("process %d did not end", pid)
		case <-time.After(stopPoll):
		}
	}
	return nil
}
