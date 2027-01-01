package proposal

import (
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
	// dirBatch is how many entries of a directory are read at once.
	dirBatch = 1024
	// maxRest bounds the path that is still to be followed. Only links that lead
	// through themselves make one that long.
	maxRest = 1 << 16
)

// maxLooks bounds the files, directories and links that one walk looks at. It is
// lower in tests.
var maxLooks = 200_000

// errNowhere reports a path that leads to no place at which a file is or can be.
var errNowhere = errors.New("it leads nowhere")

// placeKey stands for a file or a directory, however a path to it is spelled: by
// what the file system knows it as. What is not there has the key of the nearest
// directory above it with the names below that as foldName has them.
type placeKey string

func keyOf(info fs.FileInfo) placeKey {
	stat := info.Sys().(*syscall.Stat_t) // what the os package has on every Unix
	return placeKey(fmt.Sprintf("%d:%d", stat.Dev, stat.Ino))
}

func (k placeKey) below(name string) placeKey { return k + placeKey(separator+foldName(name)) }

// walk goes through directories, and through what the links in them lead to. Names
// are not compared for it: the file system is asked for each path, so another
// spelling that it takes for the same leads to the same key.
type walk struct {
	// reached has every place that a link, or one of the trees, led to, with the
	// path of that. What is below such a place is not in it by itself.
	reached map[placeKey]string
	// todo are the directories still to be read, and seen all that were put there,
	// by their paths without links.
	todo []string
	seen map[string]bool
	// left is how much more may be looked at.
	left int
}

func newWalk() *walk {
	return &walk{reached: map[placeKey]string{}, seen: map[string]bool{}, left: maxLooks}
}

// run walks the trees below root, a directory with no links in its path. It fails
// if it could not look at everything.
func (w *walk) run(root string, trees []string) error {
	for _, tree := range trees {
		if err := w.follow(root, tree); err != nil {
			return err
		}
	}
	for len(w.todo) > 0 {
		dir := w.todo[len(w.todo)-1]
		w.todo = w.todo[:len(w.todo)-1]
		if err := ignoreMissing(w.read(dir)); err != nil {
			return err
		}
	}
	return nil
}

func (w *walk) add(dir string) {
	if !w.seen[dir] {
		w.seen[dir] = true
		w.todo = append(w.todo, dir)
	}
}

// read puts the directories in dir on the list, and follows the links in it.
func (w *walk) read(dir string) error {
	f, err := listable(dir)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		entries, err := f.ReadDir(dirBatch)
		for _, entry := range entries {
			if err := w.entry(dir, entry); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (w *walk) entry(dir string, entry fs.DirEntry) error {
	if err := w.look(); err != nil {
		return err
	}
	switch {
	case entry.Type()&fs.ModeSymlink != 0:
		return w.follow(dir, entry.Name())
	case entry.IsDir():
		w.add(filepath.Join(dir, entry.Name()))
	}
	return nil
}

// look counts one more look at the disk.
func (w *walk) look() error {
	if w.left--; w.left < 0 {
		return fmt.Errorf("its %s directories lead to more than %d files",
			strings.Join(projectDirs, ", "), maxLooks)
	}
	return nil
}

// follow adds what rel, below the directory base, leads to, and has it read if it
// is a directory.
func (w *walk) follow(base, rel string) error {
	key, dir, err := w.resolve(base, rel)
	if errors.Is(err, errNowhere) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, known := w.reached[key]; !known {
		w.reached[key] = filepath.Join(base, rel)
	}
	if dir != "" {
		w.add(dir)
	}
	return nil
}

// resolve follows rel from base, a directory with no links in its path, through any
// number of links. dir is the path of what it leads to if that is a directory. A
// place where nothing is has a key too: a file can still be made there.
func (w *walk) resolve(base, rel string) (key placeKey, dir string, err error) {
	at, err := os.Lstat(base)
	if err != nil {
		return "", "", err
	}
	way := wayTo{real: base, at: at, rest: rel}
	for way.rest != "" {
		var name string
		name, way.rest, _ = strings.Cut(way.rest, separator)
		if name == "" || name == "." {
			continue
		}
		if err := w.look(); err != nil {
			return "", "", err
		}
		err := way.step(name)
		if errors.Is(err, fs.ErrNotExist) {
			key, err = missingKey(keyOf(way.at).below(name), way.rest)
			return key, "", err
		}
		if err != nil {
			return "", "", err
		}
	}
	if way.at.IsDir() {
		dir = way.real
	}
	return keyOf(way.at), dir, nil
}

// wayTo is how far a path was followed.
type wayTo struct {
	// real is where it has led to, with no links in it, and at what is there.
	real string
	at   fs.FileInfo
	// rest is what is still to be followed from there.
	rest string
	loop loopCheck
}

// step goes on to name, which is in the directory real, or is ".." for the one above.
func (t *wayTo) step(name string) error {
	next := filepath.Join(t.real, name)
	info, err := os.Lstat(next)
	switch {
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		return t.throughLink(next)
	case !info.IsDir() && t.rest != "":
		return errNowhere
	}
	t.real, t.at = next, info
	return nil
}

// throughLink puts what the link, which is in the directory real, names in front of
// the rest.
func (t *wayTo) throughLink(link string) error {
	target, err := os.Readlink(link)
	if err != nil {
		return err
	}
	if t.rest != "" {
		target += separator + t.rest
	}
	if len(target) > maxRest {
		return fmt.Errorf("%s leads through too many links", link)
	}
	t.rest = target
	if filepath.IsAbs(target) {
		t.real = separator
		if t.at, err = os.Lstat(separator); err != nil {
			return err
		}
	}
	if t.loop.again(t.real, t.rest) {
		return errNowhere
	}
	return nil
}

// missingKey is the key of rest below the place of key, at which nothing is.
func missingKey(key placeKey, rest string) (placeKey, error) {
	for _, name := range strings.Split(rest, separator) {
		switch name {
		case "", ".":
		case "..":
			return "", errNowhere
		default:
			key = key.below(name)
		}
	}
	return key, nil
}

// loopCheck tells when links lead back to where they have led before. It compares
// with one earlier step, and takes a later one for that after twice as many.
type loopCheck struct {
	from, rest  string
	steps, next int
}

func (l *loopCheck) again(from, rest string) bool {
	if l.steps > 0 && from == l.from && rest == l.rest {
		return true
	}
	if l.steps >= l.next {
		l.from, l.rest, l.next = from, rest, 2*l.steps+1
	}
	l.steps++
	return false
}
