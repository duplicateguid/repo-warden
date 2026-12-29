package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// flagKeepIgnored has a merge or a checkout fail where it would write over an
// ignored file. By default git takes such a file for one that can be made again,
// which a local `.env` cannot.
const flagKeepIgnored = "--no-overwrite-ignore"

// unsafeToRebase returns a result that skips the sync when a rebase onto the
// commit could take away something that is not committed. It is asked before each
// rebase of a sync, before that rebase moves anything.
func unsafeToRebase(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	edited, err := hiddenEditAtRisk(ctx, repoPath, onto)
	if err != nil {
		return nil, err
	}
	if edited != "" {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(hiddenEditFmt+"; unmark it to sync", edited)}, nil
	}
	if res, err := additionInTheWay(ctx, repoPath, onto); res != nil || err != nil {
		return res, err
	}
	return replayInTheWay(ctx, repoPath, onto)
}

// hiddenEditAtRisk is hiddenEdit for a rebase onto the commit. With no commit of
// the branch to replay it returns "": nothing can conflict and be reset, and git
// refuses by itself to change the file.
func hiddenEditAtRisk(ctx context.Context, repoPath, onto string) (string, error) {
	edited, err := hiddenEdit(ctx, repoPath)
	if err != nil || edited == "" {
		return "", err
	}
	out, err := answer(ctx, repoPath, gitRevList, "--max-count=1", onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return "", fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	if strings.TrimSpace(out) == "" {
		return "", nil
	}
	return edited, nil
}

// replayInTheWay returns a result that skips the sync when a commit of the
// branch writes over something that is not committed. A rebase onto the commit
// replays those one by one, so it writes paths that neither HEAD nor the commit
// has.
func replayInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "log", "--format=", "--no-show-signature", flagRaw, flagNul, "--no-renames", flagShowSubmodules, onto+".."+gitRefHead, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("listing the commits that are not in %s: %w: %s", onto, err, out)
	}
	writes, err := parseWrites(out)
	if err != nil {
		return nil, err
	}
	// A commit that only deletes a path writes nothing there. Where the new
	// base has the file, additionInTheWay sees it.
	put := slices.DeleteFunc(slices.Clone(writes), func(w write) bool { return w.to == modeNone })
	return skipForWrites(ctx, repoPath, writes, put,
		"%s is not tracked here, and a commit of the branch writes it; move it away to sync",
		"%s is a submodule here, and a commit of the branch puts something else there; move it away to sync")
}

// additionInTheWay returns a result that skips the sync when a rebase onto the
// commit would write over something that is not committed: an untracked file
// where the commit adds one, or a submodule where it has something else. A
// rebase overwrites an ignored file, and has no option to refuse. Whether it is
// ignored now says nothing: the stash puts the committed rules back.
func additionInTheWay(ctx context.Context, repoPath, onto string) (*SyncResult, error) {
	out, err := answer(ctx, repoPath, "diff", flagRaw, flagNul, "--diff-filter=AT", "--no-renames", flagShowSubmodules, gitRefHead, onto, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("comparing with %s: %w: %s", onto, err, out)
	}
	writes, err := parseWrites(out)
	if err != nil {
		return nil, err
	}
	// A file that only changes its type is tracked, so the stash has it.
	added := slices.DeleteFunc(slices.Clone(writes), func(w write) bool { return w.status == statusTypeChanged })
	return skipForWrites(ctx, repoPath, writes, added,
		"%s is not tracked here, and "+onto+" adds a file in its place; move it away to sync",
		"%s is a submodule here, and "+onto+" puts something else there; move it away to sync")
}

// skipForWrites returns a result that skips the sync for a submodule that one of
// the writes replaces, or for an untracked file where one of added is written,
// each with its own format for the name. It returns nil when there is neither.
func skipForWrites(ctx context.Context, repoPath string, writes, added []write, untrackedFmt, submoduleFmt string) (*SyncResult, error) {
	format := submoduleFmt
	found, err := submoduleReplaced(ctx, repoPath, writes)
	if err == nil && found == "" {
		format = untrackedFmt
		found, err = untrackedAtWrites(ctx, repoPath, added)
	}
	if err != nil || found == "" {
		return nil, err
	}
	return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(format, found)}, nil
}

const (
	flagRaw = "--raw"
	// flagShowSubmodules has a diff list submodules, whatever the user's settings.
	flagShowSubmodules = "--ignore-submodules=none"
	modeSubmodule      = "160000"
	modeNone           = "000000"
	statusTypeChanged  = "T"
)

// write is one path of a diff: what it was, what it becomes and how git calls
// that change.
type write struct {
	from, to, status, path string
}

// parseWrites reads what a diff printed with --raw -z.
func parseWrites(raw string) ([]write, error) {
	var writes []write
	for pair := range slices.Chunk(nulSeparated(raw), 2) {
		fields := strings.Fields(strings.TrimPrefix(pair[0], ":"))
		if len(pair) != 2 || len(fields) != 5 {
			return nil, fmt.Errorf("listing what a rebase writes: unexpected output: %s", raw)
		}
		writes = append(writes, write{from: fields[0], to: fields[1], status: fields[4], path: pair[1]})
	}
	return writes, nil
}

// untrackedAtWrites is untrackedAt for the paths of the writes. Git keeps a
// directory where it adds a submodule, so one there is not in the way; a file or
// a link there, or above it, is deleted.
func untrackedAtWrites(ctx context.Context, repoPath string, writes []write) (string, error) {
	var paths []string
	for _, w := range writes {
		if !isSubmodule(w.from, w.to) || !isOwnDirectory(repoPath, w.path) {
			paths = append(paths, w.path)
		}
	}
	slices.Sort(paths)
	return untrackedAt(ctx, repoPath, slices.Compact(paths))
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

// submoduleReplaced returns a submodule with content that one of the writes
// replaces by something else, or "". Git lists nothing in a submodule as
// untracked, and a stash leaves it out. A write replaces it at its path, below it
// or above it.
func submoduleReplaced(ctx context.Context, repoPath string, writes []write) (string, error) {
	var written []string
	for _, w := range writes {
		if w.to != modeSubmodule && w.to != modeNone {
			written = append(written, w.path)
		}
	}
	if len(written) == 0 {
		return "", nil
	}
	links, err := submodulesWithContent(ctx, repoPath)
	if err != nil {
		return "", err
	}
	for _, link := range links {
		if slices.ContainsFunc(written, func(name string) bool { return within(name, link) || within(link, name) }) {
			return link, nil
		}
	}
	return "", nil
}

// within reports whether name is dir or is below it.
func within(name, dir string) bool {
	return name == dir || strings.HasPrefix(name, dir+"/")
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

// backAt returns HEAD to savedHead for a sync that stops with result or err,
// and returns those with what came of it.
func backAt(ctx context.Context, repoPath, savedHead string, result *SyncResult, err error) (*SyncResult, error) {
	restoreErr := restoreHead(ctx, repoPath, savedHead)
	if err != nil {
		return nil, errors.Join(err, restoreErr)
	}
	if restoreErr != nil {
		result.Detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return result, nil
}
