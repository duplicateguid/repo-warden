package daemon

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
)

// Injection point so tests can exercise the archive promotion failure path.
var renameFn = os.Rename

const (
	// maxLogSize is the size at which the log file is rotated. It mirrors the
	// 10M threshold the previous /etc/logrotate.d/arcanum config used.
	maxLogSize = 10 * 1024 * 1024
	// maxLogBackups is how many gzipped archives are kept, matching the old
	// "rotate 4" logrotate setting.
	maxLogBackups = 4
	// retiringSuffix marks the archive that has aged out while a rotation is
	// in flight. It is only deleted once the new archive is safely in place.
	retiringSuffix = ".retiring"
)

// RotatingWriter is an io.WriteCloser that rotates its backing file once it
// exceeds maxLogSize, keeping maxLogBackups gzipped archives.
//
// Rotation happens in-process because the daemon now runs as a user service
// writing under $XDG_STATE_HOME: the system logrotate only reads root-owned
// configs in /etc/logrotate.d and does not traverse home directories.
type RotatingWriter struct {
	mu   sync.Mutex
	path string
	file *os.File
	size int64
}

// NewRotatingWriter opens path for appending, creating parent directories as
// needed, and returns a writer that rotates the file when it grows too large.
func NewRotatingWriter(path string) (*RotatingWriter, error) {
	w := &RotatingWriter{path: path}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *RotatingWriter) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("stating log file: %w", err)
	}
	w.file = file
	w.size = info.Size()
	return nil
}

// Write appends to the log, rotating first if the file has reached its size
// limit. A rotation failure is never allowed to lose the caller's data: the
// log file is always reopened, so the write proceeds either way. The rotation
// error is returned alongside the byte count so the failure is visible rather
// than silently swallowed.
func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var rotateErr error
	if w.size+int64(len(p)) > maxLogSize {
		rotateErr = w.rotate()
	}
	if w.file == nil {
		if rotateErr != nil {
			return 0, rotateErr
		}
		return 0, os.ErrClosed
	}

	n, err := w.file.Write(p)
	w.size += int64(n)
	if err != nil {
		return n, err
	}
	return n, rotateErr
}

// Close closes the underlying file.
func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// rotate archives the current log to .1.gz, shifting older archives down, then
// reopens the log file. The log is reopened on every path, including failures,
// so a rotation error can never leave the writer without a file to write to.
// The caller must hold w.mu.
func (w *RotatingWriter) rotate() error {
	w.closeFile()
	archiveErr := archiveLog(w.path)
	if err := w.open(); err != nil {
		return errors.Join(archiveErr, err)
	}
	return archiveErr
}

// closeFile closes the backing file if one is open, ignoring a close error:
// rotation continues regardless, and the data is already on disk.
func (w *RotatingWriter) closeFile() {
	if w.file == nil {
		return
	}
	_ = w.file.Close()
	w.file = nil
}

// archiveLog compresses the log into a scratch file and only promotes it to
// .1.gz once it is complete, removing the source afterwards. Doing it in that
// order means a failure at any step leaves the current log untouched, so the
// 10MB about to be rotated is never lost to a partial archive.
//
// The retention shift that frees the .1.gz slot is likewise reversible: if the
// promotion fails, every archive is put back where it was and the archive that
// aged out is restored, so a repeatedly failing rotation cannot whittle the
// backup history away one sweep at a time.
func archiveLog(path string) error {
	scratch := path + ".rotating"
	if err := compressFile(path, scratch); err != nil {
		_ = os.Remove(scratch)
		return err
	}
	shift, err := shiftArchives(path)
	if err != nil {
		_ = os.Remove(scratch)
		return err
	}
	if err := renameFn(scratch, archivePath(path, 1)); err != nil {
		shift.rollback()
		_ = os.Remove(scratch)
		return err
	}
	shift.commit()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// archiveShift records the renames shiftArchives performed so they can be
// undone when the rotation they were making room for does not complete.
type archiveShift struct {
	path string
	// retired is the temporary home of the archive that aged out, or "" when
	// there was no oldest archive to move aside.
	retired string
	// moved lists the indices renamed i -> i+1, in the order they happened
	// (highest index first).
	moved []int
}

// commit discards the archive that aged out, making the rotation permanent.
func (s archiveShift) commit() {
	if s.retired != "" {
		_ = os.Remove(s.retired)
	}
}

// rollback returns every archive to the slot it occupied before the shift.
// The renames are undone in the reverse order they were applied so each
// destination slot is free by the time it is written back.
func (s archiveShift) rollback() {
	for i := len(s.moved) - 1; i >= 0; i-- {
		idx := s.moved[i]
		_ = os.Rename(archivePath(s.path, idx+1), archivePath(s.path, idx))
	}
	if s.retired != "" {
		_ = os.Rename(s.retired, archivePath(s.path, maxLogBackups))
	}
}

// shiftArchives renames arcanum.log.N.gz → arcanum.log.N+1.gz, oldest first,
// to free the .1.gz slot. The archive beyond maxLogBackups is moved aside
// rather than deleted outright so the whole shift stays reversible; the caller
// commits (deleting it) or rolls back.
//
// An absent slot is normal — archives accumulate one rotation at a time — so a
// not-exist error is skipped. Any other rename failure would leave a slot
// occupied that a later rename could overwrite, silently destroying a backup,
// so the shift is rolled back and the error returned.
func shiftArchives(path string) (archiveShift, error) {
	shift := archiveShift{path: path}
	oldest := archivePath(path, maxLogBackups)
	retired := oldest + retiringSuffix
	switch err := renameFn(oldest, retired); {
	case err == nil:
		shift.retired = retired
	case !os.IsNotExist(err):
		return archiveShift{path: path}, err
	}
	for i := maxLogBackups - 1; i >= 1; i-- {
		switch err := renameFn(archivePath(path, i), archivePath(path, i+1)); {
		case err == nil:
			shift.moved = append(shift.moved, i)
		case !os.IsNotExist(err):
			shift.rollback()
			return archiveShift{path: path}, err
		}
	}
	return shift, nil
}

func archivePath(path string, index int) string {
	return fmt.Sprintf("%s.%d.gz", path, index)
}

func compressFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	gz := gzip.NewWriter(out)
	if _, err := io.Copy(gz, in); err != nil {
		_ = gz.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	// Flush to disk before the caller removes the source log.
	return out.Sync()
}
