package git

import (
	"context"
	"fmt"
	"strings"
)

// statusEntryFields is how many fields an entry of `git status --porcelain=v2`
// has, by its first one. The last is the path, which can contain spaces.
var statusEntryFields = map[string]int{
	"1": 9,  // changed
	"u": 11, // in a conflict
}

// UncommittedFiles lists the tracked files with changes, staged or not. Untracked
// files do not count, nor do edits inside a submodule, nor a submodule that is at
// another commit or gone while that is not staged: none of these stops a rebase,
// which leaves them as they are.
func UncommittedFiles(ctx context.Context, repoPath string) ([]string, error) {
	out, err := answer(ctx, repoPath, "status", "--porcelain=v2", flagNul, "--untracked-files=no", "--ignore-submodules=dirty", flagNoRenames)
	if err != nil {
		return nil, fmt.Errorf("looking for uncommitted changes: %w: %s", err, out)
	}
	var files []string
	for _, entry := range nulSeparated(out) {
		kind, _, _ := strings.Cut(entry, " ")
		if kind == "#" {
			// A header, which some settings add.
			continue
		}
		count := statusEntryFields[kind]
		fields := strings.SplitN(entry, " ", count)
		if count == 0 || len(fields) != count {
			return nil, fmt.Errorf("looking for uncommitted changes: unexpected output: %s", entry)
		}
		if !submoduleMovedOnly(fields[1], fields[2]) {
			files = append(files, fields[count-1])
		}
	}
	return files, nil
}

// submoduleMovedOnly reports whether an entry is a submodule that is at another
// commit than the index has, or whose directory is gone, with nothing staged.
// change is the XY field of the entry, and submodule the one after it.
func submoduleMovedOnly(change, submodule string) bool {
	return strings.HasPrefix(submodule, "S") && (change == ".M" || change == ".D")
}
