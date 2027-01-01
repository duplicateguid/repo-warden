package proposal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	newDirPerm  = 0o755
	newFilePerm = 0o644
	tempPrefix  = ".arcanum-"
	tempSuffix  = ".tmp"
)

// tempName is what the new text of a proposal's change is written under before it
// is moved into place.
func tempName(id string, index int) string {
	return fmt.Sprintf("%s%s-%d%s", tempPrefix, id, index, tempSuffix)
}

// openRoot, createFile and beforeMove are replaced in tests, to look at or change
// what is there between the steps of a write.
var (
	openRoot   = os.OpenRoot
	createFile = func(dir *os.Root, name string, perm fs.FileMode) (*os.File, error) {
		return dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	}
	beforeMove = func() {}
)

// spot is a name in a directory that is held open. What is done to the name is
// done in that directory, wherever its path leads by then.
type spot struct {
	at location
	// dir is the directory, or the nearest one above it that is there, with absent
	// naming those that are not.
	dir    *os.Root
	absent []string
	name   string
}

// openSpot opens the directory of the location one part at a time. Each has to be
// a directory itself and not a link to one: the location had no links when it was
// checked, so one that is there now was put there since.
func openSpot(at location) (*spot, error) {
	dir, absent, err := openDir(at.base, filepath.Dir(at.rel))
	if err != nil {
		return nil, err
	}
	return &spot{at: at, dir: dir, absent: absent, name: filepath.Base(at.rel)}, nil
}

func (s *spot) close() { _ = s.dir.Close() }

// openDir opens rel below base, neither of which may have a link in it. absent are
// the last parts of rel, from the first that is not there on.
func openDir(base, rel string) (dir *os.Root, absent []string, err error) {
	if dir, err = openBase(base); err != nil {
		return nil, nil, err
	}
	if rel == "." {
		return dir, nil, nil
	}
	parts := strings.Split(rel, separator)
	for i, name := range parts {
		next, err := openChild(dir, name)
		if errors.Is(err, fs.ErrNotExist) {
			return dir, parts[i:], nil
		}
		_ = dir.Close()
		if err != nil {
			return nil, nil, err
		}
		dir = next
	}
	return dir, nil, nil
}

// openBase opens base, which has no link in its path. Opening follows links, so
// what was opened has to be what is at base by no link afterwards.
func openBase(base string) (*os.Root, error) {
	if !unlinked(base) {
		return nil, moved(base)
	}
	dir, err := openRoot(base)
	if err != nil {
		return nil, refused("%v", err)
	}
	if !unlinked(base) || !isAt(dir, base) {
		_ = dir.Close()
		return nil, moved(base)
	}
	return dir, nil
}

// unlinked reports whether path is there, and reached by no link.
func unlinked(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	return err == nil && real == path
}

// isAt reports whether dir is the directory that is at path itself.
func isAt(dir *os.Root, path string) bool {
	at, err := os.Lstat(path)
	if err != nil {
		return false
	}
	opened, err := dir.Stat(".")
	return err == nil && os.SameFile(at, opened)
}

// openChild opens the directory name in dir, unless it is something else, such as
// a link to a directory.
func openChild(dir *os.Root, name string) (*os.Root, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, moved(filepath.Join(dir.Name(), name))
	}
	child, err := dir.OpenRoot(name)
	if err != nil {
		return nil, refused("%v", err)
	}
	if opened, err := child.Stat("."); err != nil || !os.SameFile(info, opened) {
		_ = child.Close()
		return nil, moved(filepath.Join(dir.Name(), name))
	}
	return child, nil
}

func moved(path string) error {
	return fmt.Errorf("%w: %s was replaced", ErrStale, path)
}

// inPlace checks that the path of the spot still leads to the directory that is
// held open, by no link. Where directories that were not there have been made
// since, by the write of another file, the spot goes down into them from the one
// it holds.
func (s *spot) inPlace() error {
	dir, absent, err := openDir(s.at.base, filepath.Dir(s.at.rel))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	if err := s.descend(len(absent)); err != nil {
		return err
	}
	now, err := dir.Stat(".")
	if err != nil {
		return err
	}
	held, err := s.dir.Stat(".")
	if err != nil {
		return err
	}
	if len(absent) != len(s.absent) || !os.SameFile(now, held) {
		return moved(filepath.Dir(s.at.path()))
	}
	return nil
}

// descend goes into the directories that have been made until only absent of them
// are missing, through no link.
func (s *spot) descend(absent int) error {
	for len(s.absent) > absent {
		next, err := openChild(s.dir, s.absent[0])
		if err != nil {
			return err
		}
		_ = s.dir.Close()
		s.dir, s.absent = next, s.absent[1:]
	}
	return nil
}

// enter makes the directories that are not there.
func (s *spot) enter() error {
	for len(s.absent) > 0 {
		if err := s.dir.Mkdir(s.absent[0], newDirPerm); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		next, err := openChild(s.dir, s.absent[0])
		if err != nil {
			return err
		}
		_ = s.dir.Close()
		s.dir, s.absent = next, s.absent[1:]
	}
	return nil
}

// kind is what is at a name.
type kind int

const (
	kindAbsent kind = iota
	kindFile
	kindLink
)

// state is what a name holds. A symlink is only told from the rest: none is
// written or removed.
type state struct {
	kind kind
	// data and mode are those of a file. A mode of 0 stands for that of a new file.
	data []byte
	mode fs.FileMode
}

func fileState(data []byte, mode fs.FileMode) state {
	return state{kind: kindFile, data: data, mode: mode.Perm()}
}

// equals compares what is there, permissions aside.
func (st state) equals(other state) bool {
	return st.kind == other.kind && bytes.Equal(st.data, other.data)
}

// info describes what is at the spot, if something is.
func (s *spot) info() (fs.FileInfo, bool) {
	if len(s.absent) > 0 {
		return nil, false
	}
	info, err := s.dir.Lstat(s.name)
	return info, err == nil
}

// look reads what is at the spot. It refuses what is neither a regular file of up
// to MaxFileBytes nor a symlink, which it does not follow.
func (s *spot) look() (state, error) {
	if len(s.absent) > 0 {
		return state{}, nil
	}
	info, err := s.dir.Lstat(s.name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return state{}, nil
	case err != nil:
		return state{}, refused("%v", err)
	case info.Mode()&fs.ModeSymlink != 0:
		return state{kind: kindLink}, nil
	}
	file, err := s.open(info, os.O_RDONLY)
	if err != nil {
		return state{}, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err != nil {
		return state{}, refused("%v", err)
	}
	if len(data) > MaxFileBytes {
		return state{}, refused("%s is over %d KB", s.at.path(), MaxFileBytes>>10)
	}
	return fileState(data, info.Mode()), nil
}

// open opens the regular file that info describes. It neither follows a link nor
// waits for the other end of a FIFO that was put in its place.
func (s *spot) open(info fs.FileInfo, flag int) (*os.File, error) {
	if !info.Mode().IsRegular() {
		return nil, refused("%s is not a regular file", s.at.path())
	}
	file, err := s.dir.OpenFile(s.name, flag|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, refused("%v", err)
	}
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, moved(s.at.path())
	}
	return file, nil
}

// writable checks that the user may write to the file there. Replacing it by a
// rename would not ask.
func (s *spot) writable() error {
	info, err := s.dir.Lstat(s.name)
	if err != nil {
		return err
	}
	file, err := s.open(info, os.O_WRONLY)
	if err != nil {
		return err
	}
	return file.Close()
}

// op turns what a spot holds from one state into another.
type op struct {
	spot     *spot
	from, to state
	// temp is the name that the new text is written under first.
	temp string
}

// back is the op that takes this one back.
func (o *op) back() *op { return &op{spot: o.spot, from: o.to, to: o.from, temp: o.temp} }

// confirm checks once more that the directory is where it was checked to be, and
// that the name holds what it has to (W-3).
func (o *op) confirm() error {
	if err := o.spot.inPlace(); err != nil {
		return err
	}
	now, err := o.spot.look()
	if err != nil {
		return err
	}
	if !now.equals(o.from) {
		return stale(o.spot.at.path())
	}
	return nil
}

func stale(path string) error {
	return fmt.Errorf("%w: %s holds another text", ErrStale, path)
}

// run makes the change. The name holds the one state or the other at every moment.
// Nothing at the name is ever opened for writing, so neither a symlink nor another
// hard link of the old file leads the write elsewhere.
func (o *op) run() error {
	if err := o.confirm(); err != nil {
		return err
	}
	if o.from.kind == kindFile {
		if err := o.spot.writable(); err != nil {
			return err
		}
	}
	if o.to.kind == kindAbsent {
		return o.spot.dir.Remove(o.spot.name)
	}
	if err := o.spot.enter(); err != nil {
		return err
	}
	return o.put()
}

// put writes the new text beside the name and moves it there. A name that has to
// be free is taken by a hard link, which fails if it no longer is.
func (o *op) put() error {
	dir, name, temp := o.spot.dir, o.spot.name, o.temp
	if err := writeNew(dir, temp, o.to); err != nil {
		return err
	}
	defer func() { _ = dir.Remove(temp) }() // gone already after a rename
	if err := o.confirm(); err != nil {
		return err
	}
	beforeMove()
	if o.from.kind != kindAbsent {
		return dir.Rename(temp, name)
	}
	err := dir.Link(temp, name)
	switch {
	case errors.Is(err, fs.ErrExist):
		return stale(o.spot.at.path())
	case err != nil:
		// A file system without hard links.
		return dir.Rename(temp, name)
	}
	return nil
}

func writeNew(dir *os.Root, name string, st state) error {
	// The file is never open to more than the target is, not even while the text
	// is written.
	perm := st.mode
	if perm == 0 {
		perm = newFilePerm
	}
	file, err := createFile(dir, name, perm)
	if err != nil {
		return err
	}
	if st.mode != 0 {
		err = file.Chmod(st.mode) // the umask may have taken some away
	}
	if err == nil {
		_, err = file.Write(st.data)
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = dir.Remove(name)
	}
	return err
}
