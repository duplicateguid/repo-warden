package jobs

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/jobs/pueue"
)

var errQueue = errors.New("pueued does not answer")

// fakeQueue is a pueue that keeps its tasks in memory and starts none by itself.
type fakeQueue struct {
	mu     sync.Mutex
	calls  []string
	tasks  []pueue.Task
	paused bool
	nextID int
	// down has everything fail until Ensure, and broken that as well.
	down, broken bool
	// fail has the call of that name fail, after it did what it does.
	fail map[string]error
	// before is called at the start of a call of that name, without the lock.
	before map[string]func(id string)
	// logs are the files with the output of jobs.
	logs map[string]string
	// installed is what Installed fails with.
	installed error
}

func newFakeQueue() *fakeQueue {
	return &fakeQueue{fail: map[string]error{}, before: map[string]func(string){}, logs: map[string]string{}}
}

// call records a call, and returns with the lock held if it may go on.
func (q *fakeQueue) call(name, id string) error {
	if hook := q.before[name]; hook != nil {
		hook(id)
	}
	q.mu.Lock()
	if name != "status" {
		q.calls = append(q.calls, name)
	}
	if q.down && name != "ensure" {
		q.mu.Unlock()
		return errQueue
	}
	return nil
}

func (q *fakeQueue) Ensure(context.Context) error {
	if err := q.call("ensure", ""); err != nil {
		return err
	}
	defer q.mu.Unlock()
	if q.broken {
		return errQueue
	}
	q.down = false
	return nil
}

// groupLimits are how many tasks of each group run at once.
var groupLimits = map[pueue.Group]int{pueue.GroupCommands: MaxCommands, pueue.GroupAgents: MaxAgents}

func (q *fakeQueue) EnsureGroup(_ context.Context, group pueue.Group, parallel int) error {
	if parallel != groupLimits[group] {
		return errors.New("wrong limit")
	}
	if err := q.call("group", ""); err != nil {
		return err
	}
	defer q.mu.Unlock()
	return q.fail["group"]
}

func (q *fakeQueue) StartGroup(_ context.Context, group pueue.Group) error {
	if err := q.call("start "+string(group), ""); err != nil {
		return err
	}
	defer q.mu.Unlock()
	q.paused = false
	return q.fail["start"]
}

func (q *fakeQueue) Status(context.Context) (*pueue.Status, error) {
	if err := q.call("status", ""); err != nil {
		return nil, err
	}
	defer q.mu.Unlock()
	return &pueue.Status{
		Tasks: slices.Clone(q.tasks),
		Groups: map[pueue.Group]pueue.GroupStatus{
			pueue.GroupCommands: {Paused: q.paused, Parallel: MaxCommands},
			pueue.GroupAgents:   {Paused: q.paused, Parallel: MaxAgents},
		},
	}, nil
}

func (q *fakeQueue) Add(_ context.Context, group pueue.Group, id string) (int, error) {
	if err := q.call("add", id); err != nil {
		return 0, err
	}
	defer q.mu.Unlock()
	if err := q.fail["add"]; err != nil {
		return 0, err
	}
	task := pueue.Task{ID: q.nextID, JobID: id, Group: group, State: pueue.StateQueued}
	q.nextID++
	q.tasks = append(q.tasks, task)
	return task.ID, nil
}

func (q *fakeQueue) Terminate(_ context.Context, id string) error {
	return q.signal("terminate", id, pueue.StateRunning)
}

func (q *fakeQueue) Kill(_ context.Context, id string) error {
	return q.signal("kill", id, pueue.StateDone)
}

func (q *fakeQueue) signal(name, id string, becomes pueue.State) error {
	if err := q.call(name, id); err != nil {
		return err
	}
	defer q.mu.Unlock()
	i := q.index(id)
	if i < 0 {
		return pueue.ErrNoTask
	}
	if !q.tasks[i].State.Active() {
		return pueue.ErrNotRunning
	}
	q.tasks[i].State = becomes
	return q.fail[name]
}

func (q *fakeQueue) Remove(_ context.Context, id string) error {
	if err := q.call("remove", id); err != nil {
		return err
	}
	defer q.mu.Unlock()
	i := q.index(id)
	if i < 0 {
		return pueue.ErrNoTask
	}
	if q.tasks[i].State.Active() {
		return pueue.ErrRunning
	}
	q.tasks = slices.Delete(q.tasks, i, i+1)
	return nil
}

func (q *fakeQueue) OpenLog(_ context.Context, id string, offset int64) (io.ReadSeekCloser, error) {
	if err := q.call("log", id); err != nil {
		return nil, err
	}
	defer q.mu.Unlock()
	if err := q.fail["log"]; err != nil {
		return nil, err
	}
	if q.index(id) < 0 {
		return nil, pueue.ErrNoTask
	}
	file, err := os.Open(q.logs[id])
	if err != nil {
		return nil, pueue.ErrNoLog
	}
	info, err := file.Stat()
	if err == nil && offset <= info.Size() {
		if _, err = file.Seek(offset, io.SeekStart); err == nil {
			return file, nil
		}
	}
	_ = file.Close()
	return nil, pueue.ErrBadOffset
}

func (q *fakeQueue) Installed(context.Context) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if errors.Is(q.installed, pueue.ErrNotInstalled) {
		return "", q.installed
	}
	return "4.0.5", q.installed
}

func (q *fakeQueue) Running(context.Context) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.down
}

func (q *fakeQueue) index(id string) int {
	return slices.IndexFunc(q.tasks, func(task pueue.Task) bool { return task.JobID == id })
}

// set makes the task of a job be in state.
func (q *fakeQueue) set(id string, state pueue.State) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i := q.index(id); i >= 0 {
		q.tasks[i].State = state
		return
	}
	q.tasks = append(q.tasks, pueue.Task{ID: q.nextID, JobID: id, Group: pueue.GroupCommands, State: state})
	q.nextID++
}

func (q *fakeQueue) has(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.index(id) >= 0
}

func (q *fakeQueue) wantCalls(t *testing.T, want ...string) {
	t.Helper()
	q.mu.Lock()
	defer q.mu.Unlock()
	if !slices.Equal(q.calls, want) {
		t.Errorf("calls = %q, want %q", q.calls, want)
	}
}
