package familiar

import (
	"reflect"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

func TestPathContains(t *testing.T) {
	tests := []struct {
		dir, path string
		want      bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/", true},
		{"/a/b/", "/a/b/c/d", true},
		{"/a/b", "/a/bc", false},
		{"/a/b", "/a", false},
		{"/a/b", "/a/b/../c", false},
		{"/a/b", "/a/b/..c", true},
		{"/", "/a", true},
		{"/a", "relative", false},
		{"", "/a", false},
		{"/a", "", false},
	}
	for _, tt := range tests {
		if got := pathContains(tt.dir, tt.path); got != tt.want {
			t.Errorf("pathContains(%q, %q) = %v, want %v", tt.dir, tt.path, got, tt.want)
		}
	}
}

func TestDeepestWorktree(t *testing.T) {
	repos := []Repo{
		{Worktrees: []git.WorktreeInfo{{Path: "/srv/app"}, {Path: "/srv/app/.claude/worktrees/one"}}},
		{Worktrees: []git.WorktreeInfo{{Path: "/srv/app/vendor/lib"}, {Path: "/srv/app-two"}}},
	}
	tests := []struct {
		name  string
		dir   string
		want  worktreeRef
		found bool
	}{
		{"main", "/srv/app/src", worktreeRef{0, 0}, true},
		{"linked inside main", "/srv/app/.claude/worktrees/one/src", worktreeRef{0, 1}, true},
		{"nested repo", "/srv/app/vendor/lib", worktreeRef{1, 0}, true},
		{"shared prefix", "/srv/app-two", worktreeRef{1, 1}, true},
		{"sibling of a worktree", "/srv/app/.claude/worktrees/one-more", worktreeRef{0, 0}, true},
		{"outside", "/srv/scratch", worktreeRef{}, false},
		{"no cwd", "", worktreeRef{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := deepestWorktree(repos, tt.dir)
			if got != tt.want || found != tt.found {
				t.Errorf("deepestWorktree = %v, %v, want %v, %v", got, found, tt.want, tt.found)
			}
		})
	}
}

// Joining the worktrees and sessions of the contract fixture must give its
// rows, ids, origins and counts.
func TestJoinMatchesFixture(t *testing.T) {
	_, want := readFixture(t)

	var repos []Repo
	var sessions []Session
	index := map[string]int{}
	main := func(id, name, path string) {
		index[id] = len(repos)
		repos = append(repos, Repo{ID: id, Name: name, Worktrees: []git.WorktreeInfo{{Path: path, IsMain: true}}})
	}
	main("repo-lantern", "lantern-service", "/srv/demo/lantern-service")
	main("repo-kite", "paper-kite", "/srv/demo/paper-kite")

	for _, row := range append(want.Rows, want.Unattached...) {
		if row.Session != nil {
			sessions = append(sessions, *row.Session)
		}
		if row.Worktree == nil {
			continue
		}
		repo := &repos[index[row.RepoID]]
		if row.Worktree.IsMain {
			repo.Worktrees[0] = *row.Worktree
			continue
		}
		repo.Worktrees = append(repo.Worktrees, *row.Worktree)
	}

	now := time.Date(2026, 1, 12, 12, 0, 0, 0, time.UTC)
	got := Join(repos, sessions, now, testStaleAfter)
	got.Available, got.ToolFound = true, true
	// The PR and the clean-up decision are added by the caller.
	for i := range want.Rows {
		want.Rows[i].PR, want.Rows[i].Cleanup = nil, nil
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Join = %+v\nwant %+v", got, want)
	}
}

func TestJoinSeveralSessionsAndEmpty(t *testing.T) {
	repos := []Repo{{ID: "r", Name: "n", Worktrees: []git.WorktreeInfo{
		{Path: "/srv/r", IsMain: true},
		{Path: "/srv/r.git", IsBare: true},
		{Path: "/srv/r-wt"},
	}}}
	sessions := []Session{
		{ID: "b", Cwd: "/srv/r-wt", Status: StatusIdle, Origin: OriginClaudeCLI},
		{ID: "a", Cwd: "/srv/r-wt/sub", Status: StatusWaiting, Origin: OriginClaudeCLI},
		{ID: "d", Cwd: "/elsewhere", Status: StatusIdle},
		{ID: "c", Cwd: "/elsewhere", Status: StatusIdle},
	}

	got := Join(repos, sessions, testNow, testStaleAfter)
	ids := func(rows []Familiar) []string {
		out := []string{}
		for _, row := range rows {
			out = append(out, row.ID)
		}
		return out
	}
	if want := []string{"r:/srv/r-wt", "r:/srv/r-wt#b"}; !reflect.DeepEqual(ids(got.Rows), want) {
		t.Errorf("rows = %v, want %v", ids(got.Rows), want)
	}
	if want := []string{"c", "d"}; !reflect.DeepEqual(ids(got.Unattached), want) {
		t.Errorf("unattached = %v, want %v", ids(got.Unattached), want)
	}
	if got.Counts[StateNeedsYou] != 1 || got.Counts[StateResting] != 3 {
		t.Errorf("counts = %v", got.Counts)
	}

	empty := Join(nil, nil, testNow, testStaleAfter)
	if empty.Rows == nil || empty.Unattached == nil || len(empty.Counts) != len(WorktreeStates()) {
		t.Errorf("empty join = %+v, want empty slices and every count", empty)
	}
}

// Two tracked entries can be worktrees of one repository, and then both list
// the same worktrees.
func TestJoinListsASharedWorktreeOnce(t *testing.T) {
	const main, linked = "/srv/demo/app", "/srv/demo/app-feature"
	worktrees := []git.WorktreeInfo{{Path: main, IsMain: true}, {Path: linked}}
	repos := []Repo{NewRepo(main, worktrees), NewRepo(linked, worktrees)}
	tests := []struct {
		name     string
		sessions []Session
		want     WorktreeState
	}{
		{"without a session", nil, StateParked},
		{"with a session", []Session{{ID: "a", Cwd: linked, Status: StatusBusy}}, StateActive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := Join(repos, tt.sessions, time.Now(), time.Hour).Rows
			if len(rows) != 1 || rows[0].State != tt.want || rows[0].RepoID != repos[0].ID {
				t.Errorf("rows = %+v", rows)
			}
		})
	}
}

func TestJoinRowIDsAreStable(t *testing.T) {
	const wtID = "r:/srv/r-wt"
	repos := []Repo{{ID: "r", Name: "n", Worktrees: []git.WorktreeInfo{
		{Path: "/srv/r", IsMain: true},
		{Path: "/srv/r-wt"},
	}}}
	older := Session{ID: "z", Cwd: "/srv/r-wt", Status: StatusIdle, StartedAt: testNow.Add(-time.Hour)}
	newer := Session{ID: "a", Cwd: "/srv/r-wt", Status: StatusWaiting, StartedAt: testNow}
	loose := Session{ID: "u", Cwd: "/elsewhere", Status: StatusIdle}
	tests := []struct {
		name     string
		sessions []Session
		want     map[string]string // row id -> session id
	}{
		{"no session", nil, map[string]string{wtID: ""}},
		{"one session keeps the worktree's id", []Session{older}, map[string]string{wtID: "z"}},
		{"the first to start keeps it", []Session{newer, older}, map[string]string{wtID: "z", wtID + "#a": "a"}},
		{"the input order does not matter", []Session{older, newer}, map[string]string{wtID: "z", wtID + "#a": "a"}},
		{"a session outside every worktree", []Session{loose}, map[string]string{wtID: "", "u": "u"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := Join(repos, tt.sessions, testNow, testStaleAfter)
			got := map[string]string{}
			for _, row := range append(resp.Rows, resp.Unattached...) {
				got[row.ID] = ""
				if row.Session != nil {
					got[row.ID] = row.Session.ID
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
}
