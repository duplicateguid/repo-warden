package security

import (
	"bytes"
	"strings"
)

// maxOutputLine is the length from which a line without an end is passed on in
// pieces, so that a program that never ends one cannot fill the memory.
const maxOutputLine = 64 * 1024

// lineWriter passes on what is written to it line by line, without the line
// ends. As a command's Stdout it leaves the reading to os/exec, which stops
// when the command is bounded; a pipe read by the caller goes on for as long as
// any child holds the other end.
type lineWriter struct {
	emit    func(line string)
	pending []byte
}

// Write takes all of p and never fails, since an error would end the command.
func (w *lineWriter) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		line, rest, found := bytes.Cut(w.pending, []byte("\n"))
		if !found {
			break
		}
		w.pending = rest
		w.emit(strings.TrimSuffix(string(line), "\r"))
	}
	if len(w.pending) >= maxOutputLine {
		w.flush()
	}
	return len(p), nil
}

// flush passes on a last line that has no end.
func (w *lineWriter) flush() {
	if len(w.pending) == 0 {
		return
	}
	w.emit(string(w.pending))
	w.pending = nil
}
