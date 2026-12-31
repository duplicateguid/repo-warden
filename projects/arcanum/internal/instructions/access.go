package instructions

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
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
func (f File) Read() (content []byte, truncated bool, err error) {
	if !f.readable {
		return nil, false, ErrNotReadable
	}
	file, err := f.open()
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	return readLimited(file)
}

// open opens the inventoried file. The checks come after the opening, so that
// what is read is the file they were made on.
func (f File) open() (*os.File, error) {
	file, info, err := openRegular(f.resolved)
	now, evalErr := filepath.EvalSymlinks(f.path)
	switch {
	case evalErr != nil || now != f.resolved:
		err = ErrChanged
	case err == nil && !isSameFile(info, f.resolved):
		err = ErrChanged
	}
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return nil, err
	}
	return file, nil
}

// isSameFile reports whether path itself, not what a link there leads to, is the
// file info describes.
func isSameFile(info os.FileInfo, path string) bool {
	current, err := os.Lstat(path)
	return err == nil && os.SameFile(info, current)
}

// openRegular opens path if it is a regular file. It does not block on a FIFO.
func openRegular(path string) (*os.File, os.FileInfo, error) {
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

func readCapped(path string) ([]byte, bool, error) {
	file, _, err := openRegular(path)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	return readLimited(file)
}

func readLimited(r io.Reader) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxReadBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > MaxReadBytes {
		return data[:MaxReadBytes], true, nil
	}
	return data, false, nil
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

// HasAutomation reports whether the repository has a Taskfile, a Makefile or a
// CI workflow.
func (r Repo) HasAutomation() bool { return r.automation }
