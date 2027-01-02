package pueue

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"
)

// State is where a task is in its life.
type State string

const (
	StateQueued  State = "queued"
	StateStashed State = "stashed"
	StateLocked  State = "locked"
	StateRunning State = "running"
	StatePaused  State = "paused"
	// StateDone has ended, in the way that Task.Result says.
	StateDone State = "done"
	// StateUnknown is one that this build does not know. Do not take such a
	// task to have ended.
	StateUnknown State = "unknown"
)

// Active reports whether a task has started and not ended.
func (s State) Active() bool { return s == StateRunning || s == StatePaused }

// Result is how a task ended.
type Result string

const (
	ResultSuccess Result = "success"
	// ResultFailed exited with Task.ExitCode, which is not zero.
	ResultFailed        Result = "failed"
	ResultFailedToSpawn Result = "failed_to_spawn"
	// ResultKilled was ended by a signal, whoever sent it (pueue kill, the OOM
	// killer or anyone else), or was running when pueued ended. It does not by
	// itself mean that the user cancelled the task.
	ResultKilled           Result = "killed"
	ResultErrored          Result = "errored"
	ResultDependencyFailed Result = "dependency_failed"
	ResultUnknown          Result = "unknown"
)

// The names that pueue has for each state and result.
var (
	stateNames = map[string]State{
		"Queued":  StateQueued,
		"Stashed": StateStashed,
		"Locked":  StateLocked,
		"Running": StateRunning,
		"Paused":  StatePaused,
		"Done":    StateDone,
	}
	resultNames = map[string]Result{
		"Success":          ResultSuccess,
		"Failed":           ResultFailed,
		"FailedToSpawn":    ResultFailedToSpawn,
		"Killed":           ResultKilled,
		"Errored":          ResultErrored,
		"DependencyFailed": ResultDependencyFailed,
	}
)

const groupRunning = "Running"

// Task is what pueue says about the task of a job, less its environment.
type Task struct {
	// ID is pueue's number, which another task may get once this one has been
	// removed. Zero is a valid one.
	ID int
	// JobID is the job that the task belongs to.
	JobID string
	Group Group
	State State
	// Result is empty until the task is done.
	Result Result
	// ExitCode is that of a task with ResultSuccess or ResultFailed.
	ExitCode int
	// StartedAt and FinishedAt are zero for what has not happened.
	StartedAt  time.Time
	FinishedAt time.Time
}

// GroupStatus is what pueue says about a group.
type GroupStatus struct {
	// Paused groups start no task: see StartGroup.
	Paused bool
	// Parallel is how many of the group's tasks may run at once.
	Parallel int
}

// Status is everything the instance holds.
type Status struct {
	// Tasks are in the order of their ids.
	Tasks  []Task
	Groups map[Group]GroupStatus
}

// Task returns the task of a job, the newest if it has more than one.
func (s *Status) Task(jobID string) (Task, bool) {
	for _, task := range slices.Backward(s.Tasks) {
		if jobID != "" && task.JobID == jobID {
			return task, true
		}
	}
	return Task{}, false
}

// Status asks pueued for its tasks and groups. It fails if pueued does not run.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	out, err := c.pueue(ctx, "status", "--json")
	if err != nil {
		return nil, err
	}
	return parseStatus(out)
}

// errUnreadableStatus stands in for the errors of encoding/json and time, which
// can quote what they read: the status holds the environment of every task.
var errUnreadableStatus = errors.New("pueue printed a status that arc cannot read")

// The parts of the status JSON that are read. The rest, above all "envs", is
// left out here so that it goes no further.
type (
	rawStatus struct {
		Tasks  map[string]rawTask  `json:"tasks"`
		Groups map[string]rawGroup `json:"groups"`
	}
	rawTask struct {
		Label  string          `json:"label"`
		Group  string          `json:"group"`
		Status json.RawMessage `json:"status"`
	}
	rawGroup struct {
		Status   string `json:"status"`
		Parallel int    `json:"parallel_tasks"`
	}
	rawTimes struct {
		Start  time.Time       `json:"start"`
		End    time.Time       `json:"end"`
		Result json.RawMessage `json:"result"`
	}
)

func parseStatus(data []byte) (*Status, error) {
	var raw rawStatus
	// Without either part this is not the status: an empty one would say that
	// every job has vanished.
	if err := json.Unmarshal(data, &raw); err != nil || raw.Tasks == nil || raw.Groups == nil {
		return nil, errUnreadableStatus
	}
	status := &Status{
		Tasks:  make([]Task, 0, len(raw.Tasks)),
		Groups: make(map[Group]GroupStatus, len(raw.Groups)),
	}
	for key, rawTask := range raw.Tasks {
		task, err := parseTask(key, rawTask)
		if err != nil {
			return nil, err
		}
		status.Tasks = append(status.Tasks, task)
	}
	slices.SortFunc(status.Tasks, func(a, b Task) int { return cmp.Compare(a.ID, b.ID) })
	for name, group := range raw.Groups {
		status.Groups[Group(name)] = GroupStatus{Paused: group.Status != groupRunning, Parallel: group.Parallel}
	}
	return status, nil
}

func parseTask(key string, raw rawTask) (Task, error) {
	id, err := strconv.Atoi(key)
	if err != nil {
		return Task{}, errUnreadableStatus
	}
	name, body, err := variant(raw.Status)
	if err != nil {
		return Task{}, err
	}
	task := Task{ID: id, JobID: raw.Label, Group: Group(raw.Group)}
	task.State = cmp.Or(stateNames[name], StateUnknown)
	if task.State == StateUnknown || len(body) == 0 {
		return task, nil
	}
	var times rawTimes
	if err := json.Unmarshal(body, &times); err != nil {
		return Task{}, errUnreadableStatus
	}
	task.StartedAt, task.FinishedAt = times.Start, times.End
	if task.State == StateDone {
		task.Result, task.ExitCode, err = parseResult(times.Result)
	}
	return task, err
}

func parseResult(raw json.RawMessage) (Result, int, error) {
	name, body, err := variant(raw)
	if err != nil {
		return "", 0, err
	}
	result := cmp.Or(resultNames[name], ResultUnknown)
	if result != ResultFailed {
		return result, 0, nil
	}
	var code int
	if err := json.Unmarshal(body, &code); err != nil {
		return "", 0, errUnreadableStatus
	}
	return result, code, nil
}

// variant reads one of a set of alternatives as pueue writes it: "Name", or
// {"Name": body} for one that holds something.
func variant(raw json.RawMessage) (name string, body json.RawMessage, err error) {
	if json.Unmarshal(raw, &name) == nil && name != "" {
		return name, nil, nil
	}
	var tagged map[string]json.RawMessage
	if err := json.Unmarshal(raw, &tagged); err != nil || len(tagged) > 1 {
		return "", nil, errUnreadableStatus
	}
	for name, body = range tagged {
		return name, body, nil
	}
	return "", nil, errUnreadableStatus
}
