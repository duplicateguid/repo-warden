package jobs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"udit.ca/arcanum/internal/jobs/pueue"
)

const (
	// maxOutputLine is the longest line of output that is passed on whole.
	maxOutputLine = 64 << 10
	outputChunk   = 32 << 10
)

// OutputLine is one line of what a job printed, standard output and error in
// one.
type OutputLine struct {
	// Line is without its end. A very long one comes in pieces.
	Line string `json:"line"`
	// Offset is how many bytes of the output there are up to the end of this
	// line: where to go on from.
	Offset int64 `json:"offset"`
}

// Output reads what a job prints, while it does. It is not safe for concurrent
// use.
type Output struct {
	manager *Manager
	id      string
	// offset is that of the first byte of pending.
	offset  int64
	pending []byte
	// log is nil for as long as the job has no output to open.
	log io.ReadCloser
}

// Output returns the output of a job from a byte offset on, to be closed by the
// caller. It fails with ErrNotFound if there is no such job, with
// pueue.ErrBadOffset for an offset past the end, and otherwise when pueue cannot
// be asked.
func (m *Manager) Output(ctx context.Context, id string, from int64) (*Output, error) {
	rec, err := m.store.Get(id)
	if err != nil {
		return nil, err
	}
	o := &Output{manager: m, id: rec.ID, offset: from}
	if err := o.open(ctx, rec); err != nil {
		return nil, err
	}
	return o, nil
}

// open opens the log of a job that can have one. That a job has none, as one
// that never started, is not an error.
func (o *Output) open(ctx context.Context, rec *Record) error {
	if o.log != nil || rec.State == StateQueued {
		return nil
	}
	log, err := o.manager.openLog(ctx, o.id, o.offset)
	switch {
	case noOutput(err):
		return nil
	case err != nil:
		return err
	}
	o.log = log
	return nil
}

func noOutput(err error) bool {
	return errors.Is(err, pueue.ErrNoTask) || errors.Is(err, pueue.ErrNoLog)
}

// openLog opens the output of a job's task, and starts the queue if it takes
// that: after a reboot nothing else does for the jobs that have ended.
func (m *Manager) openLog(ctx context.Context, id string, offset int64) (io.ReadSeekCloser, error) {
	log, err := m.queue.OpenLog(ctx, id, offset)
	if err == nil || noOutput(err) || errors.Is(err, pueue.ErrBadOffset) {
		return log, err
	}
	m.setup.Lock()
	defer m.setup.Unlock()
	if err := m.ensure(ctx); err != nil {
		return nil, err
	}
	return m.queue.OpenLog(ctx, id, offset)
}

// Close lets go of the output.
func (o *Output) Close() {
	if o.log != nil {
		_ = o.log.Close() // only read from
	}
}

// Read returns the lines written since the last Read, without waiting for more.
// None means that there are none yet. Once the job has ended and all of its
// output has been returned, it returns the job too.
func (o *Output) Read(ctx context.Context) ([]OutputLine, *Job, error) {
	// Before the log is read: a job has printed all there is by the time it has
	// ended.
	rec, err := o.manager.store.Get(o.id)
	if err != nil {
		return nil, nil, err
	}
	if err := o.open(ctx, rec); err != nil {
		return nil, nil, err
	}
	lines, err := o.next()
	if err != nil || len(lines) > 0 {
		return lines, nil, err
	}
	if !rec.State.Finished() {
		return nil, nil, nil
	}
	return o.rest(), &rec.Job, nil
}

// next reads until it has lines or is at the end of what there is.
func (o *Output) next() ([]OutputLine, error) {
	if o.log == nil {
		return nil, nil
	}
	chunk := make([]byte, outputChunk)
	for {
		n, err := o.log.Read(chunk)
		o.pending = append(o.pending, chunk[:n]...)
		lines := o.split()
		switch {
		case errors.Is(err, io.EOF):
			return lines, nil
		case err != nil || len(lines) > 0:
			return lines, err
		}
	}
}

// split takes the whole lines, and the pieces of one that is too long, off what
// is pending.
func (o *Output) split() []OutputLine {
	var lines []OutputLine
	for {
		end := bytes.IndexByte(o.pending, '\n')
		switch {
		case end >= 0 && end <= maxOutputLine:
			lines = append(lines, o.take(end, 1))
		case len(o.pending) > maxOutputLine:
			lines = append(lines, o.take(pieceEnd(o.pending, maxOutputLine), 0))
		default:
			return lines
		}
	}
}

// pieceEnd is where to cut a line that is longer than limit: there, or just
// before the character that goes past it.
func pieceEnd(line []byte, limit int) int {
	for end := limit; end > limit-utf8.UTFMax; end-- {
		if utf8.RuneStart(line[end]) {
			return end
		}
	}
	return limit // not UTF-8
}

// take removes a line of length bytes from what is pending, and the ending bytes
// that end it.
func (o *Output) take(length, ending int) OutputLine {
	text := string(o.pending[:length])
	if ending > 0 {
		text = strings.TrimSuffix(text, "\r")
	}
	o.offset += int64(length + ending)
	o.pending = o.pending[length+ending:]
	return OutputLine{Line: text, Offset: o.offset}
}

// rest is a last line that has no end.
func (o *Output) rest() []OutputLine {
	if len(o.pending) == 0 {
		return nil
	}
	return []OutputLine{o.take(len(o.pending), 0)}
}
