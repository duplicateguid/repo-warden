package familiar

import (
	"path/filepath"
	"slices"
	"sync"
	"time"

	"udit.ca/arcanum/internal/git"
)

// RepoState is what a Cache keeps about one repository.
type RepoState struct {
	Worktrees []git.WorktreeInfo
	// Remote is the GitHub "owner/repo" of the origin remote, empty when it is
	// not on GitHub or its URL gives no name.
	Remote string
	// IsGitHub reports that the origin remote is on GitHub, whether or not
	// Remote could be read from it.
	IsGitHub bool
	// Unlisted reports that Worktrees is empty because they could not be listed,
	// and not because there are none.
	Unlisted bool
}

// Cache holds the last known worktrees of each repository, keyed by repository
// path, so that a poll needs no git. It is safe for concurrent use.
//
// Listing worktrees is slow, so two listings of a repository can finish out of
// order. A writer takes a Ticket before it starts listing and passes it to
// Store, which drops the result of a listing that started before the one
// already stored.
type Cache struct {
	mu      sync.RWMutex
	last    uint64
	entries map[string]cacheEntry
	now     func() time.Time
}

type cacheEntry struct {
	ticket uint64
	state  RepoState
	readAt time.Time
}

// NewCache returns an empty Cache.
func NewCache() *Cache {
	return &Cache{entries: map[string]cacheEntry{}, now: time.Now}
}

// Ticket marks the start of a listing.
func (c *Cache) Ticket() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last++
	return c.last
}

// Store records the state of the repository at path, and reports whether it was
// kept.
func (c *Cache) Store(path string, ticket uint64, state RepoState) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[path].ticket > ticket {
		return false
	}
	state.Worktrees = slices.Clone(state.Worktrees)
	c.entries[path] = cacheEntry{ticket: ticket, state: state, readAt: c.now()}
	return true
}

// OldestRead returns when the least recently read of the repositories among
// paths was stored, and false when none has been.
func (c *Cache) OldestRead(paths []string) (oldest time.Time, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, path := range paths {
		entry, stored := c.entries[path]
		if stored && (!ok || entry.readAt.Before(oldest)) {
			oldest, ok = entry.readAt, true
		}
	}
	return oldest, ok
}

// Get returns the state of the repository at path.
func (c *Cache) Get(path string) (RepoState, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.entries[path]
	entry.state.Worktrees = slices.Clone(entry.state.Worktrees)
	return entry.state, ok
}

// Repos returns the repositories among paths that have been stored, in the
// order given, as Join needs them.
func (c *Cache) Repos(paths []string) []Repo {
	repos := make([]Repo, 0, len(paths))
	for _, path := range paths {
		if state, ok := c.Get(path); ok {
			repos = append(repos, NewRepo(path, state.Worktrees))
		}
	}
	return repos
}

// ReposAt returns the repositories among paths that dir belongs to, as far as is
// known: those that list the deepest worktree containing it, and those around
// it that could not be listed.
func (c *Cache) ReposAt(paths []string, dir string) []string {
	repos := c.Repos(paths)
	var at []string
	if ref, found := deepestWorktree(repos, dir); found {
		at = c.ReposListing(paths, repos[ref.repo].Worktrees[ref.worktree].Path)
	}
	for _, path := range paths {
		if state, _ := c.Get(path); state.Unlisted && pathContains(path, dir) {
			at = append(at, path)
		}
	}
	return at
}

// ReposListing returns the repositories among paths that have a worktree at
// exactly this directory. There can be several: two tracked entries can be
// worktrees of one repository.
func (c *Cache) ReposListing(paths []string, worktree string) []string {
	worktree = filepath.Clean(worktree)
	var listing []string
	for _, path := range paths {
		state, _ := c.Get(path)
		if slices.ContainsFunc(state.Worktrees, func(wt git.WorktreeInfo) bool { return filepath.Clean(wt.Path) == worktree }) {
			listing = append(listing, path)
		}
	}
	return listing
}

// Missing returns the paths that have not been stored.
func (c *Cache) Missing(paths []string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var missing []string
	for _, path := range paths {
		if _, ok := c.entries[path]; !ok {
			missing = append(missing, path)
		}
	}
	return missing
}

// NewRepo is the Repo of the repository at path.
func NewRepo(path string, worktrees []git.WorktreeInfo) Repo {
	return Repo{ID: git.PathToID(path), Name: filepath.Base(path), Worktrees: worktrees}
}
