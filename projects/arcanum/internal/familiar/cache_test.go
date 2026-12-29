package familiar

import (
	"slices"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/git"
)

const (
	cachePathA = "/srv/demo/a"
	cachePathB = "/srv/demo/b"
)

func worktreesAt(paths ...string) []git.WorktreeInfo {
	out := make([]git.WorktreeInfo, len(paths))
	for i, p := range paths {
		out[i] = git.WorktreeInfo{Path: p, IsMain: i == 0}
	}
	return out
}

func TestCacheStoreOrdersByTicket(t *testing.T) {
	c := NewCache()
	early, late := c.Ticket(), c.Ticket()
	if !c.Store(cachePathA, late, RepoState{Remote: "new/repo"}) {
		t.Fatal("the newer listing was dropped")
	}
	if c.Store(cachePathA, early, RepoState{Remote: "old/repo"}) {
		t.Error("an older listing replaced a newer one")
	}
	state, ok := c.Get(cachePathA)
	if !ok || state.Remote != "new/repo" {
		t.Errorf("Get = %+v, %v", state, ok)
	}
	if !c.Store(cachePathA, late, RepoState{Remote: "same/repo"}) {
		t.Error("a second store of the same listing was dropped")
	}
}

func TestCacheReposAndMissing(t *testing.T) {
	c := NewCache()
	worktrees := worktreesAt(cachePathA)
	c.Store(cachePathA, c.Ticket(), RepoState{Worktrees: worktrees})
	worktrees[0].Path = "changed"

	repos := c.Repos([]string{cachePathB, cachePathA})
	if len(repos) != 1 || repos[0].ID != git.PathToID(cachePathA) || repos[0].Name != "a" {
		t.Fatalf("Repos = %+v", repos)
	}
	repos[0].Worktrees[0].Path = "changed"
	if state, _ := c.Get(cachePathA); state.Worktrees[0].Path != cachePathA {
		t.Error("the cache shares its worktrees with a caller")
	}
	if got := c.Missing([]string{cachePathA, cachePathB}); !slices.Equal(got, []string{cachePathB}) {
		t.Errorf("Missing = %v", got)
	}
}

func TestCacheConcurrentUse(t *testing.T) {
	c := NewCache()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			c.Store(cachePathA, c.Ticket(), RepoState{Worktrees: worktreesAt(cachePathA)})
			_ = c.Repos([]string{cachePathA})
			_ = c.Missing([]string{cachePathB})
		})
	}
	wg.Wait()
}

func TestCacheReposAt(t *testing.T) {
	const (
		tree     = "/srv/demo/a-feature"
		nested   = tree + "/vendor/lib"
		unlisted = "/srv/broken"
		missing  = "/srv/demo/missing"
	)
	c := NewCache()
	store := func(path string, state RepoState) { c.Store(path, c.Ticket(), state) }
	store(cachePathA, RepoState{Worktrees: worktreesAt(cachePathA, tree)})
	store(tree, RepoState{Worktrees: worktreesAt(cachePathA, tree)})
	store(nested, RepoState{Worktrees: worktreesAt(nested)})
	store(cachePathB, RepoState{Worktrees: worktreesAt(cachePathB)})
	store(unlisted, RepoState{Unlisted: true})
	paths := []string{cachePathA, tree, nested, cachePathB, unlisted, missing}

	tests := []struct {
		name string
		dir  string
		want []string
	}{
		{"main checkout", cachePathB + "/src", []string{cachePathB}},
		{"worktree two entries share", tree, []string{cachePathA, tree}},
		{"repository nested in a worktree", nested + "/src", []string{nested}},
		{"repository that could not be listed", unlisted + "/src", []string{unlisted}},
		{"repository not listed yet", missing, nil},
		{"outside", "/srv/demo", nil},
		{"unknown", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.ReposAt(paths, tt.dir); !slices.Equal(got, tt.want) {
				t.Errorf("ReposAt = %v, want %v", got, tt.want)
			}
		})
	}
	if got := c.ReposListing(paths, nested+"/"); !slices.Equal(got, []string{nested}) {
		t.Errorf("ReposListing = %v", got)
	}
}
