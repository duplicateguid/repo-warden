package pueue

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	startedAt  = "2026-12-31T10:00:00.123456789+01:00"
	finishedAt = "2026-12-31T10:05:00+01:00"
)

// taskJSON is a task as pueue 4 prints it, with a variable that must go no
// further and a field that no version has.
func taskJSON(id int, label, status string) string {
	return fmt.Sprintf(`"%d":{"id":%d,"created_at":"%s","original_command":"arc job run x",
		"command":"arc job run x","path":"/","envs":{"GH_TOKEN":"%s"},"group":"arcanum","dependencies":[],
		"priority":0,"label":%s,"status":%s,"new_in_4_0_9":{"a":[1]}}`, id, id, startedAt, secretValue, label, status)
}

func statusJSON(tasks ...string) string {
	return `{"tasks":{` + strings.Join(tasks, ",") + `},"groups":{
		"arcanum":{"status":"Running","parallel_tasks":4,"new":true},
		"arcanum-agents":{"status":"Paused","parallel_tasks":2}},"new":1}`
}

func done(result string) string {
	return fmt.Sprintf(`{"Done":{"enqueued_at":"%s","start":"%s","end":"%s","result":%s}}`, startedAt, startedAt, finishedAt, result)
}

func TestParseStatusOfEachTask(t *testing.T) {
	start, err := time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		t.Fatal(err)
	}
	end, err := time.Parse(time.RFC3339Nano, finishedAt)
	if err != nil {
		t.Fatal(err)
	}
	active := `{"enqueued_at":"` + startedAt + `","start":"` + startedAt + `"}`
	ended := func(result Result, code int) Task {
		return Task{State: StateDone, Result: result, ExitCode: code, StartedAt: start, FinishedAt: end}
	}
	tests := map[string]struct {
		status string
		want   Task
	}{
		"queued":            {`{"Queued":{"enqueued_at":"` + startedAt + `"}}`, Task{State: StateQueued}},
		"stashed":           {`{"Stashed":{"enqueue_at":null}}`, Task{State: StateStashed}},
		"locked":            {`{"Locked":{"previous_status":{"Queued":{}}}}`, Task{State: StateLocked}},
		"running":           {`{"Running":` + active + `}`, Task{State: StateRunning, StartedAt: start}},
		"paused":            {`{"Paused":` + active + `}`, Task{State: StatePaused, StartedAt: start}},
		"without a body":    {`"Queued"`, Task{State: StateQueued}},
		"a new state":       {`{"Dreaming":{"start":7}}`, Task{State: StateUnknown}},
		"success":           {done(`"Success"`), ended(ResultSuccess, 0)},
		"failed":            {done(`{"Failed":3}`), ended(ResultFailed, 3)},
		"failed to spawn":   {done(`{"FailedToSpawn":"no sh"}`), ended(ResultFailedToSpawn, 0)},
		"killed":            {done(`"Killed"`), ended(ResultKilled, 0)},
		"errored":           {done(`"Errored"`), ended(ResultErrored, 0)},
		"dependency failed": {done(`"DependencyFailed"`), ended(ResultDependencyFailed, 0)},
		"a new result":      {done(`{"Vanished":{}}`), ended(ResultUnknown, 0)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			status, err := parseStatus([]byte(statusJSON(taskJSON(5, `"job"`, tt.status))))
			if err != nil {
				t.Fatal(err)
			}
			want := tt.want
			want.ID, want.JobID, want.Group = 5, "job", GroupCommands
			got := status.Tasks[0]
			if !got.StartedAt.Equal(want.StartedAt) || !got.FinishedAt.Equal(want.FinishedAt) {
				t.Errorf("times = %v, %v; want %v, %v", got.StartedAt, got.FinishedAt, want.StartedAt, want.FinishedAt)
			}
			got.StartedAt, got.FinishedAt = want.StartedAt, want.FinishedAt
			if got != want {
				t.Errorf("task = %+v, want %+v", got, want)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	queued := `{"Queued":{}}`
	c, _ := newRunning(t, statusJSON(taskJSON(10, `"b"`, queued), taskJSON(2, `"b"`, queued), taskJSON(0, `null`, queued)))
	status, err := c.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Tasks) != 3 || status.Tasks[0].ID != 0 || status.Tasks[1].ID != 2 || status.Tasks[2].ID != 10 {
		t.Errorf("tasks = %+v, want them by number", status.Tasks)
	}
	if got := status.Groups[GroupCommands]; got != (GroupStatus{Parallel: 4}) {
		t.Errorf("commands = %+v", got)
	}
	if got := status.Groups[GroupAgents]; got != (GroupStatus{Paused: true, Parallel: 2}) {
		t.Errorf("agents = %+v", got)
	}
	if task, ok := status.Task("b"); !ok || task.ID != 10 {
		t.Errorf("Task(b) = %+v, %v; want the newest", task, ok)
	}
	for _, id := range []string{"", "2", "missing"} {
		if task, ok := status.Task(id); ok {
			t.Errorf("Task(%q) = %+v", id, task)
		}
	}
	if printed := fmt.Sprintf("%+v", status); strings.Contains(printed, secretValue) {
		t.Errorf("the environment of a task is in %s", printed)
	}
}

func TestParseStatusRefuses(t *testing.T) {
	tests := map[string]string{
		"no JSON":            secretValue,
		"nothing":            `{}`,
		"no groups":          `{"tasks":{}}`,
		"no tasks":           `{"groups":{}}`,
		"another shape":      `{"tasks":["` + secretValue + `"],"groups":{}}`,
		"a number in words":  `{"tasks":{"` + secretValue + `":{"status":"Queued"}},"groups":{}}`,
		"no status":          `{"tasks":{"1":{}},"groups":{}}`,
		"an empty status":    statusJSON(taskJSON(1, `"a"`, `{}`)),
		"two states":         statusJSON(taskJSON(1, `"a"`, `{"Queued":{},"Running":{}}`)),
		"a time in words":    statusJSON(taskJSON(1, `"a"`, `{"Running":{"start":"`+secretValue+`"}}`)),
		"no result":          statusJSON(taskJSON(1, `"a"`, `{"Done":{}}`)),
		"an exit in words":   statusJSON(taskJSON(1, `"a"`, done(`{"Failed":"`+secretValue+`"}`))),
		"a failure, no code": statusJSON(taskJSON(1, `"a"`, done(`"Failed"`))),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := parseStatus([]byte(data))
			if !errors.Is(err, errUnreadableStatus) {
				t.Fatalf("parseStatus() = %v", err)
			}
			if strings.Contains(err.Error(), secretValue) {
				t.Errorf("the error quotes the status: %v", err)
			}
		})
	}
}
