package instructions

import (
	"errors"
	"os"
	"slices"
)

// MaxReadBytes is how much of a file is read to find imports and frontmatter,
// and the largest content File.Read returns.
const MaxReadBytes = 256 << 10

var (
	// ErrNotReadable reports a file whose content is not served: it is missing,
	// is not a regular file, is in a .git directory, or is linked or imported
	// from a place whose content must not be reached that way.
	ErrNotReadable = errors.New("instruction file cannot be read")
	// ErrChanged reports a path that no longer resolves to the file that was
	// inventoried.
	ErrChanged = errors.New("instruction file was replaced since it was listed")
)

// Path is the absolute path the file was found at.
func (f File) Path() string { return f.path }

// ResolvedPath is Path with symlinks followed, or empty for a dangling link.
func (f File) ResolvedPath() string { return f.resolved }

// Readable reports whether Read returns the file's content.
func (f File) Readable() bool { return f.readable }

// BaseDir is the repository-relative directory Patterns are relative to, with
// forward slashes; empty for the repository root.
func (f File) BaseDir() string { return f.baseDir }

// LoadedAtStart reports whether a session of tool starts with the file.
func (f File) LoadedAtStart(tool Tool) bool { return slices.Contains(f.start, tool) }

// Imports are the "@path" references in the file.
func (f File) Imports() []Import { return slices.Clone(f.imports) }

// Read returns up to MaxReadBytes of the file, and whether it was cut. It fails
// with ErrNotReadable, or with ErrChanged when the path now leads elsewhere.
func (f File) Read() (content []byte, truncated bool, err error) { return f.read(newWalker(nil)) }

// read is Read with the path followed by w, whose meter pays.
func (f File) read(w *walker) (content []byte, truncated bool, err error) {
	if !f.readable {
		return nil, false, ErrNotReadable
	}
	file, info, err := f.open(w)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	return w.m.content(file, info)
}

// open opens the inventoried file. The checks come after the opening, so that
// what is read is the file they were made on. The path is followed again by w,
// the way it was when the file was listed.
func (f File) open(w *walker) (*os.File, os.FileInfo, error) {
	file, info, err := w.m.open(f.resolved)
	switch {
	case w.walk(f.path).resolved != f.resolved:
		err = ErrChanged
	case err == nil && !isSameFile(w.m, info, f.resolved):
		err = ErrChanged
	}
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return nil, nil, err
	}
	return file, info, nil
}

// isSameFile reports whether path itself, not what a link there leads to, is the
// file info describes.
func isSameFile(m *meter, info os.FileInfo, path string) bool {
	current, err := m.lstat(path)
	return err == nil && os.SameFile(info, current)
}

// File returns the file with the ID.
func (r Report) File(id string) (File, bool) {
	i := slices.IndexFunc(r.Files, func(f File) bool { return f.ID == id })
	if i < 0 {
		return File{}, false
	}
	return r.Files[i], true
}

// Path is the repository's absolute path.
func (r Repo) Path() string { return r.path }

// Partial reports that the repository was not looked through in full: its
// budget of work or one of the limits ended the listing, so that it may hold
// files that are not listed.
func (r Repo) Partial() bool { return r.partial }

// HasAutomation reports whether the repository has a Taskfile, a Makefile or a
// CI workflow.
func (r Repo) HasAutomation() bool { return r.automation }
