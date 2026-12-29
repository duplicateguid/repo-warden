package git

import (
	"context"
	"fmt"
)

func Fetch(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, gitSubcmdFetch, "--all")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}
