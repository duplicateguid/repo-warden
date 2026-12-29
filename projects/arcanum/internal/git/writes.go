package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	flagRaw       = "--raw"
	flagNoRenames = "--no-renames"
	// flagShowSubmodules has a diff list submodules, whatever the user's settings.
	flagShowSubmodules = "--ignore-submodules=none"
	modeSubmodule      = "160000"
	modeNone           = "000000"
	statusAdded        = "A"
)

// write is one path of a diff: what it was, what it becomes and how git calls
// that change.
type write struct {
	from, to, status, path string
}

// writesTo lists what moving the working tree from HEAD to a commit writes.
func writesTo(ctx context.Context, repoPath, commit string) ([]write, error) {
	return diffWrites(ctx, repoPath, gitRefHead, commit)
}

// writesSinceFork lists what a commit has changed since it and HEAD parted,
// which is what a merge of it writes.
func writesSinceFork(ctx context.Context, repoPath, commit string) ([]write, error) {
	return diffWrites(ctx, repoPath, gitRefHead+"..."+commit)
}

// diffWrites lists what differs between the revisions, as `git diff` takes them.
func diffWrites(ctx context.Context, repoPath string, revisions ...string) ([]write, error) {
	args := append([]string{"diff", flagRaw, flagNul, flagNoRenames, flagShowSubmodules}, revisions...)
	out, err := answer(ctx, repoPath, append(args, endOfOptions)...)
	if err != nil {
		return nil, fmt.Errorf("comparing with %s: %w: %s", revisions[len(revisions)-1], err, out)
	}
	return parseWrites(out)
}

// writesOfCommits lists what the commits that tip has and onto lacks write. A
// rebase replays those one by one, so it writes paths that neither end has.
func writesOfCommits(ctx context.Context, repoPath, onto, tip string) ([]write, error) {
	out, err := answer(ctx, repoPath, "log", "--format=", "--no-show-signature", flagRaw, flagNul, flagNoRenames, flagShowSubmodules, onto+".."+tip, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	return parseWrites(out)
}

// parseWrites reads what a diff printed with --raw -z.
func parseWrites(raw string) ([]write, error) {
	var writes []write
	for pair := range slices.Chunk(nulSeparated(raw), 2) {
		fields := strings.Fields(strings.TrimPrefix(pair[0], ":"))
		if len(pair) != 2 || len(fields) != 5 {
			return nil, fmt.Errorf("listing what an update writes: unexpected output: %s", raw)
		}
		writes = append(writes, write{from: fields[0], to: fields[1], status: fields[4], path: pair[1]})
	}
	return writes, nil
}

// added are the writes at paths that were free in the commit before.
func added(writes []write) []write {
	return slices.DeleteFunc(slices.Clone(writes), func(w write) bool { return w.status != statusAdded })
}

// untrackedAtWrites is untrackedAt for the paths of the writes. Git keeps a
// directory where it adds a submodule, so one there is not in the way; a file or
// a link there, or above it, is deleted.
func untrackedAtWrites(ctx context.Context, repoPath string, writes []write) ([]string, error) {
	var paths []string
	for _, w := range writes {
		if !isSubmodule(w.from, w.to) || !isOwnDirectory(repoPath, w.path) {
			paths = append(paths, w.path)
		}
	}
	return untrackedAt(ctx, repoPath, paths)
}

// isSubmodule reports whether a change from one mode to another adds, moves or
// removes a submodule, and writes no file.
func isSubmodule(from, to string) bool {
	return to == modeSubmodule || to == modeNone && from == modeSubmodule
}

// isOwnDirectory reports whether name is a directory, reached without a link.
func isOwnDirectory(repoPath, name string) bool {
	if occupant(repoPath, name) != name {
		return false
	}
	info, err := os.Lstat(filepath.Join(repoPath, name))
	return err == nil && info.IsDir()
}

// submodulesReplaced returns the submodules with content that one of the writes
// replaces by something else, at its path, below it or above it. Git deletes
// them, uncommitted work included, and lists nothing in them as untracked.
func submodulesReplaced(ctx context.Context, repoPath string, writes []write) ([]string, error) {
	var written []string
	for _, w := range writes {
		if w.to != modeSubmodule && w.to != modeNone {
			written = append(written, w.path)
		}
	}
	if len(written) == 0 {
		return nil, nil
	}
	links, err := submodulesWithContent(ctx, repoPath)
	return overlapping(links, written), err
}

// overlapping returns those of names that are one of the paths, or are below or
// above one.
func overlapping(names, paths []string) []string {
	if len(names) == 0 {
		return nil
	}
	at, above := map[string]bool{}, map[string]bool{}
	for _, path := range paths {
		at[path] = true
		for _, dir := range directoriesAbove(path) {
			above[dir] = true
		}
	}
	var found []string
	for _, name := range names {
		if at[name] || above[name] || slices.ContainsFunc(directoriesAbove(name), func(dir string) bool { return at[dir] }) {
			found = append(found, name)
		}
	}
	return found
}

// submodulesWithContent returns the submodules of the index whose directory is
// not empty. One that cannot be read counts as not empty.
func submodulesWithContent(ctx context.Context, repoPath string) ([]string, error) {
	out, err := answer(ctx, repoPath, gitSubcmdLsFiles, "--stage", flagNul)
	if err != nil {
		return nil, fmt.Errorf("reading the index: %w: %s", err, out)
	}
	var links []string
	for _, line := range nulSeparated(out) {
		head, name, _ := strings.Cut(line, "\t")
		if !strings.HasPrefix(head, modeSubmodule) || !isOwnDirectory(repoPath, name) {
			continue
		}
		if entries, err := os.ReadDir(filepath.Join(repoPath, name)); err != nil || len(entries) > 0 {
			links = append(links, name)
		}
	}
	return links, nil
}
