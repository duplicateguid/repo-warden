package git

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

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
