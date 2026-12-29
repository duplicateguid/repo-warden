package boundedexec

import (
	"bytes"
	"strings"
)

// LineWriter passes on what is written to it line by line, without the line
// ends. As a command's Stdout or Stderr it leaves the reading to os/exec, which
// stops when the command is bounded; a pipe read by the caller goes on for as
// long as any child holds the other end.
//
// It is not safe for concurrent use, so give Stdout and Stderr one each. Call
// Flush after the command has ended, for a last line without an end.
type LineWriter struct {
	emit    func(line string)
	max     int
	pending []byte
}

// NewLineWriter returns a LineWriter that calls emit for each line. A line that
// reaches maxLine bytes without an end is passed on in pieces, so that a program
// that never ends one cannot fill the memory.
func NewLineWriter(maxLine int, emit func(line string)) *LineWriter {
	return &LineWriter{emit: emit, max: maxLine}
}

// Write takes all of p and never fails, since an error would end the command.
func (w *LineWriter) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		line, rest, found := bytes.Cut(w.pending, []byte("\n"))
		if !found {
			break
		}
		w.pending = rest
		w.emit(strings.TrimSuffix(string(line), "\r"))
	}
	if len(w.pending) >= w.max {
		w.Flush()
	}
	return len(p), nil
}

// Flush passes on what has been written since the last line end.
func (w *LineWriter) Flush() {
	if len(w.pending) == 0 {
		return
	}
	w.emit(string(w.pending))
	w.pending = nil
}
