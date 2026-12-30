package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/git"
)

func texts(lines []taggedLine) []string {
	got := []string{}
	for _, line := range lines {
		got = append(got, line.text)
	}
	return got
}

// queued are the lines that wait in q once it is closed.
func queued(q *outputQueue) []string {
	q.close()
	return texts(slices.Collect(q.all))
}

// cost is what one of the one-letter lines takes of a limit.
const cost = lineOverhead + 1

// TestOutputQueueCutsTheOldestLines covers a reader that takes nothing.
func TestOutputQueueCutsTheOldestLines(t *testing.T) {
	tests := []struct {
		name  string
		limit int
		add   []string
		want  []string
		cut   int
	}{
		{name: "nothing", limit: cost, add: nil, want: []string{}},
		{name: "within the limit", limit: 3 * cost, add: []string{"a", "b", "c"}, want: []string{"a", "b", "c"}},
		{name: "over the limit", limit: 2 * cost, add: []string{"a", "b", "c", "d"}, want: []string{"c", "d"}, cut: 2},
		{name: "empty lines count", limit: 2 * lineOverhead, add: []string{"", "", ""}, want: []string{"", ""}, cut: 1},
		{name: "one line over the limit is kept", limit: 1, add: []string{"a", "b"}, want: []string{"b"}, cut: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := newOutputQueue(tt.limit, time.Millisecond)
			for _, text := range tt.add {
				q.add(taggedLine{text: text})
			}
			if got := queued(q); !slices.Equal(got, tt.want) {
				t.Errorf("lines = %q, want %q", got, tt.want)
			}
			if got := q.cutLines(); got != tt.cut {
				t.Errorf("cutLines() = %d, want %d", got, tt.cut)
			}
		})
	}
}

// addAll adds the lines in the background, and closes the returned channel once
// all are in.
func addAll(q *outputQueue, lines ...string) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, text := range lines {
			q.add(taggedLine{text: text})
		}
	}()
	return done
}

func TestFullOutputQueueMakesTheWriterWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newOutputQueue(2*cost, time.Second)
		added := addAll(q, "a", "b", "c", "d")
		// A reader that takes a line within every stall loses nothing.
		for _, want := range []string{"a", "b", "c", "d"} {
			time.Sleep(time.Second - time.Millisecond)
			if line, ok := q.next(); !ok || line.text != want {
				t.Fatalf("next() = %q, %v, want %q", line.text, ok, want)
			}
		}
		<-added
		if got := q.cutLines(); got != 0 {
			t.Errorf("cutLines() = %d, want 0", got)
		}
	})
}

func TestOutputQueueGivesUpOnAReaderThatStalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newOutputQueue(2*cost, time.Second)
		start := time.Now()
		<-addAll(q, "a", "b", "c", "d", "e")
		if took := time.Since(start); took != time.Second {
			t.Errorf("adding took %s, want one stall and no other wait", took)
		}
		if line, _ := q.next(); line.text != "d" {
			t.Errorf("next() = %q, want the oldest kept", line.text)
		}
		// The reader is back, so the writer waits for it again.
		<-addAll(q, "f")
		added := addAll(q, "g")
		synctest.Wait()
		select {
		case <-added:
			t.Error("a line was added to a full queue without a wait")
		default:
		}
		q.next()
		<-added
		if got := q.cutLines(); got != 3 {
			t.Errorf("cutLines() = %d, want 3", got)
		}
	})
}

// TestOutputQueueWaitsOutTheBurstsOfAReader covers a client that reads steadily:
// flow control gives it its data in large batches, with seconds between them.
// The time limit is the one in use.
func TestOutputQueueWaitsOutTheBurstsOfAReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const count, batch = 100, 20
		q := newOutputQueue(batch/2*cost, readerStall)
		added := addAll(q, slices.Repeat([]string{"a"}, count)...)
		go func() {
			<-added
			q.close()
		}()
		got := 0
		for range q.all {
			if got%batch == 0 {
				time.Sleep(3 * time.Second)
			}
			got++
		}
		if got != count || q.cutLines() != 0 {
			t.Errorf("got %d lines and %d cut, want all %d", got, q.cutLines(), count)
		}
	})
}

// TestEndedCommandWaitsForNoReader covers what is left in the pipes of a command
// that has ended: it gets the room to be read at once.
func TestEndedCommandWaitsForNoReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newOutputQueue(2*cost, time.Hour)
		start := time.Now()
		added := addAll(q, "a", "b", "c", "d", "e")
		synctest.Wait()
		q.commandEnded()
		<-added
		if took := time.Since(start); took != 0 {
			t.Errorf("adding took %s, want no wait", took)
		}
		if got := queued(q); !slices.Equal(got, []string{"b", "c", "d", "e"}) || q.cutLines() != 1 {
			t.Errorf("lines = %q and %d cut, want twice the limit", got, q.cutLines())
		}
	})
}

// TestOutputQueueHandsOnWhatComesLater covers a reader that waits for lines.
func TestOutputQueueHandsOnWhatComesLater(t *testing.T) {
	q := newOutputQueue(commandBacklog, readerStall)
	read := inBackground(func() []taggedLine { return slices.Collect(q.all) })
	var want []string
	for i := range 1000 {
		want = append(want, strconv.Itoa(i))
		q.add(taggedLine{text: want[i]})
	}
	requireNone(t, "the reader ended before the queue was closed", read)
	q.close()
	if got := texts(awaitFrom(t, "end of the lines", read)); !slices.Equal(got, want) {
		t.Errorf("lines = %d, want %d in order", len(got), len(want))
	}
}

func TestOutputQueueReaderThatStops(t *testing.T) {
	q := newOutputQueue(commandBacklog, readerStall)
	q.add(taggedLine{text: "a"})
	q.add(taggedLine{text: "b"})
	var got []string
	for line := range q.all {
		got = append(got, line.text)
		break
	}
	if !slices.Equal(got, []string{"a"}) {
		t.Errorf("lines = %q, want the first", got)
	}
}

// TestSlowClientIsToldWhatWasCut runs a command whose output nobody takes until
// it has ended. It ends all the same, and the client and the history say how
// many lines are missing.
func TestSlowClientIsToldWhatWasCut(t *testing.T) {
	// Twice the limit is kept of an ended command, and every line kept has four
	// digits.
	const count, kept = 2000, 20
	setForTest(t, &commandBacklog, kept/2*(lineOverhead+4))
	setForTest(t, &readerStall, returnBudget) // the command ends before this

	srv := newBoundServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), returnBudget)
	defer cancel()
	running, err := startCommand(boundedexec.Command(ctx, "seq", strconv.Itoa(count)))
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	ended <- <-running.result // the command does not wait for a reader
	running.result = ended

	repo := t.TempDir()
	rr := httptest.NewRecorder()
	run := &commandRun{w: rr, flusher: rr, body: commandRunRequest{Command: "git log", Repo: repo}, repoID: git.PathToID(repo), start: time.Now()}
	srv.streamCommandOutput(t.Context(), run, running)

	events := parseSSEResponse(t, rr.Body.String())
	note := fmt.Sprintf(cutLinesNote, count-kept)
	if len(events) != kept+2 {
		t.Fatalf("events = %d, want the %d lines kept, the note and done", len(events), kept)
	}
	if first := events[0].Data["line"]; first != strconv.Itoa(count-kept+1) {
		t.Errorf("first line = %v, want the oldest kept", first)
	}
	if last := events[kept].Data; last["line"] != note || last["stream"] != streamStderr {
		t.Errorf("last line = %v, want %q", last, note)
	}
	if code := doneExitCode(t, events); code != 0 {
		t.Errorf("exit code = %v, want 0", code)
	}

	srv.Close() // waits for the entry to be written
	sess, err := srv.sessions.Load(git.PathToID(repo))
	if err != nil || len(sess.Entries) != 1 {
		t.Fatalf("session = %+v, %v, want one entry", sess, err)
	}
	if saved := sess.Entries[0].Output; len(saved) != kept+1 || saved[kept].Text != note {
		t.Errorf("saved output = %+v, want the note last", saved)
	}
}

// TestSlowerReaderLosesNothing reads more slowly than the command writes, far
// more than the backlog holds. The command waits for it, and ends while the
// reader is still behind.
func TestSlowerReaderLosesNothing(t *testing.T) {
	const count = 300000
	setForTest(t, &commandBacklog, 1<<20)
	ctx, cancel := context.WithTimeout(t.Context(), returnBudget)
	defer cancel()
	cmd := boundedexec.Command(ctx, "seq", strconv.Itoa(count))
	cmd.WaitDelay = 100 * time.Millisecond
	running, err := startCommand(cmd)
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for line := range running.output.all {
		got++
		if line.text != strconv.Itoa(got) {
			t.Fatalf("line %d = %q, want every line in order", got, line.text)
		}
		if got%1000 == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	if err := <-running.result; err != nil || got != count || running.output.cutLines() != 0 {
		t.Errorf("got %d lines, %d cut and %v, want %d", got, running.output.cutLines(), err, count)
	}
}

// TestCommandEndsWhenNobodyReads writes far more than the pipe and the backlog
// hold to a reader that takes nothing.
func TestCommandEndsWhenNobodyReads(t *testing.T) {
	const count = 100000
	setForTest(t, &commandBacklog, 1<<10)
	setForTest(t, &readerStall, shortTimeout)
	ctx, cancel := context.WithTimeout(t.Context(), returnBudget)
	defer cancel()
	running, err := startCommand(boundedexec.Command(ctx, "seq", strconv.Itoa(count)))
	if err != nil {
		t.Fatal(err)
	}
	if err := awaitFrom(t, "end of the command", running.result); err != nil {
		t.Errorf("result = %v", err)
	}
	var got []taggedLine
	within(t, func() { got = slices.Collect(running.output.all) })
	if len(got) == 0 || got[len(got)-1].text != strconv.Itoa(count) || len(got)+running.output.cutLines() != count {
		t.Errorf("kept %d lines and cut %d, want the last of %d and the rest counted", len(got), running.output.cutLines(), count)
	}
}

// TestCancelEndsACommandThatWaitsForItsReader checks that a command held back by
// a full backlog does not sit out the time that its reader is given.
func TestCancelEndsACommandThatWaitsForItsReader(t *testing.T) {
	setForTest(t, &commandBacklog, 1<<10)
	setForTest(t, &readerStall, time.Hour)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	running, err := startCommand(boundedexec.Command(ctx, "seq", "1000000").TerminateFirst().KillGroup())
	if err != nil {
		t.Fatal(err)
	}
	requireNone(t, "the command ended although nobody reads", running.result)
	cancel()
	if err := awaitFrom(t, "end of the command", running.result); !boundedexec.Interrupted(err) {
		t.Errorf("result = %v, want the cancel", err)
	}
}

func setForTest[T any](t *testing.T, value *T, to T) {
	t.Helper()
	old := *value
	*value = to
	t.Cleanup(func() { *value = old })
}
