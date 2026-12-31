package jobs

import (
	"bytes"
	"context"
	"io"
	"unicode/utf8"
)

// ReadTail returns the last lines of what a job has printed, taken from at most
// limit bytes at the end of its output, and whether earlier output was left out.
// The output has no size limit, so no more of it than that is read. It fails as
// Output does, and also if there is no output to open, with pueue.ErrNoTask or
// pueue.ErrNoLog.
func (m *Manager) ReadTail(ctx context.Context, id string, limit int64) (lines []string, cut bool, err error) {
	rec, err := m.store.Get(id)
	if err != nil {
		return nil, false, err
	}
	log, err := m.openLog(ctx, rec.ID, 0)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = log.Close() }() // only read from
	data, cut, err := readEnd(log, limit)
	if err != nil {
		return nil, false, err
	}
	whole := &Output{pending: data}
	for _, line := range append(whole.split(), whole.rest()...) {
		lines = append(lines, line.Line)
	}
	return lines, cut, nil
}

// readEnd reads the last limit bytes of log, from the start of a line if there
// is one among them, and reports whether that leaves something out.
func readEnd(log io.ReadSeeker, limit int64) (data []byte, cut bool, err error) {
	size, err := log.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, false, err
	}
	// One byte more than is kept, to tell whether a line starts there.
	start := max(size-limit-1, 0)
	if _, err := log.Seek(start, io.SeekStart); err != nil {
		return nil, false, err
	}
	// Bounded again, in case the log has grown since.
	data, err = io.ReadAll(io.LimitReader(log, size-start))
	if err != nil || int64(len(data)) <= limit {
		return data, false, err
	}
	if end := bytes.IndexByte(data, '\n'); end >= 0 && end < len(data)-1 {
		return data[end+1:], true, nil
	}
	return fromRune(data[1:]), true, nil
}

// fromRune skips what is left of a character that data starts in the middle of.
func fromRune(data []byte) []byte {
	for skip := 0; skip < utf8.UTFMax-1 && len(data) > 0 && !utf8.RuneStart(data[0]); skip++ {
		data = data[1:]
	}
	return data
}
