package familiar

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/git"
)

// claudeWorktreesDir is where Claude makes worktrees, relative to the main
// checkout.
var claudeWorktreesDir = filepath.Join(".claude", "worktrees")

// Repo is a tracked repository and its worktrees, as Join needs them.
type Repo struct {
	ID        string
	Name      string
	Worktrees []git.WorktreeInfo
}

// worktreeRef locates one worktree among the repos given to Join.
type worktreeRef struct {
	repo, worktree int
}

// Join attaches each session to the deepest worktree containing its cwd. A
// worktree that several repos list belongs to the first of them. It returns one row per attached session and one per linked worktree without a
// session, and collects the other sessions as unattached. Available and the PR
// of each row are left for the caller to set.
func Join(repos []Repo, sessions []Session, now time.Time, staleAfter time.Duration) ListResponse {
	repos = uniqueWorktrees(repos)
	resp := ListResponse{Rows: []Familiar{}, Unattached: []Familiar{}}
	occupied := map[worktreeRef]bool{}

	for _, s := range sessions {
		ref, found := deepestWorktree(repos, s.Cwd)
		if !found {
			resp.Unattached = append(resp.Unattached, sessionRow(s))
			continue
		}
		occupied[ref] = true
		resp.Rows = append(resp.Rows, attachedRow(repos[ref.repo], ref.worktree, s))
	}

	identifyByWorktree(resp.Rows)

	tracked := worktreePaths(repos)
	for i, repo := range repos {
		for j := range repo.Worktrees {
			if occupied[worktreeRef{i, j}] {
				continue
			}
			if row, ok := idleRow(repo, j, now, staleAfter); ok {
				row.NothingToLose = nothingToLose(repo.Worktrees[j], PruneRequest{
					Worktrees:  repo.Worktrees,
					Sessions:   sessions,
					Protected:  tracked,
					Now:        now,
					StaleAfter: staleAfter,
				})
				resp.Rows = append(resp.Rows, row)
			}
		}
	}

	slices.SortStableFunc(resp.Rows, compareRows)
	slices.SortStableFunc(resp.Unattached, compareRows)
	resp.Counts = countStates(resp.Rows, resp.Unattached)
	return resp
}

// worktreePaths are the directories of every worktree of the repos, which a
// prune must not delete along with a worktree they lie in.
func worktreePaths(repos []Repo) []string {
	var paths []string
	for _, repo := range repos {
		for _, wt := range repo.Worktrees {
			paths = append(paths, wt.Path)
		}
	}
	return paths
}

// uniqueWorktrees lists each worktree under the first repo that has it: two
// tracked entries can be worktrees of one repository.
func uniqueWorktrees(repos []Repo) []Repo {
	seen := map[string]bool{}
	out := make([]Repo, len(repos))
	for i, repo := range repos {
		out[i] = Repo{ID: repo.ID, Name: repo.Name}
		for _, wt := range repo.Worktrees {
			if path := filepath.Clean(wt.Path); !seen[path] {
				seen[path] = true
				out[i].Worktrees = append(out[i].Worktrees, wt)
			}
		}
	}
	return out
}

// deepestWorktree finds the worktree with the longest path that contains dir.
func deepestWorktree(repos []Repo, dir string) (worktreeRef, bool) {
	var best worktreeRef
	bestLen := 0
	for i, repo := range repos {
		for j, wt := range repo.Worktrees {
			if n := len(filepath.Clean(wt.Path)); n > bestLen && pathContains(wt.Path, dir) {
				best, bestLen = worktreeRef{i, j}, n
			}
		}
	}
	return best, bestLen > 0
}

// pathContains reports whether path is dir or lies below it, comparing whole
// path elements: /a/b does not contain /a/bc.
func pathContains(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// sessionRow is the row of a session before any worktree is attached.
func sessionRow(s Session) Familiar {
	return Familiar{
		ID:         s.ID,
		State:      sessionState(s),
		StateSince: s.StatusSince,
		Origin:     s.Origin,
		Session:    &s,
	}
}

// attachedRow is the row of a session in the worktree at index j of repo.
func attachedRow(repo Repo, j int, s Session) Familiar {
	row := sessionRow(s)
	wt := repo.Worktrees[j]
	row.RepoID, row.RepoName, row.Worktree = repo.ID, repo.Name, &wt
	return row
}

// worktreeID is the id of a worktree's row.
func worktreeID(repoID, path string) string {
	return repoID + ":" + path
}

// identifyByWorktree gives the rows of sessions in worktrees their ids, so that
// a worktree's row keeps its id when a session starts or ends there. The session
// that started first (then by session id) takes the worktree's id; each other
// session in the same worktree adds "#<session id>" to it.
func identifyByWorktree(rows []Familiar) {
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := rows[a].Session, rows[b].Session
		return cmp.Or(x.StartedAt.Compare(y.StartedAt), cmp.Compare(x.ID, y.ID))
	})
	taken := map[string]bool{}
	for _, i := range order {
		id := worktreeID(rows[i].RepoID, rows[i].Worktree.Path)
		if taken[id] {
			rows[i].ID = id + "#" + rows[i].Session.ID
			continue
		}
		taken[id] = true
		rows[i].ID = id
	}
}

// idleRow is the row of the worktree at index j of repo when no session is in
// it. Main and bare worktrees have none.
func idleRow(repo Repo, j int, now time.Time, staleAfter time.Duration) (Familiar, bool) {
	wt := repo.Worktrees[j]
	state := Classify(wt, nil, now, staleAfter)
	if state == "" {
		return Familiar{}, false
	}
	return Familiar{
		ID:         worktreeID(repo.ID, wt.Path),
		State:      state,
		StateSince: wt.LastCommitAt,
		Origin:     worktreeOrigin(repo.Worktrees, wt.Path),
		RepoID:     repo.ID,
		RepoName:   repo.Name,
		Worktree:   &wt,
	}, true
}

// worktreeOrigin says who made a worktree that has no session.
func worktreeOrigin(worktrees []git.WorktreeInfo, path string) Origin {
	for _, wt := range worktrees {
		if wt.IsMain && pathContains(filepath.Join(wt.Path, claudeWorktreesDir), path) {
			return OriginClaude
		}
	}
	return OriginUser
}

// compareRows orders rows most urgent first, then longest in that state, then
// by id so that the order does not depend on the input.
func compareRows(a, b Familiar) int {
	return cmp.Or(
		cmp.Compare(a.State.Urgency(), b.State.Urgency()),
		a.StateSince.Compare(b.StateSince),
		cmp.Compare(a.ID, b.ID),
	)
}

// countStates counts rows by state, with every state as a key.
func countStates(groups ...[]Familiar) map[WorktreeState]int {
	counts := map[WorktreeState]int{}
	for _, state := range WorktreeStates() {
		counts[state] = 0
	}
	for _, rows := range groups {
		for _, row := range rows {
			counts[row.State]++
		}
	}
	return counts
}
