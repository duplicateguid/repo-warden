package proposal

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

// A file system can take several spellings of a name for one: in another case, in
// another Unicode form, with characters that do not show, or as a short name. Which
// ones differs from one to the next, so the name that is checked is the one the
// disk has, and whether it is a protected name is asked of the file system.

// protectedNames are the names that isInstructionPath refuses or has a rule for,
// as the programs that read them spell them.
var protectedNames = slices.Concat(
	[]string{gitName}, agentDirs, otherDirs, otherNames, []string{"SKILL.md", "MEMORY.md"},
)

// lstat, readlink and readNames are replaced in tests, by those of a file system that takes
// several spellings for one name.
var (
	lstat     = os.Lstat
	readlink  = os.Readlink
	readNames = func(dir string) ([]string, error) {
		f, err := listable(dir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		return f.Readdirnames(-1)
	}
)

// listable opens the directory dir for listing it. A FIFO that was put in its place is
// not waited for.
func listable(dir string) (*os.File, error) {
	return os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
}

// lookUp finds name in the directory dir, and returns its path with the name from
// diskName. The path of one that is not there has the name as it is.
func lookUp(dir, name string) (string, fs.FileInfo, error) {
	path := filepath.Join(dir, name)
	info, err := lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, nil, err
	case err != nil:
		return "", nil, refused("%v", err)
	}
	if name, err = diskName(dir, name, info); err != nil {
		return "", nil, err
	}
	return filepath.Join(dir, name), info, nil
}

// diskName is the name that what info describes has in the directory dir, where it
// was found as name. It is a protected name if the file system finds the same under
// that one, however it is spelled on the disk, since then a program that looks for
// the protected name finds it too.
func diskName(dir, name string, info fs.FileInfo) (string, error) {
	names, err := readNames(dir)
	switch {
	case errors.Is(err, fs.ErrPermission):
		// A directory may be passed through and not listed, as the one above the
		// home directories can be. The protected names are still asked for.
		names = nil
	case err != nil:
		return "", refused("%v", err)
	default:
		if name, err = listedName(dir, name, names, info); err != nil {
			return "", err
		}
	}
	for _, protected := range protectedNames {
		if foldName(name) == foldName(protected) {
			return name, nil // isInstructionPath and inGit know it
		}
		found, err := lstat(filepath.Join(dir, protected))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return "", refused("%v", err)
		}
		if os.SameFile(info, found) && !hasHardLink(dir, protected, names, info) {
			return protected, nil
		}
	}
	return name, nil
}

// hasHardLink reports whether names, which are those in dir, has the protected name
// beside another one of the same file. Those are two names, and not two spellings.
func hasHardLink(dir, protected string, names []string, info fs.FileInfo) bool {
	return !info.IsDir() && slices.ContainsFunc(names, func(listed string) bool {
		if foldName(listed) != foldName(protected) {
			return false
		}
		other, err := lstat(filepath.Join(dir, listed))
		return err == nil && os.SameFile(info, other)
	})
}

// listedName is the one of names, which are those in dir, that name was found by.
func listedName(dir, name string, names []string, info fs.FileInfo) (string, error) {
	if slices.Contains(names, name) {
		return name, nil
	}
	var found []string
	for _, listed := range names {
		if other, err := lstat(filepath.Join(dir, listed)); err == nil && os.SameFile(info, other) {
			found = append(found, listed)
		}
	}
	// With several, which are hard links, there is no telling which one is meant.
	if len(found) != 1 {
		return "", refused("the name of %s on the disk cannot be told", filepath.Join(dir, name))
	}
	return found[0], nil
}

// foldName is name as the most lenient of file systems compare it, as far as that
// can make it a protected name. It is for a name of which nothing is there yet, so
// that the file system cannot be asked.
func foldName(name string) string {
	folded := strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) {
			return -1
		}
		// By way of upper case, for the letters that have an ASCII one only there.
		return unicode.ToLower(unicode.ToUpper(r))
	}, name)
	return strings.TrimRight(leadingDot(folded), ". ")
}

// dotForms are characters that form KC takes for a dot.
const dotForms = "\uff0e\u2024\ufe52"

// leadingDot is name with a dot in place of one of dotForms at its start, so that
// it counts as a hidden directory where the file system takes the two for one.
func leadingDot(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	if strings.ContainsRune(dotForms, first) {
		return "." + name[size:]
	}
	return name
}

// respelled reports whether path, followed by no link, is only another spelling
// of real, and returns it with the names that the disk has, and for what is not
// there with its own. Of what is not there only the names can be compared: they
// may differ in case alone, and below the same directory.
func respelled(path, real string) (string, bool) {
	got, links, err := follow(separator, strings.TrimPrefix(path, separator))
	if err != nil || len(links) > 0 {
		return "", false
	}
	return got, got == real || there(got) == there(real) && strings.EqualFold(got, real)
}

// there is path, or the nearest directory above it that is there.
func there(path string) string {
	for path != filepath.Dir(path) {
		if _, err := lstat(path); err == nil {
			break
		}
		path = filepath.Dir(path)
	}
	return path
}
