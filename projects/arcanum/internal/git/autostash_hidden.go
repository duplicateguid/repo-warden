package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const (
	gitSubcmdHashObject = "hash-object"
	gitSubcmdCatFile    = "cat-file"

	modeSymlink = "120000"
)

// hiddenEditFmt says why a file that hiddenEdit returns stops a sync.
const hiddenEditFmt = "%s is marked assume-unchanged and has changes, which a stash leaves out and a reset overwrites"

// nothingHidden fails when there is a hiddenEdit.
func nothingHidden(ctx context.Context, repoPath string) error {
	edited, err := hiddenEdit(ctx, repoPath)
	if err != nil || edited == "" {
		return err
	}
	return fmt.Errorf(hiddenEditFmt, edited)
}

// hiddenEdit returns a file that git was told to take as unchanged
// (`git update-index --assume-unchanged`) and that has other content than the
// index, or "". Git leaves such an edit out of a stash, and a reset, also the one
// of a rebase that is aborted, overwrites it.
func hiddenEdit(ctx context.Context, repoPath string) (string, error) {
	hidden, err := assumedUnchanged(ctx, repoPath)
	if err != nil {
		return "", err
	}
	for batch := range slices.Chunk(hidden, pathBatch) {
		edited, err := firstEdited(ctx, repoPath, batch)
		if err != nil || edited != "" {
			return edited, err
		}
	}
	return "", nil
}

// assumedUnchanged lists the files with the assume-unchanged mark, which
// `git ls-files -v` shows as a lowercase letter.
func assumedUnchanged(ctx context.Context, repoPath string) ([]string, error) {
	out, err := answer(ctx, repoPath, gitSubcmdLsFiles, "-v", flagNul)
	if err != nil {
		return nil, fmt.Errorf("listing the files: %w: %s", err, out)
	}
	var hidden []string
	for _, entry := range nulSeparated(out) {
		tag, path, found := strings.Cut(entry, " ")
		if found && tag != "" && unicode.IsLower(rune(tag[0])) {
			hidden = append(hidden, path)
		}
	}
	return hidden, nil
}

// indexEntry is a file as the index has it.
type indexEntry struct {
	mode, object, path string
}

// firstEdited returns the first of the paths whose file is not what the index
// has, or "". A file that is gone is not an edit: the reset brings it back.
func firstEdited(ctx context.Context, repoPath string, paths []string) (string, error) {
	entries, err := indexEntries(ctx, repoPath, paths)
	if err != nil {
		return "", err
	}
	var files []indexEntry
	for _, entry := range entries {
		info, err := os.Lstat(filepath.Join(repoPath, entry.path))
		switch {
		case err != nil || entry.mode == modeSubmodule:
		case entry.mode == modeSymlink:
			if !sameLink(ctx, repoPath, entry) {
				return entry.path, nil
			}
		case !info.Mode().IsRegular():
			return entry.path, nil
		default:
			files = append(files, entry)
		}
	}
	return firstWithOtherContent(ctx, repoPath, files)
}

// indexEntries reads the index for the paths, leaving out those in a conflict.
func indexEntries(ctx context.Context, repoPath string, paths []string) ([]indexEntry, error) {
	args := []string{gitSubcmdLsFiles, "--stage", flagNul, endOfOptions}
	for _, path := range paths {
		args = append(args, literalPath+path)
	}
	out, err := answer(ctx, repoPath, args...)
	if err != nil {
		return nil, fmt.Errorf("reading the index: %w: %s", err, out)
	}
	var entries []indexEntry
	for _, line := range nulSeparated(out) {
		// "<mode> <object> <stage>\t<path>"
		head, path, _ := strings.Cut(line, "\t")
		if fields := strings.Fields(head); len(fields) == 3 && fields[2] == "0" {
			entries = append(entries, indexEntry{mode: fields[0], object: fields[1], path: path})
		}
	}
	return entries, nil
}

// firstWithOtherContent returns the first file whose content is not the object
// that the index has, neither as `git add` would hash it nor as it is. The second
// covers one with CRLF endings that was committed so, which `git add` would now
// change.
func firstWithOtherContent(ctx context.Context, repoPath string, files []indexEntry) (string, error) {
	changed, err := notHashingTo(ctx, repoPath, files)
	if err == nil {
		changed, err = notHashingTo(ctx, repoPath, changed, "--no-filters")
	}
	if err != nil || len(changed) == 0 {
		return "", err
	}
	return changed[0].path, nil
}

// notHashingTo hashes the files with the options, and returns those that do not
// come out as the object that the index has.
func notHashingTo(ctx context.Context, repoPath string, files []indexEntry, options ...string) ([]indexEntry, error) {
	if len(files) == 0 {
		return nil, nil
	}
	args := append([]string{gitSubcmdHashObject}, options...)
	args = append(args, endOfOptions)
	for _, file := range files {
		args = append(args, file.path)
	}
	out, err := answer(ctx, repoPath, args...)
	if err != nil {
		return nil, fmt.Errorf("comparing with the index: %w: %s", err, out)
	}
	objects := strings.Fields(out)
	if len(objects) != len(files) {
		return nil, fmt.Errorf("comparing with the index: unexpected output: %s", out)
	}
	var other []indexEntry
	for i, file := range files {
		if objects[i] != file.object {
			other = append(other, file)
		}
	}
	return other, nil
}

// sameLink reports whether a symbolic link points where the index says. When
// that cannot be told, it does not.
func sameLink(ctx context.Context, repoPath string, entry indexEntry) bool {
	target, err := os.Readlink(filepath.Join(repoPath, entry.path))
	if err != nil {
		return false
	}
	recorded, err := answer(ctx, repoPath, gitSubcmdCatFile, "blob", entry.object)
	return err == nil && recorded == target
}
