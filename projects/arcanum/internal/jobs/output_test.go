package jobs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/jobs/pueue"
)

// outputJob makes a job that has a task, in state, which printed printed.
func outputJob(t *testing.T, m *Manager, queue *fakeQueue, state State, printed string) (id, log string) {
	t.Helper()
	id = started(t, m, queue, StateRunning)
	setState(t, m.store, id, state)
	log = filepath.Join(t.TempDir(), "log")
	appendTo(t, log, printed)
	queue.logs[id] = log
	return id, log
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func openOutput(t *testing.T, m *Manager, id string, from int64) *Output {
	t.Helper()
	output, err := m.Output(t.Context(), id, from)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(output.Close)
	return output
}

// wantRead has the next Read return lines, and the end of the job if it is one.
func wantRead(t *testing.T, output *Output, ended State, lines ...OutputLine) {
	t.Helper()
	got, job, err := output.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, lines) {
		t.Errorf("lines = %+v, want %+v", got, lines)
	}
	var state State
	if job != nil {
		state = job.State
	}
	if state != ended {
		t.Errorf("ended = %q, want %q", state, ended)
	}
}

func TestOutputFollowsAJob(t *testing.T) {
	m, queue := newManager(t)
	id, log := outputJob(t, m, queue, StateRunning, "one\r\ntwo\nthr")
	output := openOutput(t, m, id, 0)
	wantRead(t, output, "", OutputLine{"one", 5}, OutputLine{"two", 9})
	// A line that has no end yet is held back.
	wantRead(t, output, "")
	appendTo(t, log, "ee\nlast")
	wantRead(t, output, "", OutputLine{"three", 15})
	setState(t, m.store, id, StateDone)
	wantRead(t, output, StateDone, OutputLine{"last", 19})
}

func TestOutputResumes(t *testing.T) {
	m, queue := newManager(t)
	id, _ := outputJob(t, m, queue, StateDone, "one\ntwo\n")
	for name, tt := range map[string]struct {
		from  int64
		lines []OutputLine
	}{
		"from the start":       {0, []OutputLine{{"one", 4}, {"two", 8}}},
		"after a line":         {4, []OutputLine{{"two", 8}}},
		"at the end":           {8, nil},
		"in the middle of one": {6, []OutputLine{{"o", 8}}},
	} {
		t.Run(name, func(t *testing.T) {
			output := openOutput(t, m, id, tt.from)
			if len(tt.lines) > 0 {
				wantRead(t, output, "", tt.lines...)
			}
			wantRead(t, output, StateDone)
		})
	}
}

// A job that waits has no output, and one that starts later has.
func TestOutputOfAJobThatWaits(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	output := openOutput(t, m, id, 0)
	wantRead(t, output, "")
	queue.wantCalls(t) // pueue is not asked for a log that cannot be there
	setState(t, m.store, id, StateRunning)
	wantRead(t, output, "") // it has written no file yet
	log := filepath.Join(t.TempDir(), "log")
	appendTo(t, log, "here\n")
	queue.logs[id] = log
	wantRead(t, output, "", OutputLine{"here", 5})
}

func TestOutputOfAJobWithoutATask(t *testing.T) {
	m, _ := newManager(t)
	rec := mustCreate(t, m.store, Record{Job: Job{Kind: KindCommand, State: StateCancelled}})
	wantRead(t, openOutput(t, m, rec.ID, 0), StateCancelled)
}

// pueued does not run after a reboot, with nothing unfinished to start it.
func TestOutputStartsTheQueue(t *testing.T) {
	m, queue := newManager(t)
	id, _ := outputJob(t, m, queue, StateDone, "kept\n")
	queue.down = true
	wantRead(t, openOutput(t, m, id, 0), "", OutputLine{"kept", 5})
	queue.wantCalls(t, "log", "ensure", "log")
}

func TestOutputRefuses(t *testing.T) {
	m, queue := newManager(t)
	id, _ := outputJob(t, m, queue, StateDone, "kept\n")
	for name, tt := range map[string]struct {
		id   string
		from int64
		want error
	}{
		"no such job":      {"none", 0, ErrNotFound},
		"past the end":     {id, 6, pueue.ErrBadOffset},
		"a waiting task's": {id, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			output, err := m.Output(t.Context(), tt.id, tt.from)
			if !errors.Is(err, tt.want) || (err != nil) != (output == nil) {
				t.Errorf("Output() = %v, %v; want %v", output, err, tt.want)
			}
			if output != nil {
				output.Close()
			}
		})
	}
	queue.down, queue.broken = true, true
	if _, err := m.Output(t.Context(), id, 0); !errors.Is(err, errQueue) {
		t.Errorf("Output() = %v without pueue", err)
	}
}

// What makes the output unreadable while it is followed ends the reading.
func TestOutputThatFails(t *testing.T) {
	m, queue := newManager(t)
	id := started(t, m, queue, StateQueued)
	output := openOutput(t, m, id, 0)
	setState(t, m.store, id, StateRunning)
	queue.fail["log"] = pueue.ErrBadOffset
	if _, _, err := output.Read(t.Context()); !errors.Is(err, pueue.ErrBadOffset) {
		t.Errorf("Read() = %v", err)
	}
	if err := m.store.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := output.Read(t.Context()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Read() of a job that was deleted = %v", err)
	}
}

func TestOutputCutsLongLines(t *testing.T) {
	// The character that would go past the limit goes into the next piece.
	long := strings.Repeat("a", maxOutputLine-1) + "é" + strings.Repeat("b", 2*outputChunk)
	for name, tt := range map[string]struct {
		printed string
		pieces  []int
	}{
		"a line of the longest": {strings.Repeat("a", maxOutputLine) + "\n", []int{maxOutputLine}},
		"a longer one":          {long + "\n", []int{maxOutputLine - 1, maxOutputLine, 2}},
		"one without an end":    {long, []int{maxOutputLine - 1, maxOutputLine, 2}},
		"not UTF-8": {
			strings.Repeat("\x80", maxOutputLine+1), []int{maxOutputLine, 1},
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, queue := newManager(t)
			id, _ := outputJob(t, m, queue, StateDone, tt.printed)
			output := openOutput(t, m, id, 0)
			var lengths []int
			var last OutputLine
			for ended := false; !ended; {
				lines, job, err := output.Read(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range lines {
					lengths, last = append(lengths, len(line.Line)), line
				}
				ended = job != nil
			}
			if !slices.Equal(lengths, tt.pieces) {
				t.Errorf("pieces = %v, want %v", lengths, tt.pieces)
			}
			if last.Offset != int64(len(tt.printed)) {
				t.Errorf("offset = %d, want %d", last.Offset, len(tt.printed))
			}
		})
	}
}
