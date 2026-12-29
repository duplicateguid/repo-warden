package refresh

import (
	"fmt"
	"strings"
	"testing"
)

func TestRefreshRepoEarlyErrors(t *testing.T) {
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "current branch", key: "rev-parse --abbrev-ref HEAD", want: "getting current branch"},
		{name: "list branches", key: "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/", want: "listing branches"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newMockRunner()
			repo := t.TempDir()
			r.set(repo, "fetch --all --prune", "")
			r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
			r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/", "main|origin/main|\n")
			r.setErr(repo, tt.key, "", fmt.Errorf("boom"))

			got := RefreshRepo(t.Context(), repo, r)
			if got.Error == "" || !strings.HasPrefix(got.Error, tt.want) {
				t.Fatalf("Error = %q, want prefix %q", got.Error, tt.want)
			}
		})
	}
}

func TestListBranchesSkipsBlankLines(t *testing.T) {
	r := newMockRunner()
	repo := t.TempDir()
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/", "\nmain|origin/main|[ahead 1]\n\n")

	got, err := listBranches(t.Context(), repo, r)
	if err != nil {
		t.Fatalf("listBranches() error = %v", err)
	}
	if len(got) != 1 || got[0].name != "main" || got[0].ahead != 1 {
		t.Fatalf("listBranches() = %#v", got)
	}
}
