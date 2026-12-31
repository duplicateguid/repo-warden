package instructions

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	// scopeBudget is the work done to list one tool's user files, or one
	// repository. A unit is at most about 100 ns of work: a byte read, a byte of
	// a path the system walks, or a share of a byte that is parsed (the rates
	// below; BenchmarkUnit measures them on the costliest input known for each).
	// A cloned repository so costs about two seconds at most to list, with
	// outsideShare more for the directories its rules link to, whatever is in it,
	// and takes nothing from the others.
	scopeBudget = 1 << 24
	// brokenBudget, riskBudget and driftBudget are the work each rule that reads
	// files does for one scope. Each rule has its own, so that one which runs
	// out, as the globs of a very large repository can, costs the others no
	// finding. The Broken rule has the most, as it tries every glob against
	// every file of the repository: some 100,000 files are listed, and four
	// globs with no fixed ending cost about 24 million units over them.
	brokenBudget = 1 << 25
	riskBudget   = 1 << 24
	driftBudget  = 1 << 22
	// callCost is what a call to the system costs besides the bytes of its path.
	callCost = 32
	// entryCost is what a directory entry costs besides the bytes of its name,
	// and keepCost what a remembered path costs besides its bytes. Everything
	// that stays in memory is paid for by its bytes, so that the budget bounds
	// it too; what stays in the report, which is kept and sent to the dashboard,
	// costs reportCost for each byte.
	entryCost  = 8
	keepCost   = 96
	reportCost = 4
	// partCost is what one part of a path costs to go through, and lookupShare
	// how many bytes of a path cost a unit more when it is looked up among those
	// remembered.
	partCost    = 4
	lookupShare = 64
	// rootShare is how many bytes of a repository's root cost a unit when a
	// path is compared with it, which goes through both.
	rootShare = 16
	// yamlCost is what a byte of YAML costs to parse, importScanCost and
	// taskScanCost what a byte of text costs to search for imports and for task
	// names, and riskScanCost what it costs to look for the marks of
	// credentials. They come on top of reading the byte.
	yamlCost       = 8
	importScanCost = 3
	taskScanCost   = 3
	riskScanCost   = 2
	// globCost is what a glob costs to prepare besides globCompileCost for each
	// of its bytes.
	globCost        = 32
	globCompileCost = 4
	// dirBatch is how many entries of a directory are read at a time, and
	// maxDirEntries how many of one directory are read at all.
	dirBatch      = 1024
	maxDirEntries = 100000
	// maxPathBytes is the longest path that is looked at. The system takes
	// longer ones, and real files do not have them: what a path costs to walk,
	// join and compare grows with its length, and with this limit stays small.
	// A scope that has a longer one is not looked through in full.
	maxPathBytes = 1024
	// unitTime is the most a unit of work may take on average. The units are
	// rated to take less (BenchmarkUnit), and a clock holds them to it where a
	// rate is wrong, so that a budget is also a bound on time: a scope whose
	// work runs slower than this is stopped when its budget's time is over.
	unitTime = 100 * time.Nanosecond
	// clockEvery is how many units are spent between two looks at the clock,
	// and spendUnits the least that one charge counts towards them, so that
	// many small charges come to a look as well.
	clockEvery = 4096
	spendUnits = 16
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
	// clock tells the time, and until is when the budget's time is over, set
	// at the first charge. sinceClock counts the units since the clock was
	// last looked at. late reports that it was the time that ran out.
	clock      func() time.Time
	until      time.Time
	sinceClock int
	late       bool
}

func newMeter(limit int) *meter { return &meter{limit: limit, clock: time.Now} }

// spend takes n units, or refuses once they are not there, or once the time
// that the whole budget may take is over.
func (m *meter) spend(n int) bool {
	if m == nil {
		return true
	}
	if m.out || m.spent+n > m.limit {
		m.out = true
		return false
	}
	m.spent += n
	if m.sinceClock += max(n, spendUnits); m.sinceClock >= clockEvery || m.until.IsZero() {
		return m.inTime()
	}
	return true
}

// inTime looks at the clock, and ends the budget if its time is over.
func (m *meter) inTime() bool {
	m.sinceClock = 0
	now := m.clock()
	if m.until.IsZero() {
		m.until = now.Add(time.Duration(m.limit) * unitTime)
		return true
	}
	if now.Before(m.until) {
		return true
	}
	m.out, m.late = true, true
	return false
}

// keep pays for n bytes that stay in memory while a scope is looked at, and
// report for n bytes that stay in the report.
func (m *meter) keep(n int) bool   { return m.spend(keepCost + n) }
func (m *meter) report(n int) bool { return m.spend(keepCost + reportCost*n) }

// over reports that the budget ran out.
func (m *meter) over() bool { return m != nil && m.out }

// call pays for a call to the system on path.
func (m *meter) call(path string) bool {
	if m != nil && len(path) > maxPathBytes {
		// Not looked at, and the scope is told so: see maxPathBytes.
		m.out = true
		return false
	}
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
