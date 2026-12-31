package instructions

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
)

const (
	// scopeBudget is the work done for one tool's user files, or for one
	// repository, when they are listed and again when they are evaluated. A unit
	// is 50 to 100 ns: a byte read and parsed, or a byte of a path the system
	// walks. A cloned repository so costs a second or two at most each time,
	// whatever is in it, and takes nothing from the others.
	scopeBudget = 1 << 24
	// callCost is what a call to the system costs besides the bytes of its path.
	callCost = 32
	// entryCost is what a directory entry costs besides the bytes of its name,
	// and keepCost what a remembered path or reference costs besides its bytes.
	entryCost = 8
	keepCost  = 96
	// partCost is what one part of a path costs to go through, and lookupShare
	// how many bytes of a path cost a unit more when it is looked up among those
	// remembered.
	partCost    = 4
	lookupShare = 64
	// dirBatch is how many entries of a directory are read at a time, and
	// maxDirEntries how many of one directory are read at all.
	dirBatch      = 1024
	maxDirEntries = 100000
)

// errOverBudget reports a call that was not made, for want of budget.
var errOverBudget = errors.New("the budget of work is used up")

// meter counts the work done for one scope. Every call this package makes to
// the file system goes through one, and so does every byte it reads, so that
// what a scope costs does not depend on what its files and links are. A nil
// meter has no limit: it is for the directories the user configured, and for
// reading one file on request.
//
// The paths given to its calls have no symlinks in them, except that the last
// part may be one where the call does not follow it. The system then walks only
// the bytes of the path, which is what the call is charged for.
type meter struct {
	spent, limit int
	// out reports that a charge was refused. It stays set, so that whatever is
	// decided after a refused call can be told from what was decided in full.
	out bool
	// calls counts the calls made to the system.
	calls int
}

func newMeter(limit int) *meter { return &meter{limit: limit} }

// spend takes n units, or refuses once they are not there.
func (m *meter) spend(n int) bool {
	if m == nil {
		return true
	}
	if m.out || m.spent+n > m.limit {
		m.out = true
		return false
	}
	m.spent += n
	return true
}

// over reports that the budget ran out.
func (m *meter) over() bool { return m != nil && m.out }

// call pays for a call to the system on path.
func (m *meter) call(path string) bool {
	if !m.spend(callCost + len(path)) {
		return false
	}
	if m != nil {
		m.calls++
	}
	return true
}

func (m *meter) lstat(path string) (os.FileInfo, error) {
	if !m.call(path) {
		return nil, errOverBudget
	}
	return os.Lstat(path)
}

func (m *meter) readlink(path string) (string, error) {
	if !m.call(path) {
		return "", errOverBudget
	}
	return os.Readlink(path)
}

// dirEntry is one name in a directory, and the type of what is there.
type dirEntry struct {
	name string
	mode fs.FileMode
}

func (e dirEntry) isLink() bool { return e.mode&fs.ModeSymlink != 0 }

// readDir lists the directory at path by name, up to limit entries and to what
// the budget allows. complete reports that these are all its entries.
func (m *meter) readDir(path string, limit int) (entries []dirEntry, complete bool) {
	if limit <= 0 || !m.call(path) {
		return nil, false
	}
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, false
	}
	defer func() { _ = dir.Close() }()
	for !complete && len(entries) < limit {
		batch, err := dir.ReadDir(min(dirBatch, limit-len(entries)))
		entries = m.take(entries, batch)
		if m.over() || err != nil && !errors.Is(err, io.EOF) {
			break
		}
		complete = err != nil
	}
	slices.SortFunc(entries, func(a, b dirEntry) int { return strings.Compare(a.name, b.name) })
	return entries, complete
}

// take adds the entries of a batch that there is budget for.
func (m *meter) take(entries []dirEntry, batch []fs.DirEntry) []dirEntry {
	for _, e := range batch {
		if !m.spend(entryCost + len(e.Name())) {
			break
		}
		entries = append(entries, dirEntry{e.Name(), e.Type()})
	}
	return entries
}

// open opens path if it is a regular file. It does not block on a FIFO.
func (m *meter) open(path string) (*os.File, os.FileInfo, error) {
	if !m.call(path) {
		return nil, nil, errOverBudget
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, ErrNotReadable
	}
	return file, info, nil
}

// content returns up to MaxReadBytes of an open file, and whether it was cut.
// The bytes are paid for before they are read.
func (m *meter) content(file *os.File, info os.FileInfo) ([]byte, bool, error) {
	if !m.spend(int(min(info.Size(), MaxReadBytes))) {
		return nil, false, errOverBudget
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxReadBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > MaxReadBytes {
		return data[:MaxReadBytes], true, nil
	}
	return data, false, nil
}

// readFile returns up to MaxReadBytes of the regular file at path, and whether
// it was cut.
func (m *meter) readFile(path string) ([]byte, bool, error) {
	file, info, err := m.open(path)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	return m.content(file, info)
}
